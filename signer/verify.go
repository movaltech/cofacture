// Copyright (c) 2026 Diego Montoya
// SPDX-License-Identifier: AGPL-3.0

package signer

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"

	ubl "github.com/movaltech/cofacture/v2/xml"
)

// ErrInvalidSignature is wrapped by every error Verify returns about the signature itself (as
// opposed to XML that cannot be read at all): a digest that does not match, a SignatureValue
// the certificate does not verify, a certificate that is not the one SignedProperties names.
var ErrInvalidSignature = errors.New("signer: invalid signature")

// Verification is what Verify learns from a valid signature.
type Verification struct {
	// Certificate is the signer's certificate, taken from ds:KeyInfo. Verify checks that it
	// produced the signature and that it is the one xades:SigningCertificate names; it does not
	// check its chain of trust, its validity period or whether it was revoked.
	Certificate *x509.Certificate
	// SigningTime is xades:SigningTime, zero when the signature has none.
	SigningTime time.Time
	// Role is xades:ClaimedRole: "supplier" or "third party" on a document, empty when absent.
	Role string
}

// Verify checks the XAdES signature of a signed UBL document, such as the Invoice, CreditNote
// or DebitNote a supplier sends, or an ApplicationResponse: that ds:SignatureValue is the
// signature of ds:SignedInfo by the certificate in ds:KeyInfo, that every ds:Reference's digest
// matches what it points to, that one of them is the whole document (URI="", enveloped), and
// that xades:SigningCertificate names that same certificate.
//
// It is the inverse of Sign and accepts what technology providers use: inclusive or exclusive
// C14N (with or without comments) and RSA with SHA-1, SHA-256, SHA-384 or SHA-512. It checks
// only the cryptography: whether the document is accepted by DIAN, or who it was issued to, is
// the caller's to confirm.
func Verify(signed []byte) (*Verification, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(signed); err != nil {
		return nil, fmt.Errorf("signer: read XML: %w", err)
	}
	root := doc.Root()
	if root == nil {
		return nil, errors.New("signer: empty XML")
	}
	sig := findNS(root, ubl.NSDs, "Signature")
	if sig == nil {
		return nil, fmt.Errorf("%w: the document has no ds:Signature", ErrInvalidSignature)
	}
	signedInfo := childNS(sig, ubl.NSDs, "SignedInfo")
	if signedInfo == nil {
		return nil, fmt.Errorf("%w: ds:Signature has no ds:SignedInfo", ErrInvalidSignature)
	}
	signedInfoC14N, err := canonicalizerOf(childNS(signedInfo, ubl.NSDs, "CanonicalizationMethod"))
	if err != nil {
		return nil, err
	}

	cert, err := keyInfoCertificate(sig)
	if err != nil {
		return nil, err
	}
	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("%w: the certificate's key is not RSA", ErrInvalidSignature)
	}
	hash, err := signatureHash(attrOf(childNS(signedInfo, ubl.NSDs, "SignatureMethod"), "Algorithm"))
	if err != nil {
		return nil, err
	}
	canonSignedInfo, err := signedInfoC14N.Canonicalize(signedInfo)
	if err != nil {
		return nil, fmt.Errorf("signer: canonicalize SignedInfo: %w", err)
	}
	value, err := decodeBase64(childNS(sig, ubl.NSDs, "SignatureValue"))
	if err != nil {
		return nil, fmt.Errorf("%w: ds:SignatureValue: %v", ErrInvalidSignature, err)
	}
	h := hash.New()
	h.Write(canonSignedInfo)
	if err := rsa.VerifyPKCS1v15(pub, hash, h.Sum(nil), value); err != nil {
		return nil, fmt.Errorf("%w: ds:SignatureValue does not verify with the certificate", ErrInvalidSignature)
	}

	whole := false
	for _, ref := range childrenNS(signedInfo, ubl.NSDs, "Reference") {
		uri := ref.SelectAttrValue("URI", "")
		var target *etree.Element
		if uri == "" {
			// Enveloped: the document without its signature, read again so the tree in hand
			// keeps it for the other references.
			if target, err = withoutSignature(signed); err != nil {
				return nil, err
			}
			whole = true
		} else {
			if target = findByID(root, strings.TrimPrefix(uri, "#")); target == nil || !strings.HasPrefix(uri, "#") {
				return nil, fmt.Errorf("%w: ds:Reference %q points to nothing", ErrInvalidSignature, uri)
			}
		}
		if err := checkDigest(ref, target); err != nil {
			return nil, err
		}
	}
	if !whole {
		return nil, fmt.Errorf("%w: no ds:Reference covers the whole document", ErrInvalidSignature)
	}

	v := &Verification{Certificate: cert}
	if props := findNS(sig, ubl.NSXades, "SignedProperties"); props != nil {
		if err := checkSigningCertificate(props, cert); err != nil {
			return nil, err
		}
		// A time in another layout stays zero: it is informative, not part of the check.
		if t := findNS(props, ubl.NSXades, "SigningTime"); t != nil {
			v.SigningTime, _ = time.Parse(time.RFC3339Nano, strings.TrimSpace(t.Text()))
		}
		if r := findNS(props, ubl.NSXades, "ClaimedRole"); r != nil {
			v.Role = strings.TrimSpace(r.Text())
		}
	}
	return v, nil
}

