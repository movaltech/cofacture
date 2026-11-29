// Copyright (c) 2026 Diego Montoya
// SPDX-License-Identifier: AGPL-3.0

package event_test

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/movaltech/cofacture/v2/builder"
	"github.com/movaltech/cofacture/v2/domain"
	"github.com/movaltech/cofacture/v2/event"
	"github.com/movaltech/cofacture/v2/qr"
	"github.com/movaltech/cofacture/v2/signer"
	cfzip "github.com/movaltech/cofacture/v2/zip"
)

// TestEventPipeline runs an acquirer's Recibo del Bien through what SendEventUpdateStatus
// receives: the CUDE, the XML, the signature (verified back) and the ZIP, as for an invoice.
func TestEventPipeline(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(3), Subject: pkix.Name{CommonName: "Mi Empresa"}, NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)

	cufe := strings.Repeat("ab", 48)
	ev := domain.Event{
		EnvironmentCode: "2", ID: "3", IssueDate: "2026-11-29", IssueTime: "09:00:00-05:00",
		DocumentReference: domain.EventDocumentReference{Prefix: "FE", Number: "77", CUFE: cufe, HashType: "CUFE-SHA384", DocumentTypeCode: "01"},
		// The acquirer sends it to the issuer.
		Sender:           domain.EventParty{Name: "MI EMPRESA S.A.S.", Identification: domain.Identification{Number: "900123456", TypeCode: "31", VerificationCode: "8"}, TaxSchemeCode: "01", TaxSchemeName: "IVA"},
		Receiver:         domain.EventParty{Name: "PROVEEDOR S.A.S.", Identification: domain.Identification{Number: "800100200", TypeCode: "31", VerificationCode: "1"}, TaxSchemeCode: "01", TaxSchemeName: "IVA"},
		SoftwareProvider: domain.SoftwareProvider{ProviderIdentification: domain.Identification{Number: "900123456", TypeCode: "31", VerificationCode: "8"}, SoftwareID: "sw-1"},
	}
	ev.CUDE = event.Compute(ev.ID, ev.IssueDate, ev.IssueTime, "900123456", "800100200", event.ResponseCodeRecibidoBien, "FE77", "01", "12345")
	ev.QRURL = qr.URL(ev.EnvironmentCode, cufe)

	tree, err := builder.BuildRecibidoBien(ev)
	if err != nil {
		t.Fatal(err)
	}
	placeholder, err := builder.SignaturePlaceholder(tree)
	if err != nil {
		t.Fatal(err)
	}
	if err := signer.New(cert, key).Sign(tree.Root(), placeholder, "supplier", time.Now().In(domain.Bogota)); err != nil {
		t.Fatal(err)
	}
	signed, err := tree.WriteToBytes()
	if err != nil {
		t.Fatal(err)
	}
	if v, err := signer.Verify(signed); err != nil || v.Certificate.Subject.CommonName != "Mi Empresa" {
		t.Fatalf("the signed event does not verify: %v", err)
	}
	if !bytes.Contains(signed, []byte(ev.CUDE)) || !bytes.Contains(signed, []byte(">032<")) {
		t.Error("the event lacks its CUDE or its response code")
	}

	name := cfzip.DocumentFileName(cfzip.KindApplicationResponse, "900123456", cfzip.SoftwarePropioCode, 2026, 3)
	if !strings.HasPrefix(name, "ar") || !strings.HasSuffix(name, ".xml") {
		t.Errorf("file name = %q", name)
	}
	pkg, err := cfzip.Build([]cfzip.File{{Name: name, Content: signed}})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(pkg), int64(len(pkg)))
	if err != nil || len(zr.File) != 1 || zr.File[0].Name != name {
		t.Fatalf("zip = %v, %v", zr, err)
	}
	rc, _ := zr.File[0].Open()
	inside, _ := io.ReadAll(rc)
	if !bytes.Equal(inside, signed) {
		t.Error("the ZIP does not carry the signed event as is")
	}
}
