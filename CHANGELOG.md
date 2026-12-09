# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this
project adheres to [Semantic Versioning](https://semver.org/).

## [2.12.2] — 2026-12-08

### Fixed

- `payroll`: `Periodo/@FechaRetiro` is written only when the employee left (`Nomina.FechaRetiro`
  set). An active employee carried `"9999-12-31"`, which DIAN accepted but its own documents
  leave out.

## [2.12.1] — 2026-12-08

### Fixed

- `payroll`: the name attributes of `ProveedorXML` and `Empleador` (`RazonSocial`,
  `PrimerApellido`, `SegundoApellido`, `PrimerNombre`, `OtrosNombres`) and the employee's
  `OtrosNombres` are written only when they have a value. DIAN rejected the first payroll sent to
  habilitación for writing them empty (rules NIE049, NIE206, NIE208, NIE209, NIE210, NIE212 and
  NIE213): a company now carries `RazonSocial` alone, as in the documents DIAN accepts.

## [2.12.0] — 2026-11-29

### Added

- `payroll`: every earning and deduction of the electronic payroll's XSD 1.0.6. `Devengados`
  gains the overtime and surcharges by kind (`HEDs` … `HRNDFs`, each `Hora` with its optional
  times, hours, the table 5.5.5 percent and the pay), `Vacaciones` (enjoyed and paid in money),
  `Primas`, `Cesantias`, `Incapacidades` (with their table 5.5.6 type), `Licencias` (maternity or
  paternity, paid and unpaid), `Bonificaciones`, `Auxilios`, `HuelgasLegales`, `OtrosConceptos`,
  `Compensaciones`, `BonoEPCTVs`, commissions, third-party payments, advances, and the single
  amounts (`Dotacion`, `ApoyoSost`, `Teletrabajo`, `BonifRetiro`, `Indemnizacion`, `Reintegro`).
  `Deducciones` gains `Sindicatos`, `Sanciones`, `Libranzas`, third-party payments, advances,
  other deductions and the single amounts (`PensionVoluntaria`, `AFC`, `Cooperativa`,
  `EmbargoFiscal`, `PlanComplementarios`, `Educacion`, `Reintegro`, `Deuda`). They are written in
  the XSD's order, and an optional amount only when it is not zero.
- `payroll.BuildReplace` and `payroll.BuildDelete`: the Nota de Ajuste
  (`NominaIndividualDeAjuste`, TipoXML `"103"`) that replaces (TipoNota `"1"`, the whole new
  document under `Reemplazar`) or deletes (TipoNota `"2"`, `Eliminar` with the provider and the
  employer only) the document of a `Predecesor` (its number, CUNE and generation date), with
  `VersionAjuste` as `InformacionGeneral/@Version` (rule NIAE022).
- `payroll.CuneDelete`: the CUNE of a deleting note, with zero amounts and `"0"` for the
  employee as section 8.1.1.4 of the annex fixes.
- `payroll.QRText`: the text of the QR printed on a payroll document's graphic representation
  (section 13.1), with `TipoNota` on a Nota de Ajuste.
- Constants `TipoNomina`, `TipoAjuste`, `NotaReemplazar`, `NotaEliminar`, and `Nomina.Novedad`
  for a contractual news within the period (section 11).

A NominaIndividual with every element, a replacing note and a deleting note, signed, were
validated against DIAN's XSD 1.0.6 (NominaIndividualElectronicaXSD and
NominaIndividualDeAjusteElectronicaXSD). They are not yet submitted to DIAN.

### Changed

- `payroll.Build` builds only a NominaIndividual (`"102"`, set when `TipoXML` is empty) and
  returns `ErrAdjustmentType` for any other type. `Salud` and `FondoPension` are always written,
  with zeros when nil (the XSD requires them), and `Pago`'s `Banco`, `TipoCuenta` and
  `NumeroCuenta` only when set.

### Fixed

- The Nota de Ajuste. `Build` wrote it as a NominaIndividual with `Novedad="true"` and types
  `"103"` (replace) and `"104"` (delete), but the annex has no type `"104"`: a Nota de Ajuste is
  a `NominaIndividualDeAjuste` of type `"103"` whose `TipoNota` says replace or delete, and
  `Novedad` is a contractual news, not an adjustment. Such a document never passed DIAN's
  schema; `BuildReplace` and `BuildDelete` build it now.
