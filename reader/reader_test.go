// Copyright (c) 2026 Diego Montoya
// SPDX-License-Identifier: AGPL-3.0

package reader_test

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/beevik/etree"
	"github.com/movaltech/cofacture/v2/builder"
	"github.com/movaltech/cofacture/v2/domain"
	"github.com/movaltech/cofacture/v2/reader"
	"github.com/movaltech/cofacture/v2/signer"
	"github.com/movaltech/decimal"
)

// supplierInvoice is what a supplier issues to the company: $1.000.000 plus IVA, on credit,
// with ReteFuente informed as a self-withholding.
func supplierInvoice() domain.Document {
	iva := domain.Tax{TaxableAmountCents: 100000000, TaxAmountCents: 19000000, Percent: decimal.MustParse("19"), TypeCode: "01", TypeName: "IVA"}
	return domain.Document{
		ProfileID: "DIAN 2.1: Factura Electrónica de Venta", EnvironmentCode: "2", OperationTypeCode: "10",
		DocumentTypeCode: "01", HashType: "CUFE-SHA384", Prefix: "FE", Number: "77",
		IssueDate: "2026-11-20", IssueTime: "10:00:00-05:00", DueDate: "2026-12-20", Note: "Pedido 4410",
		CurrencyCode: "COP", OrderReferenceNumber: "OC-12",
		Supplier: domain.Party{
			EntityTypeCode: "1", Identification: domain.Identification{Number: "800100200", TypeCode: "31", VerificationCode: "1"},
			Name: "PROVEEDOR S.A.S.", TaxRegimeCode: "48", LiabilityCodes: []string{"O-13", "O-15"},
			IndustryClassificationCodes: []string{"4661"}, TaxSchemeCode: "01", TaxSchemeName: "IVA",
			Address: domain.Address{Line: "Calle 1 # 2-3", CityCode: "05001", CityName: "Medellín", StateCode: "05", StateName: "Antioquia", CountryCode: "CO", CountryName: "Colombia"},
			Phone:   "6041234567", Email: "facturas@proveedor.co",
		},
		Customer: domain.Party{
			EntityTypeCode: "1", Identification: domain.Identification{Number: "900123456", TypeCode: "31", VerificationCode: "8"},
			Name: "MI EMPRESA S.A.S.", TaxRegimeCode: "48", LiabilityCodes: []string{"R-99-PN"}, TaxSchemeCode: "01", TaxSchemeName: "IVA",
			Email: "compras@miempresa.co",
		},
		PaymentMeans: []domain.PaymentMean{{Code: "2", PaymentMethodCode: "ZZZ", DueDate: "2026-12-20"}},
		HeaderTaxes:  []domain.Tax{iva},
		WithholdingTaxes: []domain.Tax{
			{TaxableAmountCents: 100000000, TaxAmountCents: 2500000, Percent: decimal.MustParse("2.5"), TypeCode: "06", TypeName: "ReteRenta"},
		},
		Totals: domain.Totals{LineExtensionCents: 100000000, TaxExclusiveCents: 100000000, TaxInclusiveCents: 119000000, PayableCents: 119000000},
		Lines: []domain.Line{{
			Description: "Cemento gris 50 kg", Quantity: decimal.MustParse("40"), UnitCode: "94",
			LineExtensionCents: 100000000, UnitPriceCents: 2500000, ItemCode: "CEM50",
			ItemTypeCode: "999", ItemTypeName: "Estándar de adopción del contribuyente", BrandName: "Argos",
			Taxes: []domain.Tax{iva},
		}},
		NumberingRange:   domain.NumberingRange{AuthorizedCode: "18760000001", Prefix: "FE", StartNumber: "1", EndNumber: "1000", StartDate: "2026-01-01", EndDate: "2027-01-01"},
		SoftwareProvider: domain.SoftwareProvider{ProviderIdentification: domain.Identification{Number: "800100200", TypeCode: "31", VerificationCode: "1"}, SoftwareID: "s"},
		CUFE:             "a1b2c3",
	}
}

func testSigner(t *testing.T) *signer.Signer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "Proveedor"}, NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	return signer.New(cert, key)
}

