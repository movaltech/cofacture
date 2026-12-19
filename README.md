# cofacture

[![CI](https://github.com/movaltech/cofacture/actions/workflows/ci.yml/badge.svg)](https://github.com/movaltech/cofacture/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/movaltech/cofacture/v2.svg)](https://pkg.go.dev/github.com/movaltech/cofacture/v2)
[![License](https://img.shields.io/badge/license-AGPL--3.0-blue)](LICENSE)
[![Go Version](https://img.shields.io/github/go-mod/go-version/movaltech/cofacture)](go.mod)

A Go library for Colombian DIAN electronic documents: UBL 2.1 invoices, notes, support documents, Documento Equivalente and RADIAN events, the electronic payroll, XAdES-EPES digital signing, CUFE/CUDE/CUDS/CUNE computation, reading the documents a company receives, and a SOAP client for DIAN's `WcfDianCustomerServices` web services.

`cofacture` is a **library, not a platform** — no database, no HTTP server, no opinion about how you store your data. You feed it plain Go structs; it hands back signed XML, ready to package and send. You own the pipeline (build → hash → sign → zip → send): nothing here retries on your behalf, persists a consecutive number, or validates a catalog code before putting it where the technical annex says it goes.

---

## Features

- **Full document coverage** — Electronic Sales Invoice, Credit Note, Debit Note, Support Document, Adjustment Note to the Support Document, Attached Document, the five RADIAN acceptance/rejection events, Documento Equivalente Electrónico (POS ticket and its other sub-types), and the electronic payroll.
- **Electronic payroll** — the Documento Soporte de Pago de Nómina Electrónica (`NominaIndividual`) with every earning and deduction of XSD 1.0.6 (overtime and surcharges, vacations, incapacities, leaves, bonuses, severance, loans, withholding…), its Nota de Ajuste (`NominaIndividualDeAjuste`) that replaces or deletes an earlier one, their CUNE, and the text of the QR printed on a payslip.
- **Percentage and nominal taxes** — IVA, INC, ICUI and the like as a percentage of a taxable base; IBUA (sugary drinks), ICL, INPP, plastic bags and fuels as a value per unit (`cbc:BaseUnitMeasure`/`cbc:PerUnitAmount`), at header and line level.
- **Discounts, charges, advance payments and withholdings** — `cac:AllowanceCharge` at line and document level, `cac:PrepaidPayment`, and `cac:WithholdingTaxTotal`, each placed where the schema of every document type puts it.
- **XAdES-EPES signing** — inclusive C14N 1.0 canonicalization, RSA-SHA256, DIAN's fixed signature policy, built from PEM or PKCS#12 (`.p12`/`.pfx`) certificates.
- **Hash formulas verified against DIAN's own published worked examples** (Technical Annex 1.9), not just internal regression tests — CUFE, CUDE, CUDS, and CUNE each have a dedicated test reproducing DIAN's official example.
- **SOAP 1.2 + WS-Security client** implementing 16 operations of the `WcfDianCustomerServices` contract: `SendBillSync`, `SendBillAsync`, `SendBillAttachmentAsync`, `SendTestSetAsync`, `GetStatus`, `GetStatusZip`, `GetNumberingRange`, `SendNominaSync`, `SendNominaSyncTestSet`, `SendEventUpdateStatus`, `GetStatusEvent`, `GetAcquirer`, `GetXmlByDocumentKey`, `GetReferenceNotes`, `GetDocumentInfo`, `GetExchangeEmails`.
- **Reading received documents** — the `reader` package reads what a supplier sends (the AttachedDocument, the bare signed Invoice/CreditNote/DebitNote, or the ZIP with its PDF) into plain Go values, and `signer.Verify` checks its XAdES signature, made with inclusive or exclusive C14N as technology providers sign.
- **Response interpretation** — DIAN's validation messages are parsed into a structured `Result` (rejections vs. informational notices), ready to branch on.

---

## Installation

```bash
go get github.com/movaltech/cofacture/v2
```

Requires Go 1.26.5 or newer (see `go.mod`).

---

## Quick start

The full pipeline for a single invoice, end to end. Error handling is abbreviated for readability — check every error in real code.

```go
package main

import (
	"context"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/movaltech/cofacture/v2/builder"
	"github.com/movaltech/cofacture/v2/cufe"
	"github.com/movaltech/cofacture/v2/dian"
	"github.com/movaltech/cofacture/v2/domain"
	"github.com/movaltech/cofacture/v2/qr"
	"github.com/movaltech/cofacture/v2/securitycode"
	"github.com/movaltech/cofacture/v2/signer"
	"github.com/movaltech/cofacture/v2/soap"
	cfzip "github.com/movaltech/cofacture/v2/zip"
)

func main() {
	// Every DIAN call takes a context: cancel it or give it a deadline to abort the request.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// 1. Load your DIAN-issued certificate (.p12) once, reuse it across documents — for both
	//    XAdES document signing and the SOAP WS-Security header.
	certBytes, _ := os.ReadFile("software.p12")
	cert, key, err := signer.LoadPKCS12(certBytes, "your-p12-password")
	if err != nil {
		log.Fatal(err)
	}

	// 2. Query the numbering range DIAN authorized for your issuer + software pair (cache the
	//    result — it doesn't change per document). technicalKey feeds cufe.Compute() below.
	client := soap.New(soap.HabilitacionURL, cert, key)
	ranges, err := client.GetNumberingRange(ctx, "900123456", "900123456", softwareUUID)
	if err != nil {
		log.Fatal(err)
	}
	nr := ranges.ResponseList[0]

	// 3. Build the domain model. Everything here comes from your own system
	//    (ERP, database, order service, etc.) — cofacture never reaches out to fetch it.
	//    supplierParty, customerParty, headerTaxes, totals, lines and softwareProvider below
	//    are placeholders for values you supply.
	//    Money is int64 cents; quantities and tax percentages are decimal.Decimal values from
	//    github.com/movaltech/decimal, e.g. Quantity: decimal.MustParse("2.5").
	inv := domain.Document{
		ProfileID:         "DIAN 2.1: Factura Electrónica de Venta",
		EnvironmentCode:   "2", // "1" production, "2" certification (habilitación)
		OperationTypeCode: "10",
		DocumentTypeCode:  "01",
		HashType:          "CUFE-SHA384",
		Prefix:            nr.Prefix,
		Number:            "990000001",
		IssueDate:         time.Now().Format("2006-01-02"),
		IssueTime:         time.Now().Format("15:04:05-07:00"),
		CurrencyCode:      "COP",
		Supplier:          supplierParty,
		Customer:          customerParty,
		HeaderTaxes:       headerTaxes,
		Totals:            totals,
		Lines:             lines,
		NumberingRange: domain.NumberingRange{
			AuthorizedCode: nr.ResolutionNumber,
			Prefix:         nr.Prefix,
			StartNumber:    strconv.FormatInt(nr.FromNumber, 10),
			EndNumber:      strconv.FormatInt(nr.ToNumber, 10),
			StartDate:      nr.ValidDateFrom,
			EndDate:        nr.ValidDateTo,
		},
		SoftwareProvider: softwareProvider,
	}

	// 4. Compute the identifiers DIAN requires before the document can be signed.
	//    softwareID/pin are the credentials DIAN assigned when you activated your software.
	inv.CUFE = cufe.Compute(inv, nr.TechnicalKey)
	inv.SoftwareSecurityCode = securitycode.Compute(softwareID, pin, inv.Prefix+inv.Number)
	inv.QRURL = qr.URL(inv.EnvironmentCode, inv.CUFE)

	// 5. Build the UBL XML tree and sign it (XAdES-EPES).
	doc, err := builder.BuildInvoice(inv)
	if err != nil {
		log.Fatal(err)
	}
	placeholder, err := builder.SignaturePlaceholder(doc)
	if err != nil {
		log.Fatal(err)
	}
	if err := signer.New(cert, key).Sign(doc.Root(), placeholder, "supplier", time.Now().In(domain.Bogota)); err != nil {
		log.Fatal(err)
	}
	xmlBytes, err := doc.WriteToBytes()
	if err != nil {
		log.Fatal(err)
	}

	// 6. Name and package the file the way DIAN's receiving service expects.
	fileName := cfzip.DocumentFileName(cfzip.KindInvoice, "900123456", cfzip.SoftwarePropioCode, time.Now().Year(), 1)
	zipBytes, err := cfzip.Build([]cfzip.File{{Name: fileName, Content: xmlBytes}})
	if err != nil {
		log.Fatal(err)
	}

	// 7. Send it to DIAN and interpret the response.
	resp, err := client.SendBillSync(ctx, fileName, zipBytes)
	if err != nil {
		log.Fatal(err)
	}
	result, err := dian.Interpret(*resp)
	if err != nil {
		log.Fatal(err)
	}
	if !result.IsValid {
		log.Fatalf("DIAN rejected the invoice: %+v", result.Messages)
	}
	log.Println("Accepted:", result.StatusDescription)
}
```

Every other document type follows the same shape — build the domain model, compute its hash (`cude.Compute`, `cuds.Compute`, `event.Compute`, or `payroll.Cune` in place of `cufe.Compute`), build the XML tree with the matching builder (`builder.BuildSupportDocument` / `builder.BuildCreditNote` / `builder.BuildDebitNote` / `builder.BuildAdjustmentNote` / `payroll.Build`), sign, package, and send. See [Document coverage](#document-coverage) below for the full list and [Package map](#package-map) for where each piece lives.

A payroll document is `payroll.Build` (or `payroll.BuildReplace` / `payroll.BuildDelete` for its Nota de Ajuste) with `payroll.Cune` (`payroll.CuneDelete` for a deleting note) in place of `cufe.Compute`, signed the same way, named with `payroll.XMLFileName` / `payroll.AdjustXMLFileName` / `payroll.ZIPFileName`, and sent with `SendNominaSync` (`SendNominaSyncTestSet` in habilitación). It is one document per employee and month, whatever the pay frequency; the amounts are the caller's, already settled.

RADIAN events (`builder.BuildAcuseRecibo` and its four siblings) follow a related but not identical shape: `event.Compute` instead of `cufe.Compute`, `Sender`/`Receiver` instead of `Supplier`/`Customer`, and a `DocumentReference` pointing at the document the event applies to instead of a `BillingReference`. The event's QR is built from the *referenced* document's CUFE (`qr.URL(ev.EnvironmentCode, ev.DocumentReference.CUFE)`), not from the event's own CUDE.

A Documento Equivalente Electrónico (e.g. a POS ticket) is `builder.BuildInvoice` and `cude.Compute` again — same `domain.Document`, same pipeline as above — with five fields set differently: `ProfileID: "DIAN 2.1: Documento Equivalente POS"`, `OperationTypeCode: "10"` (this is what ends up as the `cbc:CustomizationID` XML element — the struct field is named after the DIAN concept it represents, not the element it renders to), `DocumentTypeCode: "20"` (the Technical Annex Documento Equivalente Electrónico V1.0, section 16.3, lists the codes for the other 9 sub-types), `HashType: "CUDE-SHA384"` (instead of `"CUFE-SHA384"`), and `softwarePIN` passed to `cude.Compute` where the invoice above passes `technicalKey` to `cufe.Compute`. Its Adjustment Notes are `builder.BuildCreditNote`/`BuildDebitNote` with `DocumentTypeCode`/`CreditNoteTypeCode` `"94"`/`"93"`, `OperationTypeCode` set to the *referenced* document's own type code (e.g. `"20"` for one adjusting a POS ticket), and `BillingReference.HashType` set to that referenced document's own hash scheme (`"CUDE-SHA384"` for a POS ticket, not `"CUFE-SHA384"`). The extensions of the equivalent document are optional fields of `domain.Document`, rendered only when set: `SoftwareManufacturer` (every equivalent document), and on the POS ticket `POSBuyerBenefits` and `POSCashRegister`; the annex requires all three on a POS ticket. In contingency the same document goes out with `DocumentTypeCode` `"07"` (issuer) or `"08"` (DIAN), its numbering range kept; for `"08"` the document carries an `AdditionalDocumentReferences` entry (rule DEAI01) and the acquirer gets an Attached Document built without `ValidationResults` (no ApplicationResponse).

---

## Document coverage

| Document | Type code(s) | DIAN certification status |
|---|---|---|
| Electronic Sales Invoice | `01` | Confirmed accepted in DIAN's certification (habilitación) environment |
| Credit Note | `91` | Hash formula matches DIAN's official worked example; accepted in habilitación, including line and document discounts and charges |
| Debit Note | `92` | Hash formula matches DIAN's official worked example; accepted in habilitación, including line and document discounts and charges |
| Support Document | `05` | Built, signed, and submitted to DIAN's certification environment during testing |
| Adjustment Note to the Support Document | `95` | Built, signed, and submitted to DIAN's certification environment during testing |
| Attached Document (container for Invoice/Credit Note/Debit Note) | — | Built and independently signature-verified; delivered to the acquirer, not submitted to DIAN by design |
| RADIAN events — Acuse de Recibo, Reclamo, Recibo del Bien, Aceptación Expresa, Aceptación Tácita | `030`–`034` | Built per the technical annex's field tables, signed and verified back end to end (CUDE, signature, ZIP); not yet submitted |
| Received Invoice, Credit Note and Debit Note (and their AttachedDocument) | `01`, `91`, `92` | Read by `reader`; signature checked by `signer.Verify` against cofacture's own output and real invoices signed with a Camerfirma certificate |
| Documento Soporte de Pago de Nómina Electrónica, and its Nota de Ajuste (replace or delete) | `102` / `103` | Every element of XSD 1.0.6 built, validated against the schema and signed; not yet submitted |
| Documento Equivalente Electrónico — POS ticket | `20` | Validated in habilitación with the POS extensions (software manufacturer, buyer benefits, cash register) |
| Adjustment Notes to the Documento Equivalente (credit, debit) | `94`/`93` | Validated in habilitación (without line discounts or charges, whose order was fixed in 2.8.1) |
| Documento Equivalente in contingency | `07`/`08` | Built per the annex (section 15); not yet submitted |
| Other Documento Equivalente sub-types | `25`, `27`, ... | Supported via the Invoice/Credit Note/Debit Note builders with the applicable type code; not yet submitted |

### Design boundaries (not gaps)

- **No catalog/reference-data validation** — tax types, unit codes, city/DANE codes, payment methods, etc. `cofacture` trusts the caller and only knows where a code goes in the XML, not whether it's valid.
- **No graphic representation (PDF) generator.** DIAN doesn't receive it, and its layout is the issuer's. The library gives the text of the printed QR (`qr.InvoiceText`, `qr.NoteText`, `qr.SupportDocumentText`, `qr.AdjustmentNoteText`, `payroll.QRText`); see [Graphic representation (PDF)](#graphic-representation-pdf) for how we suggest drawing the rest.
- **No required-field validation.** Where an annex makes a field mandatory, the doc comment says so; the builder renders what it is given.
- **No orchestration layer.** No single "send a document" call — you own numbering, idempotency, retry logic, and persisting consecutive numbers.

---

## Graphic representation (PDF)

DIAN does not receive the PDF, but the acquirer (or the employee) must get a graphic representation that shows what each annex lists. `cofacture` leaves the drawing to you, since the page is your brand's. This is the approach that has worked best for us; it is how the Cofacture platform prints invoices, POS tickets, cash receipts and payslips:

1. **HTML and CSS templates** with Go's `html/template` (it escapes every value), one per layout: A4, half page, 80 mm ticket. Put everything inline (styles, fonts, the logo as a `data:` URL) and add a `Content-Security-Policy` that forbids loading anything, so a template never reaches the network and prints the same everywhere.
2. **Print with headless Chromium** through the DevTools protocol, for example with [`chromedp`](https://github.com/chromedp/chromedp) and `page.PrintToPDF`, sizing the paper with `@page`. Keep one browser running and open a tab per document: the first PDF takes about a second, the next ones a few milliseconds; a fixed number of tabs bounds the memory.
3. **The QR**: encode the text of `qr.InvoiceText`, `qr.NoteText`, `qr.SupportDocumentText`, `qr.AdjustmentNoteText` or `payroll.QRText` with any QR encoder (we use [`go-qrcode`](https://github.com/skip2/go-qrcode)) into a PNG `data:` URL. That text, not the plain URL of `sts:QRCode`, is what the annexes ask to print, and it never carries the software PIN.
4. **Show what the annex asks**, read from the same values the XML was built from, so the PDF and the XML never disagree: the CUFE/CUDE/CUDS/CUNE, the numbering authorization of an invoice (resolution, range and dates), the issuer, the acquirer, the lines, taxes and totals, and the software provider (`SoftwareProvider` / `ProveedorXML`).
5. **Regenerate it instead of storing it**: the signed XML (or your own record of it) is the document; the PDF can always be drawn again from it.

---

## Catalog data

`cofacture` trusts the caller with every code: it knows where a code goes in the XML, not whether it exists (see [Design boundaries](#design-boundaries-not-gaps)). Your application keeps its own reference data, or uses [`dian-catalogs`](https://github.com/movaltech/dian-catalogs), from the same family as this library: DIAN's tables, kept up to date with each annex, plus the yearly values a Colombian system needs. It has no dependency on `cofacture`.

What it covers:

- **The annexes' tables**: document, tax and identification types, fiscal responsibilities, payment methods and terms, units, credit and debit note concepts, discount and charge codes, tax rates, RADIAN events and claim reasons, and the electronic payroll's tables (period, contract, worker type, overtime, incapacity, adjustment note).
- **Geography**: countries, departments and municipalities (DANE codes).
- **Yearly and legal values**: UVT, minimum wage, transport allowance, plastic bag tax, withholding rates by period in force, the payroll's withholding table, contribution rates, overtime and surcharge rates by period, working time, ARL rates, Colombia's public holidays, and the social security administrators by PILA code.
- **Other DIAN and labor tables**: CIIU codes, the economic activities of the occupational risk system, the PILA's contributor tables, banks by CENIT code, the exógena's formats, concepts and thresholds, and the lines of DIAN forms 300, 350 and 220.

It is a Go package: it embeds the JSON, reads each catalog the first time it is used and looks it up in memory. Each catalog records the annex or rule it comes from (`CatalogSource`), and `Version` says which release is in use:

```bash
go get github.com/movaltech/dian-catalogs/v2
```

```go
import catalogs "github.com/movaltech/dian-catalogs/v2"

ok := catalogs.IsValid(catalogs.Municipalities, "11001")      // validate a code before building
uvt, _ := catalogs.Get(catalogs.UVT, "2026")                  // uvt.ValueCents
rates := catalogs.On(catalogs.WithholdingRates, "2026-07-01") // the rows in force on a date
src, _ := catalogs.CatalogSource(catalogs.UnitMeasures)        // src.Document, src.Reference ("tabla 13.3.6")
```

Pin its version in `go.mod` (v2.18.0 or later for `CatalogSource` and `Version`) and upgrade deliberately, so a catalog update never changes behavior under you without notice.

---

## Package map

| Package | Responsibility |
|---|---|
| [`domain`](./domain) | Plain Go structs for every document (`Document` — the shared model for Electronic Sales Invoice, Support Document, and Documento Equivalente Electrónico, also embedded in `CreditNote`/`DebitNote`/`AdjustmentNote` — plus `AttachedDocument`, `Event`, `Reclamo`, `Party`, `Tax`, `Line`, ...). No validation, no persistence. |
| [`builder`](./builder) | Assembles the UBL 2.1 + DIAN-extension XML tree from a domain model (`etree.Document`) — every document type plus the RADIAN `ApplicationResponse` events. Does not sign, hash, or send anything. |
| [`cufe`](./cufe) | Computes the CUFE for the Electronic Sales Invoice. |
| [`cude`](./cude) | Computes the CUDE for Credit Notes, Debit Notes, and Documento Equivalente Electrónico — same formula for all three, see the package's doc comment. |
| [`cuds`](./cuds) | Computes the CUDS for the Support Document and its Adjustment Note. |
| [`event`](./event) | Computes the CUDE for RADIAN events and holds their `ResponseCode` catalog and the Aceptación Tácita note template. |
| [`payroll`](./payroll) | Builds the electronic payroll's `NominaIndividual` and its Nota de Ajuste `NominaIndividualDeAjuste` (a distinct, non-UBL schema, XSD 1.0.6), computes their CUNE, names their files and gives the text of the printed QR. Settling the payroll (what each amount is) is the caller's. |
| [`securitycode`](./securitycode) | Computes `sts:SoftwareSecurityCode`. |
| [`qr`](./qr) | Builds the search URL that goes in `sts:QRCode` and the text of the QR printed on the graphic representation (invoice, notes, support document and its adjustment note). The text never carries the software PIN. |
| [`signer`](./signer) | XAdES-EPES signing (C14N 1.0, RSA-SHA256) plus certificate/key loading (PEM and PKCS#12), and `Verify`, which checks the signature of a received document (digests, signature value and the certificate `xades:SigningCertificate` names; not its chain of trust). |
| [`reader`](./reader) | Reads a received document — AttachedDocument, bare Invoice/CreditNote/DebitNote, or a supplier's ZIP — into plain Go values with decimal amounts, plus DIAN's validation the container carries. No rules about what to do with it. |
| [`zip`](./zip) | Packages signed XML into the ZIP format and file-naming convention DIAN's receiving service requires. |
| [`soap`](./soap) | SOAP 1.2 + WS-Security client for `WcfDianCustomerServices` (habilitación and producción). A `soap:Fault` is a `*soap.Fault`; an HTTP failure without one (e.g. a 503) is a `*soap.HTTPError` with its status code, so the caller can apply DIAN's contingency rules. |
| [`dian`](./dian) | Interprets DIAN's validation responses into a structured `Result` (rejections vs. notices, embedded `ApplicationResponse`, etc.). |
| [`xml`](./xml) | Shared UBL/DIAN namespace constants. |

---

## Security notes

- **Never commit certificates, `.p12`/`.pfx` files, PINs, or software IDs.** `.gitignore` already excludes common patterns (`*.p12`, `*.pfx`, `*_cert.pem`, `*_key.pem`, `.env*`), but review `git status` before every commit regardless.
- `signer.LoadPEM` / `signer.LoadPKCS12` load key material into memory only — this library never persists it anywhere.
- `securitycode.Compute` takes your DIAN-assigned `softwareID`/`pin` directly; treat both as secrets with the same care as a private key.
- Tests that talk to DIAN's real certification server require a real certificate and credentials that are never part of this module.

---

## Testing

```bash
go test ./...
```

Runs the full unit test suite — XML golden-file comparisons, hash/signature vector checks (several cross-checked against DIAN's own published worked examples), and response-parsing tests — with no network access and no credentials required.

Tests that submit documents to DIAN's certification (habilitación) environment live in a separate sibling project outside this module, since they require a real certificate and DIAN credentials that must never be checked into source control.

---

## Contributing

Issues and pull requests are welcome. Please include a clear description of the problem or feature, and add or update tests for any behavior change.

---

## Disclaimer

This project is an independent, community-built toolkit. It is **not affiliated with, endorsed by, or officially certified by DIAN** (*Dirección de Impuestos y Aduanas Nacionales*). Achieving DIAN's *habilitación* (certification) for a specific NIT/software combination is a separate process the taxpayer/technology provider must complete directly with DIAN; this library helps you build the documents involved, but using it correctly does not by itself grant certification. See [Document coverage](#document-coverage) for exactly which document types have been confirmed against a real DIAN server before relying on this library in production.

---

## License

Cofacture is **dual-licensed**.

### Open Source — AGPL-3.0

Cofacture is available under the terms of the **GNU Affero General Public License v3.0 (AGPL-3.0)**.

You are free to use, study, modify, and distribute cofacture in accordance with the terms and conditions of the AGPL-3.0.

The full license text is available in the [`AGPL-3.0`](LICENSE) file.

### Commercial License

If you want to use Cofacture in a **proprietary, closed-source, or commercial product** without being subject to the obligations of the AGPL-3.0, a separate **commercial license** is available.

A commercial license may be appropriate for companies or organizations that:

- Integrate Cofacture into proprietary or closed-source software.
- Distribute products containing Cofacture under proprietary terms.
- Do not want to release their modifications or combined work under the AGPL-3.0.
- Require commercial licensing terms, warranties, support, or other contractual arrangements.

For information about commercial licensing, please contact:

**Diego Montoya**  
GitHub: [@diegofxm](https://github.com/diegofxm)

Unless you have obtained a separate commercial license, use of Cofacture is governed by the **AGPL-3.0**.

### Copyright

Copyright © 2026 Diego Montoya.

Go to [`AGPL-3.0`](https://www.gnu.org/licenses/agpl-3.0.html) for the complete AGPL-3.0 license terms.