// Copyright (c) 2026 Diego Montoya
// SPDX-License-Identifier: AGPL-3.0

package reader

import (
	"fmt"
	"strings"

	"github.com/beevik/etree"
	"github.com/movaltech/cofacture/v2/domain"
	ubl "github.com/movaltech/cofacture/v2/xml"
	"github.com/movaltech/decimal"
)

// Document is an Invoice, CreditNote or DebitNote as its issuer wrote it. Amounts are decimals
// as they come in the XML (an issuer may write more than two decimals); codes are the annex's,
// not checked against any catalog. A field the document leaves out stays empty.
type Document struct {
	Kind Kind
	// TypeCode is cbc:InvoiceTypeCode ("01", "02", "03"…) or cbc:CreditNoteTypeCode ("91");
	// a DebitNote has none in UBL, so it is "92".
	TypeCode        string
	CustomizationID string // the operation type, e.g. "10"
	ProfileID       string
	EnvironmentCode string // cbc:ProfileExecutionID: "1" production, "2" test
	// ID is the document's number with its prefix (cbc:ID), e.g. "SETP990000035"; Prefix is
	// the prefix the numbering range declares (sts:InvoiceControl), empty on notes.
	ID     string
	Prefix string
	// UUID is the CUFE (or CUDE) and UUIDScheme its cbc:UUID/@schemeName, e.g. "CUFE-SHA384".
	UUID       string
	UUIDScheme string

	IssueDate string // YYYY-MM-DD
	IssueTime string
	DueDate   string
	Notes     []string
	Currency  string // cbc:DocumentCurrencyCode
	// OrderReference is the buyer's purchase order number (cac:OrderReference/cbc:ID).
	OrderReference string

	// BillingReferences are the documents a note corrects (cac:BillingReference).
	BillingReferences []BillingReference
	// Discrepancies are a note's correction concepts (cac:DiscrepancyResponse).
	Discrepancies []domain.DiscrepancyResponse

	Supplier Party // cac:AccountingSupplierParty
	Customer Party // cac:AccountingCustomerParty

	PaymentMeans     []PaymentMeans
	AllowanceCharges []AllowanceCharge
	Taxes            []TaxTotal // cac:TaxTotal
	Withholdings     []TaxTotal // cac:WithholdingTaxTotal
	Totals           Totals
	Lines            []Line
}

// BillingReference is a document a note refers to.
type BillingReference struct {
	ID         string
	UUID       string
	UUIDScheme string
	IssueDate  string
}

// Party is the supplier or the customer.
type Party struct {
	// EntityTypeCode is cbc:AdditionalAccountID: "1" legal entity, "2" natural person.
	EntityTypeCode string
	// Name is the registration name (cac:PartyTaxScheme, else cac:PartyLegalEntity, else
	// cac:PartyName); TradeName is cac:PartyName when it differs.
	Name      string
	TradeName string
	// Identification comes from cac:PartyTaxScheme/cbc:CompanyID (schemeName the type,
	// schemeID the check digit), else cac:PartyLegalEntity or cac:PartyIdentification.
	Identification domain.Identification
	TaxRegimeCode  string   // cbc:TaxLevelCode/@listName
	LiabilityCodes []string // cbc:TaxLevelCode, split on ";"
	TaxSchemeCode  string
	TaxSchemeName  string
	// IndustryClassificationCodes are the CIIU codes, split on ";".
	IndustryClassificationCodes []string
	// Address is cac:PhysicalLocation/cac:Address, else cac:RegistrationAddress.
	Address domain.Address
	Email   string
	Phone   string
}

// PaymentMeans is cac:PaymentMeans.
type PaymentMeans struct {
	FormCode   string // cbc:ID: "1" cash, "2" credit
	MethodCode string // cbc:PaymentMeansCode
	DueDate    string
	References []string // cbc:PaymentID
}

// AllowanceCharge is a discount or a charge, on the document or on a line.
type AllowanceCharge struct {
	Charge     bool
	ReasonCode string
	Reason     string
	Percent    decimal.Decimal
	Amount     decimal.Decimal
	BaseAmount decimal.Decimal
}