func sign(t *testing.T, s *signer.Signer, tree *etree.Document, role string) []byte {
	t.Helper()
	placeholder, err := builder.SignaturePlaceholder(tree)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Sign(tree.Root(), placeholder, role, time.Now().In(domain.Bogota)); err != nil {
		t.Fatal(err)
	}
	out, err := tree.WriteToBytes()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// delivered is the signed invoice and the AttachedDocument a supplier would e-mail.
func delivered(t *testing.T) (signed, container []byte) {
	t.Helper()
	s := testSigner(t)
	tree, err := builder.BuildInvoice(supplierInvoice())
	if err != nil {
		t.Fatal(err)
	}
	signed = sign(t, s, tree, "supplier")
	ad, err := builder.BuildInvoiceAttachedDocument(domain.AttachedDocument{
		EnvironmentCode: "2", ID: "9", IssueDate: "2026-11-20", IssueTime: "10:05:00-05:00", ParentDocumentID: "FE77",
		Sender:        domain.AttachedPartyInfo{Name: "PROVEEDOR S.A.S.", Identification: domain.Identification{Number: "800100200", TypeCode: "31", VerificationCode: "1"}, TaxSchemeCode: "01", TaxSchemeName: "IVA"},
		Receiver:      domain.AttachedPartyInfo{Name: "MI EMPRESA S.A.S.", Identification: domain.Identification{Number: "900123456", TypeCode: "31", VerificationCode: "8"}, TaxSchemeCode: "01", TaxSchemeName: "IVA"},
		AttachmentXML: string(signed),
		ValidationResults: []domain.ValidationResult{{
			LineID: "1", DocumentID: "FE77", DocumentCUFE: "a1b2c3", DocumentHashType: "CUFE-SHA384", DocumentIssueDate: "2026-11-20",
			ApplicationResponseXML: `<ApplicationResponse><cbc:ResponseCode xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">02</cbc:ResponseCode></ApplicationResponse>`,
			ValidatorID:            "Unidad Especial Dirección de Impuestos y Aduanas Nacionales", ValidationResultCode: "02",
			ValidationDate: "2026-11-20", ValidationTime: "10:01:00-05:00",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return signed, sign(t, s, ad, "")
}

func zipOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(content)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRead(t *testing.T) {
	signed, container := delivered(t)

	check := func(t *testing.T, r *reader.Received) {
		t.Helper()
		d := r.Document
		if d.Kind != reader.KindInvoice || d.TypeCode != "01" || d.ID != "FE77" || d.Prefix != "FE" || d.UUID != "a1b2c3" ||
			d.UUIDScheme != "CUFE-SHA384" || d.EnvironmentCode != "2" || d.IssueDate != "2026-11-20" || d.DueDate != "2026-12-20" ||
			d.Currency != "COP" || d.OrderReference != "OC-12" || len(d.Notes) != 1 {
			t.Errorf("header = %+v", d)
		}
		if s := d.Supplier; s.Identification.Number != "800100200" || s.Identification.TypeCode != "31" || s.Identification.VerificationCode != "1" ||
			s.Name != "PROVEEDOR S.A.S." || s.EntityTypeCode != "1" || len(s.LiabilityCodes) != 2 || s.TaxRegimeCode != "48" ||
			s.Address.CityCode != "05001" || s.Email != "facturas@proveedor.co" {
			t.Errorf("supplier = %+v", s)
		}
		if c := d.Customer; c.Identification.Number != "900123456" || c.Name != "MI EMPRESA S.A.S." {
			t.Errorf("customer = %+v", c)
		}
		if len(d.PaymentMeans) != 1 || d.PaymentMeans[0].FormCode != "2" || d.PaymentMeans[0].DueDate != "2026-12-20" {
			t.Errorf("payment = %+v", d.PaymentMeans)
		}
		if len(d.Taxes) != 1 || d.Taxes[0].Amount.String() != "190000.00" || d.Taxes[0].Subtotals[0].TypeCode != "01" ||
			d.Taxes[0].Subtotals[0].Percent.String() != "19.00" || d.Taxes[0].Subtotals[0].TaxableAmount.String() != "1000000.00" {
			t.Errorf("taxes = %+v", d.Taxes)
		}
		if len(d.Withholdings) != 1 || d.Withholdings[0].Subtotals[0].TypeCode != "06" || d.Withholdings[0].Amount.String() != "25000.00" {
			t.Errorf("withholdings = %+v", d.Withholdings)
		}
		if d.Totals.Payable.String() != "1190000.00" || d.Totals.LineExtension.String() != "1000000.00" || !d.Totals.Prepaid.IsZero() {
			t.Errorf("totals = %+v", d.Totals)
		}
		if len(d.Lines) != 1 {
			t.Fatalf("lines = %+v", d.Lines)
		}
		if l := d.Lines[0]; l.Quantity.String() != "40.000000" || l.UnitCode != "94" || l.Description != "Cemento gris 50 kg" ||
			l.StandardItemID != "CEM50" || l.StandardItemScheme != "999" || l.Price.String() != "25000.00" || l.BrandName != "Argos" ||
			len(l.Taxes) != 1 || l.Taxes[0].Amount.String() != "190000.00" {
			t.Errorf("line = %+v", l)
		}
		if !bytes.Equal(r.XML, signed) {
			t.Error("XML is not the signed invoice byte for byte")
		}
		if _, err := signer.Verify(r.XML); err != nil {
			t.Errorf("the read XML does not verify: %v", err)
		}
	}

	t.Run("an AttachedDocument", func(t *testing.T) {
		r, err := reader.Read(container)
		if err != nil {
			t.Fatal(err)
		}
		check(t, r)
		if v := r.Validation; v == nil || v.ResultCode != "02" || v.DocumentUUID != "a1b2c3" || v.Date != "2026-11-20" || len(v.XML) == 0 {
			t.Errorf("validation = %+v", r.Validation)
		}
		if !bytes.Equal(r.Container, container) {
			t.Error("Container is not the AttachedDocument")
		}
		if _, err := signer.Verify(r.Container); err != nil {
			t.Errorf("the container does not verify: %v", err)
		}
	})

	t.Run("the bare invoice", func(t *testing.T) {
		r, err := reader.Read(signed)
		if err != nil {
			t.Fatal(err)
		}
		check(t, r)
		if r.Container != nil || r.Validation != nil {
			t.Errorf("a bare invoice has no container: %+v", r)
		}
	})

	t.Run("the ZIP a supplier e-mails", func(t *testing.T) {
		r, err := reader.Read(zipOf(t, map[string][]byte{"ad08001002000262600000009.xml": container, "FE77.pdf": []byte("%PDF-1.4")}))
		if err != nil {
			t.Fatal(err)
		}
		check(t, r)
		// With the bare invoice next to the container, the container wins.
		r, err = reader.Read(zipOf(t, map[string][]byte{"fv.xml": signed, "ad.xml": container}))
		if err != nil || r.Container == nil {
			t.Fatalf("two XML = %v, %v", r, err)
		}
	})

	t.Run("what is not a document", func(t *testing.T) {
		for name, data := range map[string][]byte{
			"a ZIP without XML":  zipOf(t, map[string][]byte{"FE77.pdf": []byte("%PDF")}),
			"two bare XML":       zipOf(t, map[string][]byte{"a.xml": signed, "b.xml": signed}),
			"another root":       []byte(`<Order xmlns="urn:x"/>`),
			"an empty container": []byte(`<AttachedDocument xmlns="urn:oasis:names:specification:ubl:schema:xsd:AttachedDocument-2"/>`),
		} {
			if _, err := reader.Read(data); !errors.Is(err, reader.ErrNotADocument) {
				t.Errorf("%s: %v; want ErrNotADocument", name, err)
			}
		}
		if _, err := reader.Read([]byte("<Invoice")); err == nil {
			t.Error("broken XML read without error")
		}
	})
}

func TestParseNotes(t *testing.T) {
	note := domain.CreditNote{
		Document:            supplierInvoice(),
		CreditNoteTypeCode:  "91",
		BillingReference:    domain.BillingReference{Prefix: "FE", Number: "77", CUFE: "a1b2c3", IssueDate: "2026-11-20", HashType: "CUFE-SHA384"},
		DiscrepancyResponse: &domain.DiscrepancyResponse{ReferenceID: "FE77", ResponseCode: "4", Description: "Ajuste de precio"},
	}
	note.Number, note.HashType, note.CUFE = "NC5", "CUDE-SHA384", "d4e5"
	tree, err := builder.BuildCreditNote(note)
	if err != nil {
		t.Fatal(err)
	}
	signed := sign(t, testSigner(t), tree, "supplier")
	d, err := reader.Parse(signed)
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != reader.KindCreditNote || d.TypeCode != "91" || d.UUIDScheme != "CUDE-SHA384" ||
		len(d.BillingReferences) != 1 || d.BillingReferences[0].UUID != "a1b2c3" || d.BillingReferences[0].ID != "FE77" ||
		len(d.Discrepancies) != 1 || d.Discrepancies[0].ResponseCode != "4" || len(d.Lines) != 1 || d.Totals.Payable.String() != "1190000.00" {
		t.Errorf("credit note = %+v", d)
	}

	debit := domain.DebitNote{Document: supplierInvoice(), BillingReference: note.BillingReference, DiscrepancyResponse: note.DiscrepancyResponse}
	debit.Number = "ND2"
	tree, err = builder.BuildDebitNote(debit)
	if err != nil {
		t.Fatal(err)
	}
	d, err = reader.Parse(sign(t, testSigner(t), tree, "supplier"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != reader.KindDebitNote || d.TypeCode != "92" || len(d.Lines) != 1 || d.Totals.Payable.String() != "1190000.00" {
		t.Errorf("debit note = %+v", d)
	}
}