- The comments of `Nomina.PeriodoNomina` (table 5.5.1: 4 is fortnightly, 5 monthly) and
  `Trabajador.TipoContrato` (table 5.5.2: 3 is work or task, 4 apprenticeship, 5 internship).

### Documentation

- README: the electronic payroll; `signer.Verify` with exclusive C14N; a new section on how we
  suggest drawing the graphic representation (HTML templates printed with headless Chromium,
  the QR text of each annex); and the catalog section now describes `dian-catalogs` v2 (the
  annexes' tables, geography, yearly values) with its Go package and pinned JSON.

## [2.11.1] — 2026-11-29

### Fixed

- `signer.Verify` accepts the signatures technology providers make with exclusive C14N
  (`xml-exc-c14n#`, with or without comments, with its `InclusiveNamespaces` prefix list), in
  `ds:SignedInfo` and in each reference's transforms, and inclusive C14N with comments. Before
  it only took inclusive C14N 1.0, the one `Sign` uses, and refused real invoices signed the
  other way. Found with a real AttachedDocument a company received.

## [2.11.0] — 2026-11-29

### Added

- Package `reader`: reads the documents a company receives from its suppliers. `reader.Read`
  takes the AttachedDocument, the bare signed Invoice, CreditNote or DebitNote, or the ZIP a
  supplier e-mails with one of them and its PDF (preferring the AttachedDocument when the ZIP
  has more than one XML), and returns the document, its signed XML byte for byte, the
  container and DIAN's validation the container carries (`Validation`: result code, date and
  the CUFE it is about). `reader.Parse` reads a bare document, such as the one
  `GetXMLByDocumentKey` returns. Elements are matched by namespace, whatever prefixes the
  issuer chose; amounts are `decimal.Decimal` as written; an XML over `reader.MaxSize`
  (20 MB), inside a ZIP or not, is refused. Input that is not a document wraps
  `reader.ErrNotADocument`.
- `signer.Verify`: checks the XAdES signature of a received document (or an event): the
  signature value against the certificate in `ds:KeyInfo`, the digest of every reference, that
  one covers the whole document, and that `xades:SigningCertificate` names that certificate.
  RSA with SHA-1, SHA-256, SHA-384 or SHA-512 and inclusive C14N 1.0. It does not check the
  certificate's chain of trust or revocation. Errors about the signature wrap
  `signer.ErrInvalidSignature`.
- A test that runs a RADIAN event through what `SendEventUpdateStatus` receives: CUDE, XML,
  signature verified back and the `ar` ZIP. The events are still not submitted to DIAN.

### Fixed

- The signature of a document carrying CDATA, which is the AttachedDocument: the digest was
  computed over the CDATA section as written, while C14N (and every verifier that reads the
  XML back) replaces it with its text, so its signature did not verify outside cofacture.
  The CDATA stays in the XML; only the digest changes. Invoices, notes and events carry no
  CDATA and sign as before.

## [2.10.0] — 2026-11-25

### Added

- Nominal taxes, a value per unit instead of a percentage: IBUA (`"34"`, sugary drinks), ICL
  (`"32"`), INPP (`"33"`), the plastic bag tax (`"22"`) and the fuel taxes (`"23"`, `"24"`),
  among others. `domain.Tax` gains `BaseUnitCode`, `BaseUnitMeasure` and `PerUnitAmountCents`;
  setting `BaseUnitCode` makes the tax nominal (`Tax.Nominal`). Its `cac:TaxSubtotal` then
  carries `cbc:BaseUnitMeasure` (with its `@unitCode`, 2 decimals) and `cbc:PerUnitAmount`
  instead of `cbc:Percent`, and `cbc:TaxableAmount` only when set, as in DIAN's own examples
  (Caja de herramientas FE V1.9 v2026-2; rules FAS09-FAS12 of the invoice annex, DEAS09-DEAS12
  of the Documento Equivalente annex). This works at header and line level in every
  document. `TaxAmountCents` stays the caller's, since the formula depends on the tax (IBUA
  divides by 100, a rate per 100 ml). Percentage taxes build as before. Not yet submitted to
  DIAN.