// TaxTotal is one tax (or withholding) with its subtotals.
type TaxTotal struct {
	Amount    decimal.Decimal
	Subtotals []TaxSubtotal
}

// TaxSubtotal is one rate of a tax. A nominal tax (IBUA, ICL, bags…) carries BaseUnitCode,
// BaseUnitMeasure and PerUnitAmount instead of Percent.
type TaxSubtotal struct {
	TypeCode        string // cac:TaxScheme/cbc:ID, e.g. "01" IVA, "06" ReteFuente
	TypeName        string
	TaxableAmount   decimal.Decimal
	Amount          decimal.Decimal
	Percent         decimal.Decimal
	BaseUnitCode    string
	BaseUnitMeasure decimal.Decimal
	PerUnitAmount   decimal.Decimal
}

// Totals is cac:LegalMonetaryTotal (cac:RequestedMonetaryTotal on a DebitNote).
type Totals struct {
	LineExtension  decimal.Decimal
	TaxExclusive   decimal.Decimal
	TaxInclusive   decimal.Decimal
	AllowanceTotal decimal.Decimal
	ChargeTotal    decimal.Decimal
	Prepaid        decimal.Decimal
	Rounding       decimal.Decimal
	Payable        decimal.Decimal
}

// Line is a cac:InvoiceLine, cac:CreditNoteLine or cac:DebitNoteLine.
type Line struct {
	ID            string
	Quantity      decimal.Decimal
	UnitCode      string
	LineExtension decimal.Decimal
	FreeOfCharge  bool
	Description   string
	// SellersItemID is the supplier's own code for the item; StandardItemID the code in the
	// standard StandardItemScheme names (cbc:ID/@schemeID, e.g. "999" own, "010" GTIN).
	SellersItemID      string
	StandardItemID     string
	StandardItemScheme string
	BrandName          string
	ModelName          string
	Price              decimal.Decimal
	BaseQuantity       decimal.Decimal
	AllowanceCharges   []AllowanceCharge
	Taxes              []TaxTotal
	Withholdings       []TaxTotal
}