func keyInfoCertificate(sig *etree.Element) (*x509.Certificate, error) {
	el := findNS(childNS(sig, ubl.NSDs, "KeyInfo"), ubl.NSDs, "X509Certificate")
	if el == nil {
		return nil, fmt.Errorf("%w: ds:KeyInfo has no ds:X509Certificate", ErrInvalidSignature)
	}
	der, err := decodeBase64(el)
	if err != nil {
		return nil, fmt.Errorf("%w: ds:X509Certificate: %v", ErrInvalidSignature, err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, fmt.Errorf("%w: ds:X509Certificate: %v", ErrInvalidSignature, err)
	}
	return cert, nil
}

// checkDigest applies the reference's transforms (the enveloped signature, already done by the
// caller, and a canonicalization; inclusive C14N 1.0 when none is named) and compares the
// digest.
func checkDigest(ref, target *etree.Element) error {
	c14n := dsig.Canonicalizer(canonicalizer)
	for _, tr := range childrenNS(childNS(ref, ubl.NSDs, "Transforms"), ubl.NSDs, "Transform") {
		if tr.SelectAttrValue("Algorithm", "") == envelopedSignatureAlgo {
			continue
		}
		var err error
		if c14n, err = canonicalizerOf(tr); err != nil {
			return err
		}
	}
	hash, err := digestHash(attrOf(childNS(ref, ubl.NSDs, "DigestMethod"), "Algorithm"))
	if err != nil {
		return err
	}
	want, err := decodeBase64(childNS(ref, ubl.NSDs, "DigestValue"))
	if err != nil {
		return fmt.Errorf("%w: ds:DigestValue: %v", ErrInvalidSignature, err)
	}
	canon, err := c14n.Canonicalize(target)
	if err != nil {
		return fmt.Errorf("signer: canonicalize %s: %w", target.Tag, err)
	}
	h := hash.New()
	h.Write(canon)
	if subtle.ConstantTimeCompare(h.Sum(nil), want) != 1 {
		return fmt.Errorf("%w: the digest of %q does not match (the document was changed after signing)",
			ErrInvalidSignature, ref.SelectAttrValue("URI", ""))
	}
	return nil
}

// checkSigningCertificate confirms xades:SigningCertificate names the certificate that signed.
func checkSigningCertificate(props *etree.Element, cert *x509.Certificate) error {
	certs := childrenNS(findNS(props, ubl.NSXades, "SigningCertificate"), ubl.NSXades, "Cert")
	for _, c := range certs {
		digest := childNS(c, ubl.NSXades, "CertDigest")
		hash, err := digestHash(attrOf(childNS(digest, ubl.NSDs, "DigestMethod"), "Algorithm"))
		if err != nil {
			return err
		}
		want, err := decodeBase64(childNS(digest, ubl.NSDs, "DigestValue"))
		if err != nil {
			continue
		}
		h := hash.New()
		h.Write(cert.Raw)
		if bytes.Equal(h.Sum(nil), want) {
			return nil
		}
	}
	if len(certs) == 0 {
		return fmt.Errorf("%w: xades:SignedProperties has no xades:SigningCertificate", ErrInvalidSignature)
	}
	return fmt.Errorf("%w: xades:SigningCertificate does not name the certificate that signed", ErrInvalidSignature)
}

func withoutSignature(signed []byte) (*etree.Element, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(signed); err != nil {
		return nil, fmt.Errorf("signer: read XML: %w", err)
	}
	root := doc.Root()
	sig := findNS(root, ubl.NSDs, "Signature")
	sig.Parent().RemoveChild(sig)
	return root, nil
}

// Canonicalization algorithms a received signature may use: DIAN's technology providers sign with
// inclusive C14N 1.0, as Sign does, or with exclusive C14N, with or without comments.
const (
	c14nInclusiveComments = "http://www.w3.org/TR/2001/REC-xml-c14n-20010315#WithComments"
	c14nExclusive         = "http://www.w3.org/2001/10/xml-exc-c14n#"
	c14nExclusiveComments = "http://www.w3.org/2001/10/xml-exc-c14n#WithComments"
)

// canonicalizerOf is the canonicalization a ds:CanonicalizationMethod or ds:Transform names, with
// the ec:InclusiveNamespaces prefix list of an exclusive one.
func canonicalizerOf(el *etree.Element) (dsig.Canonicalizer, error) {
	alg := attrOf(el, "Algorithm")
	prefixes := attrOf(childNS(el, c14nExclusive, "InclusiveNamespaces"), "PrefixList")
	switch alg {
	case string(canonicalizer.Algorithm()):
		return canonicalizer, nil
	case c14nInclusiveComments:
		return dsig.MakeC14N10WithCommentsCanonicalizer(), nil
	case c14nExclusive:
		return inScope{dsig.MakeC14N10ExclusiveCanonicalizerWithPrefixList(prefixes)}, nil
	case c14nExclusiveComments:
		return inScope{dsig.MakeC14N10ExclusiveWithCommentsCanonicalizerWithPrefixList(prefixes)}, nil
	}
	return nil, fmt.Errorf("%w: canonicalization %q is not supported", ErrInvalidSignature, alg)
}

// inScope canonicalizes a copy of the element that declares every namespace in scope from its
// ancestors: goxmldsig's exclusive canonicalizer only reads the element's own declarations, while
// exclusive C14N renders those of its ancestors that it visibly uses. Declaring the others changes
// nothing, since exclusive C14N leaves out the unused ones.
type inScope struct{ dsig.Canonicalizer }

func (c inScope) Canonicalize(el *etree.Element) ([]byte, error) {
	cp := el.Copy()
	declared := map[string]bool{}
	for _, a := range cp.Attr {
		if a.Space == "xmlns" || (a.Space == "" && a.Key == "xmlns") {
			declared[a.Space+":"+a.Key] = true
		}
	}
	for p := el.Parent(); p != nil; p = p.Parent() {
		for _, a := range p.Attr {
			isNS := a.Space == "xmlns" || (a.Space == "" && a.Key == "xmlns")
			if !isNS || declared[a.Space+":"+a.Key] {
				continue
			}
			declared[a.Space+":"+a.Key] = true
			cp.Attr = append(cp.Attr, a)
		}
	}
	return c.Canonicalizer.Canonicalize(cp)
}

func signatureHash(alg string) (crypto.Hash, error) {
	switch alg {
	case "http://www.w3.org/2000/09/xmldsig#rsa-sha1":
		return crypto.SHA1, nil
	case signatureMethodRSASHA256:
		return crypto.SHA256, nil
	case "http://www.w3.org/2001/04/xmldsig-more#rsa-sha384":
		return crypto.SHA384, nil
	case "http://www.w3.org/2001/04/xmldsig-more#rsa-sha512":
		return crypto.SHA512, nil
	}
	return 0, fmt.Errorf("%w: signature method %q is not supported", ErrInvalidSignature, alg)
}

func digestHash(alg string) (crypto.Hash, error) {
	switch alg {
	case "http://www.w3.org/2000/09/xmldsig#sha1":
		return crypto.SHA1, nil
	case digestMethodSHA256:
		return crypto.SHA256, nil
	case "http://www.w3.org/2001/04/xmldsig-more#sha384":
		return crypto.SHA384, nil
	case "http://www.w3.org/2001/04/xmlenc#sha512":
		return crypto.SHA512, nil
	}
	return 0, fmt.Errorf("%w: digest method %q is not supported", ErrInvalidSignature, alg)
}

func decodeBase64(el *etree.Element) ([]byte, error) {
	if el == nil {
		return nil, errors.New("missing")
	}
	// Providers wrap long base64 values in lines.
	return base64.StdEncoding.DecodeString(strings.Join(strings.Fields(el.Text()), ""))
}

func attrOf(el *etree.Element, name string) string {
	if el == nil {
		return ""
	}
	return el.SelectAttrValue(name, "")
}

// childNS, childrenNS and findNS match elements by namespace URI and local name, so they work
// whatever prefixes the signer chose.
func childNS(el *etree.Element, ns, local string) *etree.Element {
	if el == nil {
		return nil
	}
	for _, c := range el.ChildElements() {
		if c.Tag == local && c.NamespaceURI() == ns {
			return c
		}
	}
	return nil
}

func childrenNS(el *etree.Element, ns, local string) []*etree.Element {
	if el == nil {
		return nil
	}
	var out []*etree.Element
	for _, c := range el.ChildElements() {
		if c.Tag == local && c.NamespaceURI() == ns {
			out = append(out, c)
		}
	}
	return out
}

func findNS(el *etree.Element, ns, local string) *etree.Element {
	if el == nil {
		return nil
	}
	for _, c := range el.ChildElements() {
		if c.Tag == local && c.NamespaceURI() == ns {
			return c
		}
		if f := findNS(c, ns, local); f != nil {
			return f
		}
	}
	return nil
}

func findByID(el *etree.Element, id string) *etree.Element {
	if el.SelectAttrValue("Id", "") == id {
		return el
	}
	for _, c := range el.ChildElements() {
		if f := findByID(c, id); f != nil {
			return f
		}
	}
	return nil
}
