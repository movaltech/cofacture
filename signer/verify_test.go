// Copyright (c) 2026 Diego Montoya
// SPDX-License-Identifier: AGPL-3.0

package signer

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/beevik/etree"
	"github.com/movaltech/cofacture/v2/domain"
	ubl "github.com/movaltech/cofacture/v2/xml"
	dsig "github.com/russellhaering/goxmldsig"
)

// signGolden signs the builder's invoice golden file, as a supplier would before sending it.
func signGolden(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../builder/testdata/invoice_golden.xml")
	if err != nil {
		t.Fatal(err)
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(raw); err != nil {
		t.Fatal(err)
	}
	// The golden file is indented; a real document is signed as built, without it.
	doc.Unindent()
	exts := childrenNS(childNS(doc.Root(), ubl.NSExt, "UBLExtensions"), ubl.NSExt, "UBLExtension")
	placeholder := childNS(exts[len(exts)-1], ubl.NSExt, "ExtensionContent")
	cert, key := generateTestCert(t)
	signingTime := time.Date(2026, 11, 29, 10, 0, 0, 0, domain.Bogota)
	if err := New(cert, key).Sign(doc.Root(), placeholder, "supplier", signingTime); err != nil {
		t.Fatal(err)
	}
	out, err := doc.WriteToBytes()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestVerify(t *testing.T) {
	signed := signGolden(t)

	t.Run("a signed invoice verifies", func(t *testing.T) {
		v, err := Verify(signed)
		if err != nil {
			t.Fatalf("Verify: %v", err)
		}
		if v.Certificate.Subject.CommonName != "Test" || v.Role != "supplier" || !v.SigningTime.Equal(time.Date(2026, 11, 29, 10, 0, 0, 0, domain.Bogota)) {
			t.Errorf("verification = %+v", v)
		}
	})

	t.Run("a changed value breaks the document's digest", func(t *testing.T) {
		changed := bytes.Replace(signed, []byte("<cbc:PayableAmount currencyID=\"COP\">"), []byte("<cbc:PayableAmount currencyID=\"COP\">9"), 1)
		if bytes.Equal(changed, signed) {
			t.Fatal("the golden invoice has no PayableAmount to change")
		}
		if _, err := Verify(changed); !errors.Is(err, ErrInvalidSignature) || !strings.Contains(err.Error(), "digest") {
			t.Fatalf("Verify = %v; want a digest mismatch", err)
		}
	})

	t.Run("another certificate in KeyInfo does not verify", func(t *testing.T) {
		other, _ := generateTestCert(t)
		doc := etree.NewDocument()
		if err := doc.ReadFromBytes(signed); err != nil {
			t.Fatal(err)
		}
		findNS(doc.Root(), ubl.NSDs, "X509Certificate").SetText(base64.StdEncoding.EncodeToString(other.Raw))
		out, _ := doc.WriteToBytes()
		if _, err := Verify(out); !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("Verify = %v; want an invalid signature", err)
		}
	})

	t.Run("indentation added after signing breaks it", func(t *testing.T) {
		doc := etree.NewDocument()
		if err := doc.ReadFromBytes(signed); err != nil {
			t.Fatal(err)
		}
		doc.Indent(2)
		out, _ := doc.WriteToBytes()
		if _, err := Verify(out); !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("Verify = %v; want an invalid signature", err)
		}
	})

	t.Run("an unsigned document", func(t *testing.T) {
		raw, _ := os.ReadFile("../builder/testdata/invoice_golden.xml")
		if _, err := Verify(raw); !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("Verify = %v; want no signature", err)
		}
		if _, err := Verify([]byte("not xml")); err == nil || errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("Verify = %v; want a read error", err)
		}
	})
}

// TestSignCData signs a document carrying CDATA, as the AttachedDocument does: its digest is
// over the CDATA's text, as C14N and every verifier read it, and the CDATA stays in the XML.
func TestSignCData(t *testing.T) {
	root, placeholder := newTestDoc()
	root.CreateElement("cbc:Description").CreateCData(`<Invoice><cbc:ID>FE1 & 2</cbc:ID></Invoice>`)
	cert, key := generateTestCert(t)
	if err := New(cert, key).Sign(root, placeholder, "", time.Now().In(domain.Bogota)); err != nil {
		t.Fatal(err)
	}
	doc := etree.NewDocument()
	doc.SetRoot(root)
	out, err := doc.WriteToBytes()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("<![CDATA[<Invoice>")) {
		t.Errorf("the CDATA was not kept: %s", out)
	}
	if _, err := Verify(out); err != nil {
		t.Fatalf("a signed document with CDATA does not verify: %v", err)
	}
}

// TestVerifyExclusiveC14N verifies a signature made with exclusive C14N, as some technology
// providers sign, with ds declared on the root rather than on the signature.
func TestVerifyExclusiveC14N(t *testing.T) {
	cert, key := generateTestCert(t)
	doc := etree.NewDocument()
	if err := doc.ReadFromString(`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2" xmlns:ds="http://www.w3.org/2000/09/xmldsig#"><cbc:ID>FE1</cbc:ID><cbc:PayableAmount>100.00</cbc:PayableAmount></Invoice>`); err != nil {
		t.Fatal(err)
	}
	ctx := dsig.NewDefaultSigningContext(dsig.TLSCertKeyStore(tls.Certificate{Certificate: [][]byte{cert.Raw}, PrivateKey: key}))
	ctx.Canonicalizer = dsig.MakeC14N10ExclusiveCanonicalizerWithPrefixList("")
	ctx.Prefix = "ds"
	signed, err := ctx.SignEnveloped(doc.Root())
	if err != nil {
		t.Fatal(err)
	}
	out := etree.NewDocument()
	out.SetRoot(signed)
	raw, err := out.WriteToBytes()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(raw); err != nil {
		t.Fatalf("exclusive C14N: %v", err)
	}
	if _, err := Verify(bytes.Replace(raw, []byte("100.00"), []byte("900.00"), 1)); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("a changed amount verifies: %v", err)
	}
}