func parseRoot(root *etree.Element) (*Document, error) {
	d := &Document{Kind: Kind(root.Tag)}
	var lineTag, qtyTag, totalsTag string
	switch d.Kind {
	case KindInvoice:
		d.TypeCode = text(child(root, "cbc:InvoiceTypeCode"))
		lineTag, qtyTag, totalsTag = "cac:InvoiceLine", "cbc:InvoicedQuantity", "cac:LegalMonetaryTotal"
	case KindCreditNote:
		d.TypeCode = text(child(root, "cbc:CreditNoteTypeCode"))
		lineTag, qtyTag, totalsTag = "cac:CreditNoteLine", "cbc:CreditedQuantity", "cac:LegalMonetaryTotal"
	case KindDebitNote:
		d.TypeCode = "92"
		lineTag, qtyTag, totalsTag = "cac:DebitNoteLine", "cbc:DebitedQuantity", "cac:RequestedMonetaryTotal"
	default:
		return nil, fmt.Errorf("%w: the root is %s", ErrNotADocument, root.Tag)
	}
	p := &parser{}
	d.CustomizationID = text(child(root, "cbc:CustomizationID"))
	d.ProfileID = text(child(root, "cbc:ProfileID"))
	d.EnvironmentCode = text(child(root, "cbc:ProfileExecutionID"))
	d.ID = text(child(root, "cbc:ID"))
	if uuid := child(root, "cbc:UUID"); uuid != nil {
		d.UUID, d.UUIDScheme = text(uuid), uuid.SelectAttrValue("schemeName", "")
	}
	d.IssueDate = text(child(root, "cbc:IssueDate"))
	d.IssueTime = text(child(root, "cbc:IssueTime"))
	d.DueDate = text(child(root, "cbc:DueDate"))
	for _, n := range children(root, "cbc:Note") {
		d.Notes = append(d.Notes, text(n))
	}
	d.Currency = text(child(root, "cbc:DocumentCurrencyCode"))
	d.OrderReference = text(path2(root, "cac:OrderReference", "cbc:ID"))
	d.Prefix = text(findPath(root, "ext:UBLExtensions", "sts:DianExtensions", "sts:InvoiceControl", "sts:AuthorizedInvoices", "sts:Prefix"))

	for _, br := range children(root, "cac:BillingReference") {
		ref := child(br, "cac:InvoiceDocumentReference")
		if ref == nil {
			continue
		}
		b := BillingReference{ID: text(child(ref, "cbc:ID")), IssueDate: text(child(ref, "cbc:IssueDate"))}
		if uuid := child(ref, "cbc:UUID"); uuid != nil {
			b.UUID, b.UUIDScheme = text(uuid), uuid.SelectAttrValue("schemeName", "")
		}
		d.BillingReferences = append(d.BillingReferences, b)
	}
	for _, dr := range children(root, "cac:DiscrepancyResponse") {
		d.Discrepancies = append(d.Discrepancies, domain.DiscrepancyResponse{
			ReferenceID:  text(child(dr, "cbc:ReferenceID")),
			ResponseCode: text(child(dr, "cbc:ResponseCode")),
			Description:  text(child(dr, "cbc:Description")),
		})
	}

	d.Supplier = p.party(child(root, "cac:AccountingSupplierParty"))
	d.Customer = p.party(child(root, "cac:AccountingCustomerParty"))
	for _, pm := range children(root, "cac:PaymentMeans") {
		m := PaymentMeans{FormCode: text(child(pm, "cbc:ID")), MethodCode: text(child(pm, "cbc:PaymentMeansCode")), DueDate: text(child(pm, "cbc:PaymentDueDate"))}
		for _, id := range children(pm, "cbc:PaymentID") {
			m.References = append(m.References, text(id))
		}
		d.PaymentMeans = append(d.PaymentMeans, m)
	}
	d.AllowanceCharges = p.allowanceCharges(root)
	d.Taxes = p.taxTotals(root, "cac:TaxTotal")
	d.Withholdings = p.taxTotals(root, "cac:WithholdingTaxTotal")
	if t := child(root, totalsTag); t != nil {
		d.Totals = Totals{
			LineExtension:  p.amount(child(t, "cbc:LineExtensionAmount")),
			TaxExclusive:   p.amount(child(t, "cbc:TaxExclusiveAmount")),
			TaxInclusive:   p.amount(child(t, "cbc:TaxInclusiveAmount")),
			AllowanceTotal: p.amount(child(t, "cbc:AllowanceTotalAmount")),
			ChargeTotal:    p.amount(child(t, "cbc:ChargeTotalAmount")),
			Prepaid:        p.amount(child(t, "cbc:PrepaidAmount")),
			Rounding:       p.amount(child(t, "cbc:PayableRoundingAmount")),
			Payable:        p.amount(child(t, "cbc:PayableAmount")),
		}
	}
	for _, l := range children(root, lineTag) {
		d.Lines = append(d.Lines, p.line(l, qtyTag))
	}
	if p.err != nil {
		return nil, p.err
	}
	return d, nil
}

// parser keeps the first amount that does not parse, so one error explains the whole read.
type parser struct{ err error }

func (p *parser) amount(el *etree.Element) decimal.Decimal {
	s := text(el)
	if s == "" {
		return decimal.Zero()
	}
	v, err := decimal.Parse(s)
	if err != nil && p.err == nil {
		p.err = fmt.Errorf("reader: %s %q is not a number", el.Tag, s)
	}
	return v
}