### Fixed

- Ships the change announced for 2.9.0 (`cbc:PrepaidAmount` on every document built with
  `BuildInvoice`). The `v2.9.0` tag was put on the 2.8.1 commit by mistake, so that version
  has the content of 2.8.1; `go.mod` retracts it and `go get` skips it.

## [2.9.0] — 2026-11-25 [YANKED]

Tagged on the 2.8.1 commit by mistake: `v2.9.0` has the content of 2.8.1 and none of the
change below, which ships in 2.10.0.

### Changed

- `cbc:PrepaidAmount` (`Totals.PrepaidCents`) is rendered by `BuildInvoice` for every document
  type, not only the invoice `"01"`. A POS ticket or any other Documento Equivalente with
  advance payments carried `cac:PrepaidPayment` but not their total; the annex gives it both
  (DEBD01, DEAU12), and so does the invoice annex for the other invoice types. Documents
  without advance payments, the notes and the Support Document build as before: they render
  no advance payments.

## [2.8.1] — 2026-11-25

### Fixed

- In the adjustment notes to a Documento Equivalente Electrónico (`"94"` credit, `"93"` debit),
  a line's `cac:AllowanceCharge` went before its `cac:TaxTotal`, the order of `InvoiceLine`.
  `CreditNoteLine` and `DebitNoteLine` put it after, as the invoice notes (`"91"`, `"92"`)
  already did; DIAN rejects the other order with ZB01. The builder now chooses the position by
  the line element, not by the document type code. Notes without line discounts or charges
  build as before.

### Documentation

- `domain.SoftwareManufacturer.LegalName` (`RazonSocial`) says it is required on the POS
  ticket. The annex marks it 0..1 in section 8.1 and 1..1 in the POS extension table (rules
  DEAB43/DEAB44), and DIAN rejected a POS ticket without it in habilitación. The builder still
  renders it only when set.
- README: document coverage updated with what DIAN accepted in habilitación (credit and debit
  notes, the POS ticket and its adjustment notes), the printed QR text, discounts and charges,
  and `soap.HTTPError`.
- CHANGELOG: the 2.4.0 entry now states its security fix, the 0.2.1 release (tagged but never
  listed) has its entry, and the comparison links cover every release.

## [2.8.0] — 2026-11-25

### Added

- `domain.BillingReference.DocumentTypeCode`: the referenced document's type, rendered as
  `cbc:DocumentTypeCode` after `cbc:IssueDate` in `cac:BillingReference/cac:InvoiceDocumentReference`
  only when set. An adjustment note to a Documento Equivalente Electrónico names the document it
  adjusts (`"20"` for a POS ticket; rule NABG07 of the Documento Equivalente annex V1.0): DIAN
  accepted a POS credit note without it in habilitación but notified NABG07. Notes to invoices
  leave it empty and render as before.

## [2.7.0] — 2026-11-24

### Added

- `domain.Document.AdditionalDocumentReferences`: other documents a document references, each
  rendered as a `cac:AdditionalDocumentReference` (`cbc:ID` with an optional `@schemeName`,
  `cbc:IssueDate`, `cbc:DocumentTypeCode`) after `cac:OrderReference`. The Documento
  Equivalente annex V1.0 requires one on a contingency document of type `"08"` (rule DEAI01);
  what it references is the caller's decision. Not yet submitted to DIAN.
- `soap.HTTPError`: an HTTP answer with neither a `soap:Fault` nor the expected response (e.g.
  a 503 page) is now this error, with its `StatusCode` and body, instead of a plain error, so a
  caller can apply the rules for DIAN's technical problems (Documento Equivalente annex V1.0,
  section 15.3). Its message is the same as before.

## [2.6.0] — 2026-11-23

### Added

