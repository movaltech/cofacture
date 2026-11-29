// Copyright (c) 2026 Diego Montoya
// SPDX-License-Identifier: AGPL-3.0

// Package reader reads the electronic documents a company receives from its suppliers: the
// AttachedDocument (the container DIAN's technical annex has the issuer deliver), the signed
// Invoice, CreditNote or DebitNote by itself, or the ZIP a supplier e-mails with one of them
// and its PDF. It is the inverse of package builder: it knows where the annex puts each value
// and hands them back as plain Go values.
//
// Like the rest of cofacture it holds no business rules: it does not decide whether the
// document is addressed to the reader's company, whether DIAN accepted it, or what to do with
// it. Verifying its signature is signer.Verify, on Received.XML.
package reader

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/beevik/etree"
)

// MaxSize is the largest XML file Read accepts, inside a ZIP or not: a real invoice with
// thousands of lines stays well under it, and it bounds what a hostile ZIP can expand into.
const MaxSize = 20 << 20

// ErrNotADocument is wrapped by Read and Parse when the input is readable but is not a document
// this package reads: a ZIP without an XML, an XML whose root is not an AttachedDocument,
// Invoice, CreditNote or DebitNote, a container that wraps nothing.
var ErrNotADocument = errors.New("reader: not an electronic document")

// Received is what Read finds in what a supplier sent.
type Received struct {
	// Document is the electronic document itself.
	Document *Document
	// XML is the signed document, byte for byte as signed, for signer.Verify and for keeping.
	XML []byte
	// Container is the AttachedDocument, nil when the document came by itself.
	Container []byte
	// Validation is DIAN's validation of the document the container carries, nil when it came
	// by itself or the container has none.
	Validation *Validation
}

// Validation is DIAN's ApplicationResponse for the document, as the AttachedDocument carries it
// in cac:ParentDocumentLineReference. It says what DIAN answered when the issuer sent it; it
// is still the caller's to ask DIAN (soap.Client.GetStatus with the CUFE) if it needs proof.
type Validation struct {
	// ResultCode is cbc:ValidationResultCode, "02" when DIAN validated the document.
	ResultCode string
	Date       string // cbc:ValidationDate
	Time       string // cbc:ValidationTime
	// DocumentUUID is the CUFE or CUDE the validation is about, to compare with the document's.
	DocumentUUID string
	// XML is DIAN's ApplicationResponse, verbatim; nil when the container does not carry it.
	XML []byte
}

// Read takes the bytes a supplier sent: a ZIP, an AttachedDocument or a bare signed document.
func Read(data []byte) (*Received, error) {
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		xml, err := fromZIP(data)
		if err != nil {
			return nil, err
		}
		data = xml
	}
	if len(data) > MaxSize {
		return nil, fmt.Errorf("reader: the XML is larger than %d bytes", MaxSize)
	}
	root, err := readRoot(data)
	if err != nil {
		return nil, err
	}
	if root.Tag != "AttachedDocument" {
		doc, err := parseRoot(root)
		if err != nil {
			return nil, err
		}
		return &Received{Document: doc, XML: data}, nil
	}
	return fromContainer(root, data)
}

// Parse reads a bare signed document (Invoice, CreditNote or DebitNote), such as the one
// soap.Client.GetXMLByDocumentKey returns.
func Parse(signed []byte) (*Document, error) {
	root, err := readRoot(signed)
	if err != nil {
		return nil, err
	}
	return parseRoot(root)
}

func readRoot(data []byte) (*etree.Element, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(data); err != nil {
		return nil, fmt.Errorf("reader: read XML: %w", err)
	}
	if doc.Root() == nil {
		return nil, fmt.Errorf("%w: the XML is empty", ErrNotADocument)
	}
	return doc.Root(), nil
}

func fromContainer(root *etree.Element, data []byte) (*Received, error) {
	inner := allText(path2(root, "cac:Attachment", "cac:ExternalReference", "cbc:Description"))
	if strings.TrimSpace(inner) == "" {
		return nil, fmt.Errorf("%w: the AttachedDocument carries no document", ErrNotADocument)
	}
	xml := []byte(strings.TrimSpace(inner))
	innerRoot, err := readRoot(xml)
	if err != nil {
		return nil, fmt.Errorf("reader: the document inside the AttachedDocument: %w", err)
	}
	doc, err := parseRoot(innerRoot)
	if err != nil {
		return nil, err
	}
	r := &Received{Document: doc, XML: xml, Container: data}
	if ref := path2(root, "cac:ParentDocumentLineReference", "cac:DocumentReference"); ref != nil {
		v := &Validation{DocumentUUID: text(child(ref, "cbc:UUID"))}
		if res := child(ref, "cac:ResultOfVerification"); res != nil {
			v.ResultCode = text(child(res, "cbc:ValidationResultCode"))
			v.Date = text(child(res, "cbc:ValidationDate"))
			v.Time = text(child(res, "cbc:ValidationTime"))
		}
		if ar := strings.TrimSpace(allText(path2(ref, "cac:Attachment", "cac:ExternalReference", "cbc:Description"))); ar != "" {
			v.XML = []byte(ar)
		}
		r.Validation = v
	}
	return r, nil
}

// allText joins every piece of text of el: a provider may write the embedded XML as one CDATA
// section, several, or escaped text, with whitespace around it.
func allText(el *etree.Element) string {
	if el == nil {
		return ""
	}
	var b strings.Builder
	for _, t := range el.Child {
		if cd, ok := t.(*etree.CharData); ok {
			b.WriteString(cd.Data)
		}
	}
	return b.String()
}

// fromZIP returns the one XML a supplier's ZIP carries, preferring the AttachedDocument when
// there are more (some providers add the bare invoice next to it).
func fromZIP(data []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("reader: read ZIP: %w", err)
	}
	var found [][]byte
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !strings.EqualFold(path.Ext(f.Name), ".xml") {
			continue
		}
		if f.UncompressedSize64 > MaxSize {
			return nil, fmt.Errorf("reader: %s is larger than %d bytes", f.Name, MaxSize)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("reader: open %s: %w", f.Name, err)
		}
		content, err := io.ReadAll(io.LimitReader(rc, MaxSize+1))
		_ = rc.Close()
		if err != nil {
			return nil, fmt.Errorf("reader: read %s: %w", f.Name, err)
		}
		if len(content) > MaxSize {
			return nil, fmt.Errorf("reader: %s is larger than %d bytes", f.Name, MaxSize)
		}
		found = append(found, content)
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("%w: the ZIP has no XML", ErrNotADocument)
	case 1:
		return found[0], nil
	}
	for _, x := range found {
		if root, err := readRoot(x); err == nil && root.Tag == "AttachedDocument" {
			return x, nil
		}
	}
	return nil, fmt.Errorf("%w: the ZIP has %d XML files and none is an AttachedDocument", ErrNotADocument, len(found))
}

// Kind is the UBL document Read found.
type Kind string

const (
	KindInvoice    Kind = "Invoice"
	KindCreditNote Kind = "CreditNote"
	KindDebitNote  Kind = "DebitNote"
)