func (p *parser) party(el *etree.Element) Party {
	if el == nil {
		return Party{}
	}
	party := child(el, "cac:Party")
	out := Party{EntityTypeCode: text(child(el, "cbc:AdditionalAccountID"))}
	out.TradeName = text(path2(party, "cac:PartyName", "cbc:Name"))
	if codes := text(child(party, "cbc:IndustryClassificationCode")); codes != "" {
		out.IndustryClassificationCodes = splitCodes(codes)
	}
	tax := child(party, "cac:PartyTaxScheme")
	legal := child(party, "cac:PartyLegalEntity")
	out.Name = first(text(child(tax, "cbc:RegistrationName")), text(child(legal, "cbc:RegistrationName")), out.TradeName)
	if out.TradeName == out.Name {
		out.TradeName = ""
	}
	id := child(tax, "cbc:CompanyID")
	if id == nil {
		id = child(legal, "cbc:CompanyID")
	}
	if id == nil {
		id = path2(party, "cac:PartyIdentification", "cbc:ID")
	}
	if id != nil {
		out.Identification = domain.Identification{Number: text(id), TypeCode: id.SelectAttrValue("schemeName", ""), VerificationCode: id.SelectAttrValue("schemeID", "")}
	}
	if tlc := child(tax, "cbc:TaxLevelCode"); tlc != nil {
		out.TaxRegimeCode = tlc.SelectAttrValue("listName", "")
		out.LiabilityCodes = splitCodes(text(tlc))
	}
	out.TaxSchemeCode = text(path2(tax, "cac:TaxScheme", "cbc:ID"))
	out.TaxSchemeName = text(path2(tax, "cac:TaxScheme", "cbc:Name"))
	addr := path2(party, "cac:PhysicalLocation", "cac:Address")
	if addr == nil {
		addr = child(tax, "cac:RegistrationAddress")
	}
	out.Address = address(addr)
	out.Email = text(path2(party, "cac:Contact", "cbc:ElectronicMail"))
	out.Phone = text(path2(party, "cac:Contact", "cbc:Telephone"))
	return out
}

func address(el *etree.Element) domain.Address {
	if el == nil {
		return domain.Address{}
	}
	return domain.Address{
		Line:        text(path2(el, "cac:AddressLine", "cbc:Line")),
		CityCode:    text(child(el, "cbc:ID")),
		CityName:    text(child(el, "cbc:CityName")),
		PostalZone:  text(child(el, "cbc:PostalZone")),
		StateCode:   text(child(el, "cbc:CountrySubentityCode")),
		StateName:   text(child(el, "cbc:CountrySubentity")),
		CountryCode: text(path2(el, "cac:Country", "cbc:IdentificationCode")),
		CountryName: text(path2(el, "cac:Country", "cbc:Name")),
	}
}

func (p *parser) allowanceCharges(parent *etree.Element) []AllowanceCharge {
	var out []AllowanceCharge
	for _, ac := range children(parent, "cac:AllowanceCharge") {
		out = append(out, AllowanceCharge{
			Charge:     strings.EqualFold(text(child(ac, "cbc:ChargeIndicator")), "true"),
			ReasonCode: text(child(ac, "cbc:AllowanceChargeReasonCode")),
			Reason:     text(child(ac, "cbc:AllowanceChargeReason")),
			Percent:    p.amount(child(ac, "cbc:MultiplierFactorNumeric")),
			Amount:     p.amount(child(ac, "cbc:Amount")),
			BaseAmount: p.amount(child(ac, "cbc:BaseAmount")),
		})
	}
	return out
}

func (p *parser) taxTotals(parent *etree.Element, tag string) []TaxTotal {
	var out []TaxTotal
	for _, tt := range children(parent, tag) {
		t := TaxTotal{Amount: p.amount(child(tt, "cbc:TaxAmount"))}
		for _, sub := range children(tt, "cac:TaxSubtotal") {
			category := child(sub, "cac:TaxCategory")
			measure := child(sub, "cbc:BaseUnitMeasure")
			s := TaxSubtotal{
				TypeCode:        text(path2(category, "cac:TaxScheme", "cbc:ID")),
				TypeName:        text(path2(category, "cac:TaxScheme", "cbc:Name")),
				TaxableAmount:   p.amount(child(sub, "cbc:TaxableAmount")),
				Amount:          p.amount(child(sub, "cbc:TaxAmount")),
				Percent:         p.amount(first2(child(sub, "cbc:Percent"), child(category, "cbc:Percent"))),
				BaseUnitMeasure: p.amount(measure),
				PerUnitAmount:   p.amount(child(sub, "cbc:PerUnitAmount")),
			}
			if measure != nil {
				s.BaseUnitCode = measure.SelectAttrValue("unitCode", "")
			}
			t.Subtotals = append(t.Subtotals, s)
		}
		out = append(out, t)
	}
	return out
}