- The extensions of the Documento Equivalente Electrónico (Technical Annex Documento
  Equivalente Electrónico V1.0), as optional fields of `domain.Document`, each rendered in its
  own `ext:UBLExtension` only when set:
  - `SoftwareManufacturer` → `FabricanteSoftware/InformacionDelFabricanteDelSoftware`
    (`NombreApellido`, `RazonSocial` when given, `NombreSoftware`; section 8.1), which every
    equivalent document carries;
  - `POSBuyerBenefits` → `BeneficiosComprador/InformacionBeneficiosComprador` (`Codigo`,
    `NombresApellidos`, `Puntos`; section 8.2.1.1), spelled with a B like rule DEPD15 and the
    published examples, where the annex tables say `Veneficios`;
  - `POSCashRegister` → `PuntoVenta/InformacionCajaVenta` (`PlacaCaja`, `UbicaciónCaja`,
    `Cajero`, `TipoCaja`, `CódigoVenta`, `SubTotal`; section 8.2.1.2).

  The annex gives no XML example; the nesting follows its XPath columns. Not yet submitted to
  DIAN.

### Fixed

- The POS ticket (`DocumentTypeCode` `"20"`) now carries `sts:InvoiceControl`, the numbering
  DIAN authorized (annex rules DEAB04-DEAB13, "only for the POS"). It also does in contingency
  (`"07"`, `"08"`, annex section 15: same prefix and number) when the numbering range is set.

## [2.5.0] — 2026-11-22

### Added

- `qr.InvoiceText` and `qr.NoteText`: the text of the QR printed on the graphic
  representation of an invoice and of a credit or debit note, as defined in section 11.7 of
  the invoicing annex 1.9: `NumFac`, `FecFac`, `HorFac`, `NitFac`, `DocAdq`, `ValFac`, `ValIva`,
  `ValOtroIm`, `ValTolFac`, `CUFE` (`CUDE` on the notes) and `QRCode`. `ValIva` is the IVA
  (tax 01), `ValOtroIm` every other tax; withholdings stay out. As with every document,
  `sts:QRCode` keeps the plain URL (`qr.URL`).

## [2.4.0] — 2026-11-22

### Added

- `qr.SupportDocumentText` and `qr.AdjustmentNoteText`: the text of the QR printed on the
  graphic representation of a support document and of its adjustment note, as defined in
  section 12.2 of the support document annex (Resolution 000167 of 2021): `NumDS`, `FecDS`,
  `HorDS`, `NumSNO`, `DocAdq`, `ValDS`, `ValIva`, `ValTolDS`, `CUDS` and `QRCode` (`NumNAS`,
  `FecNAS`, `HorNAS`, `ValNAS` and `ValTolNAS` on the note). `ValIva` adds up only the IVA
  (tax 01). Where the annex's example and its field definition differ (the example names the
  acquirer `NITABS`), the definition wins.

### Security

- The text that `qr.SupportDocumentContent` and `qr.AdjustmentNoteContent` returned carried
  the software PIN, which is secret. Both now return the annex text, without the PIN, so their
  output changed in this minor release: code that parsed or printed the old text gets the new
  one. A PIN that was printed or stored in an XML before this release should be treated as
  exposed.

### Deprecated

- `qr.SupportDocumentContent` and `qr.AdjustmentNoteContent`. They put the software PIN,
  which is secret, in the QR text, used field names outside the annex and added `Amb`. They
  now return the new annex text and ignore `softwarePIN`. Neither block goes in `sts:QRCode`:
  annex rules DSAB36 and NSAB36 ask for the plain URL there (`qr.SupportDocumentURL`,
  `qr.URL`).

## [2.3.0] — 2026-11-22

### Added

- `domain.Line.BrandName` and `ModelName`: the item's brand and model, written as
  `cac:Item/cbc:BrandName` and `cbc:ModelName` after its description, in every document with
  lines. Both are optional; DIAN notifies their absence (FAZ04/FAZ05 on invoices, NSAZ04/NSAZ05
  on adjustment notes) and accepts the document, so they stay empty when the item has none.

## [2.2.2] — 2026-11-19

### Fixed

- `cac:TaxTotal` is one per tax type, with the sum of that type's subtotals, at header and
  line level. Before, every tax went under a single `TaxTotal`, which DIAN rejects with FAS01b
  and FAS02 when a document mixes tax types, e.g. IVA and INC; documents with a single tax
  type, such as IVA at several rates, build as before.