func (p *parser) line(el *etree.Element, qtyTag string) Line {
	qty := child(el, qtyTag)
	item := child(el, "cac:Item")
	l := Line{
		ID:            text(child(el, "cbc:ID")),
		Quantity:      p.amount(qty),
		LineExtension: p.amount(child(el, "cbc:LineExtensionAmount")),
		FreeOfCharge:  strings.EqualFold(text(child(el, "cbc:FreeOfChargeIndicator")), "true"),
		Description:   strings.Join(texts(children(item, "cbc:Description")), " "),
		SellersItemID: text(path2(item, "cac:SellersItemIdentification", "cbc:ID")),
		BrandName:     text(child(item, "cbc:BrandName")),
		ModelName:     text(child(item, "cbc:ModelName")),
		Price:         p.amount(path2(el, "cac:Price", "cbc:PriceAmount")),
		BaseQuantity:  p.amount(path2(el, "cac:Price", "cbc:BaseQuantity")),
	}
	if qty != nil {
		l.UnitCode = qty.SelectAttrValue("unitCode", "")
	}
	if sii := path2(item, "cac:StandardItemIdentification", "cbc:ID"); sii != nil {
		l.StandardItemID, l.StandardItemScheme = text(sii), sii.SelectAttrValue("schemeID", "")
	}
	l.AllowanceCharges = p.allowanceCharges(el)
	l.Taxes = p.taxTotals(el, "cac:TaxTotal")
	l.Withholdings = p.taxTotals(el, "cac:WithholdingTaxTotal")
	return l
}

// The helpers below match elements by namespace URI and local name ("cbc:ID" means the ID of
// the common basic components namespace), whatever prefix the issuer chose. A nil element
// gives nil or "", so a missing group reads as empty.

var namespaces = map[string]string{"cac": ubl.NSCac, "cbc": ubl.NSCbc, "ext": ubl.NSExt, "sts": ubl.NSSts}

func matches(el *etree.Element, qname string) bool {
	prefix, local, _ := strings.Cut(qname, ":")
	return el.Tag == local && el.NamespaceURI() == namespaces[prefix]
}

func child(el *etree.Element, qname string) *etree.Element {
	if el == nil {
		return nil
	}
	for _, c := range el.ChildElements() {
		if matches(c, qname) {
			return c
		}
	}
	return nil
}

func children(el *etree.Element, qname string) []*etree.Element {
	if el == nil {
		return nil
	}
	var out []*etree.Element
	for _, c := range el.ChildElements() {
		if matches(c, qname) {
			out = append(out, c)
		}
	}
	return out
}

func path2(el *etree.Element, qnames ...string) *etree.Element {
	for _, q := range qnames {
		el = child(el, q)
	}
	return el
}

// findPath is path2 where the first step is any UBLExtension's content: DIAN's extensions sit
// in one of several ext:UBLExtension elements.
func findPath(root *etree.Element, extensions string, rest ...string) *etree.Element {
	for _, ext := range children(child(root, extensions), "ext:UBLExtension") {
		if el := path2(child(ext, "ext:ExtensionContent"), rest...); el != nil {
			return el
		}
	}
	return nil
}

func text(el *etree.Element) string {
	if el == nil {
		return ""
	}
	return strings.TrimSpace(el.Text())
}

func texts(els []*etree.Element) []string {
	out := make([]string, 0, len(els))
	for _, e := range els {
		if t := text(e); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func splitCodes(s string) []string {
	var out []string
	for _, c := range strings.Split(s, ";") {
		if c = strings.TrimSpace(c); c != "" {
			out = append(out, c)
		}
	}
	return out
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func first2(a, b *etree.Element) *etree.Element {
	if a != nil {
		return a
	}
	return b
}