- `soap.NumberRangeResponseList` documents that DIAN answers `OperationCode` "100" ("Accion
  completada OK.") on success, besides "0", as habilitacion does, and that a support document
  range (prefix SEDS) comes without a technical key.

## [2.2.1] — 2026-11-19

### Fixed

- Release 2.2.0 was tagged on the 2.1.0 commit by mistake, so `v2.2.0` has exactly the content
  of 2.1.0 and none of the changes below. 2.2.1 is the release that carries them, and `go.mod`
  retracts `v2.2.0`, so `go get` skips it.

## [2.2.0] — 2026-11-19 [YANKED]

### Added

- Discounts and charges (`cac:AllowanceCharge`): `domain.AllowanceCharge` on a `Line` (it
  changes the line's taxable base, rule FAV06) and on the `Document` (it changes no base, rule
  FAQ01), with `Totals.AllowanceTotalCents` and `Totals.ChargeTotalCents`
  (`cbc:AllowanceTotalAmount`, `cbc:ChargeTotalAmount`). The Invoice, Credit Note and Debit Note
  builders render them where each schema puts them, which differs: on the Debit Note the
  document-level group goes before `cac:PaymentMeans`, and in Credit and Debit Note lines it
  goes after `cac:TaxTotal`. IDs are numbered from 1 (rule FAQ02).
- Advance payments: `domain.PrepaidPayment` and `Document.PrepaidPayments` render
  `cac:PrepaidPayment` (group FBD01) on the Invoice; their sum is still `Totals.PrepaidCents`.
- `Document.WithholdingTaxes` is rendered on the Invoice too (`cac:WithholdingTaxTotal`), where
  rule FAT01 limits it to the self-withholdings (autorretenciones) the issuer practices. It
  changes no total and carries no `cbc:TaxExemptionReason`, which only the Support Document and
  its Adjustment Note have. Credit and Debit Notes ignore it: their schemas have no such group.

Verified in DIAN habilitacion: invoices, credit notes and debit notes with line and document
discounts and charges, ReteFuente, ReteIVA and an advance payment were accepted without
notices. DIAN answers notice FAT07 for any ReteICA (07) withholding, which its table 13.3.11
gives no rates for. Documents that use none of these fields build exactly as in 2.1.0.

## [2.1.0] — 2026-11-19

### Added

- `signer.LoadPKCS12` reads BER-encoded `.p12`/`.pfx` files, as exported by Java tools and
  issued by several Colombian certificate authorities (indefinite lengths, content split in
  1000-byte chunks, legacy RC2-40 encryption). They load as they are; before, they failed with
  `asn1: syntax error: indefinite length found (not DER)` and had to be re-exported with OpenSSL.

### Changed

- PKCS#12 decoding moved from `software.sslmate.com/src/go-pkcs12` v0.7.2 to an internal copy
  (`internal/pkcs12`, BSD license kept in `internal/pkcs12/LICENSE`) that re-encodes every
  structure from BER to DER before parsing it. The MAC is still verified over the original
  bytes. DER files decode exactly as before, and the upstream test suite still passes.
  `golang.org/x/crypto` becomes a direct dependency.

## [2.0.1] — 2026-11-19

### Fixed

- The doc comment of `domain.Party.EntityTypeCode` had the codes backwards. DIAN table 13.2.3
  (TipoOrganizacion) and Technical Annex 1.9 rule FAK19 define `"1"` as legal entity (persona
  jurídica) and `"2"` as natural person (persona natural). The builder already behaved
  accordingly (it adds `cac:PartyIdentification` for `"2"`, as rule FAK61 expects for natural
  persons), but callers following the comment sent the codes swapped. The sample parties in the
  builder tests and their golden files now use the official codes. No API change.

## [2.0.0] — 2026-11-19

The module path is now `github.com/movaltech/cofacture/v2`. Code still using v1 keeps working
unchanged; to upgrade, run `go get github.com/movaltech/cofacture/v2` and replace
`github.com/movaltech/cofacture/` with `github.com/movaltech/cofacture/v2/` in your imports.

### Changed

- **Breaking:** every `soap.Client` method takes a `context.Context` as its first argument,
  e.g. `client.SendBillSync(ctx, fileName, zip)`. The request is built with
  `http.NewRequestWithContext`, so canceling the context or passing its deadline aborts an
  in-flight call; `HTTPClient.Timeout` still applies on top of it.
- **Breaking:** quantities and percentages use `decimal.Decimal`
  ([github.com/movaltech/decimal](https://github.com/movaltech/decimal)) instead of `float64`:
  `domain.Line.Quantity`, `domain.Tax.Percent`, `payroll.DeduccionPct.Porcentaje`,
  `payroll.FondoSP.Porcentaje`/`PorcentajeSub`, and `soap.TotalEImpuestos.Iva`/`Total`. Values are
  rendered exactly (round half away from zero), so `2.675` at 2 decimals is now `2.68`; float64
  with `%.2f` printed `2.67`. The XML generated for ordinary values is byte-identical to v1.
- **Breaking:** exported identifiers follow Go initialisms: `XmlBase64Bytes`, `XmlBytes`,
  `XmlBytesBase64`, `XmlDocumentKey`, `XmlFileName`, `DocumentTypeId`,
  `XMLParamsResponseTrackId` and `GetXmlByDocumentKey` are now `XMLBase64Bytes`, `XMLBytes`,
  `XMLBytesBase64`, `XMLDocumentKey`, `XMLFileName`, `DocumentTypeID`,
  `XMLParamsResponseTrackID` and `GetXMLByDocumentKey`. XML tags and SOAP action names on the
  wire are unchanged.
- SOAP responses are read with a 64 MiB limit.
- Requires Go 1.26.5 (the minimum of `github.com/movaltech/decimal`).

### Added

- `domain.FormatFixed(d, places)`, the exact fixed-decimal formatter used for quantities and
  percentages.

### Fixed

- A `.gitattributes` file forces LF line endings. With `core.autocrlf=true` on Windows, the
  golden-file tests failed after checkout because the XML fixtures were converted to CRLF.

## [1.0.0] — 2026-09-14

### Changed

- Module path is now `github.com/movaltech/cofacture`. No API changes from 0.2.0.

## [0.2.1] — 2026-09-13

### Deprecated

- The module `github.com/diegofxm/cofacture` is deprecated in its `go.mod`: it moved to
  `github.com/movaltech/cofacture`. No API changes from 0.2.0.

### Added

- GitHub Actions workflow (gofmt, go vet, build, tests with the race detector and coverage) and
  its badge in the README.

## [0.2.0] — 2026-09-04

### Changed

- **Breaking:** renamed `domain.Invoice` to `domain.Document` (file `domain/invoice.go` →
  `domain/document.go`). It was never Invoice-only — the same struct is the model for Support
  Document and Documento Equivalente Electrónico, and is embedded in `CreditNote`, `DebitNote`,
  and `AdjustmentNote`. The new name and doc comment reflect that; callers using `domain.Invoice`
  or the `.Invoice` embedded-field selector need to update to `domain.Document`/`.Document`.

## [0.1.2] — 2026-09-04

### Fixed

- Corrected a stale function-name reference in a doc comment (`appendSupplierParty` →
  `appendDSSupplierParty`).

### Testing

- Added regression tests for `signer.LoadPKCS12`'s CA-chain fix, and for `LoadPEM` — both were
  previously untested.
- Added tests for `qr.SupportDocumentURL`, `qr.AdjustmentNoteContent`, and the tax-fallback
  branches of both QR content builders (coverage 48.8% → 95.1%).
- Added tests for `internal/dianhash.Seed`, previously untested (coverage 0% → 100%).

## [0.1.1] — 2026-09-04

### Fixed

- Corrected the expected `ProfileID` value for Invoice, Credit Note, and Debit Note — found
  while testing against DIAN's certification environment. The generic `"DIAN 2.1"` does not
  match what the Technical Annex expects in `cbc:ProfileID`; it must name the specific document,
  e.g. `"DIAN 2.1: Factura Electrónica de Venta"`, `"DIAN 2.1: Nota Crédito de Factura
  Electrónica de Venta"`, or `"DIAN 2.1: Nota Débito de Factura Electrónica de Venta"`.
  `ProfileID` is a caller-supplied field on `domain.Invoice`, not hardcoded by the builder, so
  callers who used the old `"DIAN 2.1"` value should update it.
- `signer.LoadPKCS12` now accepts `.p12`/`.pfx` files that bundle a CA chain alongside the leaf
  certificate — the previous implementation (`pkcs12.Decode`) rejected any file with more than
  the certificate and key ("expected exactly two safe bags"), which real DIAN-issued certificates
  routinely violate. Switched to `pkcs12.DecodeChain`; the chain itself is discarded, since DIAN's
  XAdES-EPES signature only ever embeds the leaf certificate.

### Documentation

- Documented a DIAN business rule confirmed against real submissions: the issuer's identification
  must use `TypeCode: "31"` (NIT) — not `"13"` (cédula) — for Debit Notes, and the acquirer's must
  do the same for Support Documents, even when the same party identifies with `"13"` without
  issue on an Invoice or Credit Note. Also documented that `TaxSchemeCode`/`TaxSchemeName` must
  reflect a real tax regime once a party is NIT-identified. Doc comments only, no behavior change.
- Added a "Document coverage" table to the README showing certification status per document
  type, and updated the Quick Start example to fetch the numbering range via
  `GetNumberingRange`. General wording cleanup throughout.

## [0.1.0] — 2026-09-04

Initial release.

### Added

- UBL 2.1 document builders: Electronic Sales Invoice, Credit Note, Debit Note, Support
  Document, Adjustment Note to the Support Document, Attached Document, and Documento
  Equivalente Electrónico (POS ticket and other sub-types).
- Individual Electronic Payroll builder (`NominaIndividual`) and its adjustment/cancellation
  variants.
- RADIAN event builders: Acuse de Recibo, Reclamo, Recibo del Bien, Aceptación Expresa,
  Aceptación Tácita.
- CUFE, CUDE, CUDS, and CUNE computation per the DIAN Technical Annexes.
- XAdES-EPES signing (C14N 1.0, RSA-SHA256), loading certificates from PEM or PKCS#12.
- ZIP packaging matching the file-naming convention DIAN's receiving service requires.
- SOAP 1.2 + WS-Security client implementing all 16 operations of the `WcfDianCustomerServices`
  contract, for both habilitación and producción.
- Response parser turning DIAN's validation output into a structured result.

[2.10.0]: https://github.com/movaltech/cofacture/compare/v2.8.1...v2.10.0
[2.9.0]: https://github.com/movaltech/cofacture/compare/v2.8.1...v2.9.0
[2.8.1]: https://github.com/movaltech/cofacture/compare/v2.8.0...v2.8.1
[2.8.0]: https://github.com/movaltech/cofacture/compare/v2.7.0...v2.8.0
[2.7.0]: https://github.com/movaltech/cofacture/compare/v2.6.0...v2.7.0
[2.6.0]: https://github.com/movaltech/cofacture/compare/v2.5.0...v2.6.0
[2.5.0]: https://github.com/movaltech/cofacture/compare/v2.4.0...v2.5.0
[2.4.0]: https://github.com/movaltech/cofacture/compare/v2.3.0...v2.4.0
[2.3.0]: https://github.com/movaltech/cofacture/compare/v2.2.2...v2.3.0
[2.2.2]: https://github.com/movaltech/cofacture/compare/v2.2.1...v2.2.2
[2.2.1]: https://github.com/movaltech/cofacture/compare/v2.1.0...v2.2.1
[2.2.0]: https://github.com/movaltech/cofacture/compare/v2.1.0...v2.2.0
[2.1.0]: https://github.com/movaltech/cofacture/compare/v2.0.1...v2.1.0
[2.0.1]: https://github.com/movaltech/cofacture/compare/v2.0.0...v2.0.1
[2.0.0]: https://github.com/movaltech/cofacture/compare/v1.0.0...v2.0.0
[1.0.0]: https://github.com/movaltech/cofacture/compare/v0.2.1...v1.0.0
[0.2.1]: https://github.com/movaltech/cofacture/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/movaltech/cofacture/compare/v0.1.2...v0.2.0
[0.1.2]: https://github.com/movaltech/cofacture/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/movaltech/cofacture/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/movaltech/cofacture/releases/tag/v0.1.0
