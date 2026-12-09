// Copyright (c) 2026 Diego Montoya
// SPDX-License-Identifier: AGPL-3.0

package payroll

import (
	"errors"
	"strconv"

	"github.com/beevik/etree"
	"github.com/movaltech/cofacture/v2/domain"
	ubl "github.com/movaltech/cofacture/v2/xml"
	"github.com/movaltech/decimal"
)

const (
	nsNomina             = "dian:gov:co:facturaelectronica:NominaIndividual"
	schemaLocationNomina = "dian:gov:co:facturaelectronica:NominaIndividual NominaIndividualElectronicaXSD.xsd"
	nsAjuste             = "dian:gov:co:facturaelectronica:NominaIndividualDeAjuste"
	schemaLocationAjuste = "dian:gov:co:facturaelectronica:NominaIndividualDeAjuste NominaIndividualDeAjusteElectronicaXSD.xsd"

	// EncripCUNE is the fixed value of the InformacionGeneral/@EncripCUNE attribute.
	EncripCUNE = "CUNE-SHA384"
	// Version is InformacionGeneral/@Version of a NominaIndividual (rule NIE022).
	Version = "V1.0: Documento Soporte de Pago de Nómina Electrónica"
	// VersionAjuste is InformacionGeneral/@Version of a NominaIndividualDeAjuste (NIAE022).
	VersionAjuste = "V1.0: Nota de Ajuste de Documento Soporte de Pago de Nómina Electrónica"

	// TipoXML of table 5.5.7.
	TipoNomina = "102"
	TipoAjuste = "103"
	// TipoNota of table 5.5.8.
	NotaReemplazar = "1"
	NotaEliminar   = "2"
)

// ErrAdjustmentType is returned by Build for a TipoXML other than "102": a Nota de Ajuste is
// built with BuildReplace or BuildDelete.
var ErrAdjustmentType = errors.New(`payroll: Build builds a NominaIndividual ("102"); build a Nota de Ajuste with BuildReplace or BuildDelete`)

// Predecesor is the document a Nota de Ajuste replaces or deletes: its Numero, CUNE and
// FechaGen.
type Predecesor struct {
	Numero   string
	CUNE     string
	FechaGen string // "2026-12-01"
}

// Build builds the XML tree of a NominaIndividual, with its CUNE, the software security code
// (securitycode.Compute(softwareID, pin, n.Numero)) and the CodigoQR
// (qr.URL(ambiente, cune)) already computed. The document is not signed yet: call
// builder.SignaturePlaceholder and signer.Sign afterward, as for an invoice.
//
// The totals (DevengadosTotalCents, DeduccionesTotalCents, ComprobanteTotalCents) are the
// caller's, the same ones it passes to Cune.
func Build(n Nomina, cune, softwareSC, codigoQR string) (*etree.Document, error) {
	switch n.TipoXML {
	case "":
		n.TipoXML = TipoNomina
	case TipoNomina:
	default:
		return nil, ErrAdjustmentType
	}
	if n.Novedad && n.CUNENovedad == "" {
		return nil, errors.New("payroll: a Novedad needs the CUNE it is about (CUNENovedad)")
	}
	doc, root := newDocument("NominaIndividual", nsNomina, schemaLocationNomina)
	novedad := root.CreateElement("Novedad")
	novedad.CreateAttr("CUNENov", n.CUNENovedad)
	novedad.SetText(boolStr(n.Novedad))
	if err := writeBody(root, n, Version, cune, softwareSC, codigoQR); err != nil {
		return nil, err
	}
	return doc, nil
}

// BuildReplace builds a Nota de Ajuste that replaces pred (TipoNota "1"): n is the whole new
// document, with its own number, CUNE (Cune with TipoXML "103") and totals.
func BuildReplace(n Nomina, pred Predecesor, cune, softwareSC, codigoQR string) (*etree.Document, error) {
	if pred.Numero == "" || pred.CUNE == "" || pred.FechaGen == "" {
		return nil, errors.New("payroll: a replacement needs the predecessor's Numero, CUNE and FechaGen")
	}
	n.TipoXML = TipoAjuste
	doc, root := newDocument("NominaIndividualDeAjuste", nsAjuste, schemaLocationAjuste)
	root.CreateElement("TipoNota").SetText(NotaReemplazar)
	r := root.CreateElement("Reemplazar")
	predecessor(r, "ReemplazandoPredecesor", pred)
	if err := writeBody(r, n, VersionAjuste, cune, softwareSC, codigoQR); err != nil {
		return nil, err
	}
	return doc, nil
}

// Eliminacion is the data of a Nota de Ajuste that deletes a document: its own number, place
// and generation, the provider and the employer, without employee or amounts.
type Eliminacion struct {
	Consecutivo, Prefijo, Numero string
	Ambiente                     string
	FechaGen, HoraGen            string
	Pais, DepartamentoEstado     string
	MunicipioCiudad, Idioma      string
	SoftwareID                   string

	ProveedorNIT, ProveedorDV, ProveedorRazonSocial                            string
	ProveedorApellido1, ProveedorApellido2, ProveedorNombre1, ProveedorNombre2 string

	Notas     string
	Empleador Empleador
}

// BuildDelete builds a Nota de Ajuste that deletes pred (TipoNota "2"), sent when a document
// went out by mistake. Its CUNE is CuneDelete's.
func BuildDelete(e Eliminacion, pred Predecesor, cune, softwareSC, codigoQR string) (*etree.Document, error) {
	if pred.Numero == "" || pred.CUNE == "" || pred.FechaGen == "" {
		return nil, errors.New("payroll: a deletion needs the predecessor's Numero, CUNE and FechaGen")
	}
	doc, root := newDocument("NominaIndividualDeAjuste", nsAjuste, schemaLocationAjuste)
	root.CreateElement("TipoNota").SetText(NotaEliminar)
	el := root.CreateElement("Eliminar")
	predecessor(el, "EliminandoPredecesor", pred)

	seq := el.CreateElement("NumeroSecuenciaXML")
	seq.CreateAttr("Prefijo", e.Prefijo)
	seq.CreateAttr("Consecutivo", e.Consecutivo)
	seq.CreateAttr("Numero", e.Numero)
	place(el, e.Pais, e.DepartamentoEstado, e.MunicipioCiudad, e.Idioma)
	provider(el, e.ProveedorRazonSocial, e.ProveedorApellido1, e.ProveedorApellido2, e.ProveedorNombre1, e.ProveedorNombre2,
		e.ProveedorNIT, e.ProveedorDV, e.SoftwareID, softwareSC)
	el.CreateElement("CodigoQR").SetText(codigoQR)
	info := el.CreateElement("InformacionGeneral")
	info.CreateAttr("Version", VersionAjuste)
	info.CreateAttr("Ambiente", e.Ambiente)
	info.CreateAttr("TipoXML", TipoAjuste)
	info.CreateAttr("CUNE", cune)
	info.CreateAttr("EncripCUNE", EncripCUNE)
	info.CreateAttr("FechaGen", e.FechaGen)
	info.CreateAttr("HoraGen", e.HoraGen)
	if e.Notas != "" {
		el.CreateElement("Notas").SetText(e.Notas)
	}
	employer(el, e.Empleador)
	return doc, nil
}

// newDocument starts a payroll document with its namespaces and the empty extension the
// signature goes in (a payroll document has no DianExtensions).
func newDocument(name, ns, schemaLocation string) (*etree.Document, *etree.Element) {
	doc := etree.NewDocument()
	doc.CreateProcInst("xml", `version="1.0" encoding="UTF-8" standalone="no"`)
	root := doc.CreateElement(name)
	root.CreateAttr("xmlns", ns)
	root.CreateAttr("xmlns:xs", ubl.NSXsi)
	root.CreateAttr("xmlns:ds", ubl.NSDs)
	root.CreateAttr("xmlns:ext", ubl.NSExt)
	root.CreateAttr("xmlns:xades", ubl.NSXades)
	root.CreateAttr("xmlns:xades141", ubl.NSXades141)
	root.CreateAttr("xmlns:xsi", ubl.NSXsi)
	root.CreateAttr("SchemaLocation", "")
	root.CreateAttr("xsi:schemaLocation", schemaLocation)
	root.CreateElement("ext:UBLExtensions").CreateElement("ext:UBLExtension").CreateElement("ext:ExtensionContent")
	return doc, root
}

func predecessor(parent *etree.Element, name string, p Predecesor) {
	el := parent.CreateElement(name)
	el.CreateAttr("NumeroPred", p.Numero)
	el.CreateAttr("CUNEPred", p.CUNE)
	el.CreateAttr("FechaGenPred", p.FechaGen)
}

func place(parent *etree.Element, pais, departamento, municipio, idioma string) {
	el := parent.CreateElement("LugarGeneracionXML")
	el.CreateAttr("Pais", pais)
	el.CreateAttr("DepartamentoEstado", departamento)
	el.CreateAttr("MunicipioCiudad", municipio)
	el.CreateAttr("Idioma", idioma)
}

func provider(parent *etree.Element, razon, ap1, ap2, nom1, nom2, nit, dv, softwareID, softwareSC string) {
	el := parent.CreateElement("ProveedorXML")
	optAttr(el, "RazonSocial", razon)
	optAttr(el, "PrimerApellido", ap1)
	optAttr(el, "SegundoApellido", ap2)
	optAttr(el, "PrimerNombre", nom1)
	optAttr(el, "OtrosNombres", nom2)
	el.CreateAttr("NIT", nit)
	el.CreateAttr("DV", dv)
	el.CreateAttr("SoftwareID", softwareID)
	el.CreateAttr("SoftwareSC", softwareSC)
}

// optAttr writes an optional attribute only when it has a value: DIAN rejects a name attribute
// that is present but empty (rules NIE049, NIE206 to NIE213), as with a company's names, which
// carries RazonSocial alone, or an employee without other names.
func optAttr(el *etree.Element, name, value string) {
	if value != "" {
		el.CreateAttr(name, value)
	}
}

func employer(parent *etree.Element, e Empleador) {
	el := parent.CreateElement("Empleador")
	optAttr(el, "RazonSocial", e.RazonSocial)
	optAttr(el, "PrimerApellido", e.PrimerApellido)
	optAttr(el, "SegundoApellido", e.SegundoApellido)
	optAttr(el, "PrimerNombre", e.PrimerNombre)
	optAttr(el, "OtrosNombres", e.OtrosNombres)
	el.CreateAttr("NIT", e.NIT)
	el.CreateAttr("DV", e.DV)
	el.CreateAttr("Pais", e.Pais)
	el.CreateAttr("DepartamentoEstado", e.Departamento)
	el.CreateAttr("MunicipioCiudad", e.Municipio)
	el.CreateAttr("Direccion", e.Direccion)
}

// writeBody writes what a NominaIndividual and a replacing Nota de Ajuste share, from Periodo
// to ComprobanteTotal.
func writeBody(parent *etree.Element, n Nomina, version, cune, softwareSC, codigoQR string) error {
	if len(n.FechasPago) == 0 {
		return errors.New("payroll: FechasPago must not be empty")
	}
	fecRetiro := n.FechaRetiro
	if fecRetiro == "" {
		fecRetiro = "9999-12-31"
	}
	periodo := parent.CreateElement("Periodo")
	periodo.CreateAttr("FechaIngreso", n.FechaIngreso)
	periodo.CreateAttr("FechaRetiro", fecRetiro)
	periodo.CreateAttr("FechaLiquidacionInicio", n.FechaLiquidacionInicio)
	periodo.CreateAttr("FechaLiquidacionFin", n.FechaLiquidacionFin)
	periodo.CreateAttr("TiempoLaborado", strconv.Itoa(n.TiempoLaborado))
	periodo.CreateAttr("FechaGen", n.FechaGen)

	seq := parent.CreateElement("NumeroSecuenciaXML")
	seq.CreateAttr("CodigoTrabajador", n.Trabajador.CodigoTrabajador)
	seq.CreateAttr("Prefijo", n.Prefijo)
	seq.CreateAttr("Consecutivo", n.Consecutivo)
	seq.CreateAttr("Numero", n.Numero)

	place(parent, n.Pais, n.DepartamentoEstado, n.MunicipioCiudad, n.Idioma)
	provider(parent, n.ProveedorRazonSocial, n.ProveedorApellido1, n.ProveedorApellido2, n.ProveedorNombre1, n.ProveedorNombre2,
		n.ProveedorNIT, n.ProveedorDV, n.SoftwareID, softwareSC)
	parent.CreateElement("CodigoQR").SetText(codigoQR)

	info := parent.CreateElement("InformacionGeneral")
	info.CreateAttr("Version", version)
	info.CreateAttr("Ambiente", n.Ambiente)
	info.CreateAttr("TipoXML", n.TipoXML)
	info.CreateAttr("CUNE", cune)
	info.CreateAttr("EncripCUNE", EncripCUNE)
	info.CreateAttr("FechaGen", n.FechaGen)
	info.CreateAttr("HoraGen", n.HoraGen)
	info.CreateAttr("PeriodoNomina", strconv.Itoa(n.PeriodoNomina))
	info.CreateAttr("TipoMoneda", n.TipoMoneda)
	info.CreateAttr("TRM", n.TRM)

	if n.Notas != "" {
		parent.CreateElement("Notas").SetText(n.Notas)
	}
	employer(parent, n.Empleador)

	trab := parent.CreateElement("Trabajador")
	trab.CreateAttr("TipoTrabajador", n.Trabajador.TipoTrabajador)
	trab.CreateAttr("SubTipoTrabajador", n.Trabajador.SubTipoTrabajador)
	trab.CreateAttr("AltoRiesgoPension", boolStr(n.Trabajador.AltoRiesgoPension))
	trab.CreateAttr("TipoDocumento", n.Trabajador.TipoDocumento)
	trab.CreateAttr("NumeroDocumento", n.Trabajador.NumeroDocumento)
	trab.CreateAttr("PrimerApellido", n.Trabajador.PrimerApellido)
	trab.CreateAttr("SegundoApellido", n.Trabajador.SegundoApellido)
	trab.CreateAttr("PrimerNombre", n.Trabajador.PrimerNombre)
	optAttr(trab, "OtrosNombres", n.Trabajador.OtrosNombres)
	trab.CreateAttr("LugarTrabajoPais", n.Trabajador.LugarPais)
	trab.CreateAttr("LugarTrabajoDepartamentoEstado", n.Trabajador.LugarDepartamento)
	trab.CreateAttr("LugarTrabajoMunicipioCiudad", n.Trabajador.LugarMunicipio)
	trab.CreateAttr("LugarTrabajoDireccion", n.Trabajador.LugarDireccion)
	trab.CreateAttr("SalarioIntegral", boolStr(n.Trabajador.SalarioIntegral))
	trab.CreateAttr("TipoContrato", n.Trabajador.TipoContrato)
	trab.CreateAttr("Sueldo", domain.FormatCents(n.Trabajador.SueldoCents))
	trab.CreateAttr("CodigoTrabajador", n.Trabajador.CodigoTrabajador)

	pago := parent.CreateElement("Pago")
	pago.CreateAttr("Forma", n.Pago.Forma)
	pago.CreateAttr("Metodo", n.Pago.Metodo)
	optionalAttr(pago, "Banco", n.Pago.Banco)
	optionalAttr(pago, "TipoCuenta", n.Pago.TipoCuenta)
	optionalAttr(pago, "NumeroCuenta", n.Pago.NumeroCuenta)

	fechas := parent.CreateElement("FechasPagos")
	for _, f := range n.FechasPago {
		fechas.CreateElement("FechaPago").SetText(f)
	}

	writeDevengados(parent.CreateElement("Devengados"), n.Devengados)
	writeDeducciones(parent.CreateElement("Deducciones"), n.Deducciones)

	parent.CreateElement("Redondeo").SetText(domain.FormatCents(n.RedondeoCents))
	parent.CreateElement("DevengadosTotal").SetText(domain.FormatCents(n.DevengadosTotalCents))
	parent.CreateElement("DeduccionesTotal").SetText(domain.FormatCents(n.DeduccionesTotalCents))
	parent.CreateElement("ComprobanteTotal").SetText(domain.FormatCents(n.ComprobanteTotalCents))
	return nil
}

func writeDevengados(dev *etree.Element, d Devengados) {
	basico := dev.CreateElement("Basico")
	basico.CreateAttr("DiasTrabajados", strconv.Itoa(d.Basico.DiasTrabajados))
	basico.CreateAttr("SueldoTrabajado", domain.FormatCents(d.Basico.SueldoTrabajadoCents))

	if t := d.Transporte; t != nil {
		tr := dev.CreateElement("Transporte")
		// Every attribute is optional and a zero is rejected (NIE071-NIE073).
		amountAttr(tr, "AuxilioTransporte", t.AuxilioTransporteCents)
		amountAttr(tr, "ViaticoManuAlojS", t.ViaticoManuAlojSCents)
		amountAttr(tr, "ViaticoManuAlojNS", t.ViaticoManuAlojNSCents)
	}
	for _, h := range []struct {
		group, item string
		hours       []Hora
	}{
		{"HEDs", "HED", d.HEDs}, {"HENs", "HEN", d.HENs}, {"HRNs", "HRN", d.HRNs}, {"HEDDFs", "HEDDF", d.HEDDFs},
		{"HRDDFs", "HRDDF", d.HRDDFs}, {"HENDFs", "HENDF", d.HENDFs}, {"HRNDFs", "HRNDF", d.HRNDFs},
	} {
		if len(h.hours) == 0 {
			continue
		}
		group := dev.CreateElement(h.group)
		for _, x := range h.hours {
			el := group.CreateElement(h.item)
			optionalAttr(el, "HoraInicio", x.HoraInicio)
			optionalAttr(el, "HoraFin", x.HoraFin)
			el.CreateAttr("Cantidad", x.Cantidad.String())
			el.CreateAttr("Porcentaje", pct(x.Porcentaje))
			el.CreateAttr("Pago", domain.FormatCents(x.PagoCents))
		}
	}
	if v := d.Vacaciones; v != nil && (len(v.Comunes) > 0 || len(v.Compensadas) > 0) {
		vac := dev.CreateElement("Vacaciones")
		for _, a := range v.Comunes {
			absence(vac.CreateElement("VacacionesComunes"), a, true)
		}
		for _, a := range v.Compensadas {
			a.FechaInicio, a.FechaFin = "", ""
			absence(vac.CreateElement("VacacionesCompensadas"), a, true)
		}
	}
	if p := d.Primas; p != nil {
		el := dev.CreateElement("Primas")
		el.CreateAttr("Cantidad", strconv.Itoa(p.Cantidad))
		el.CreateAttr("Pago", domain.FormatCents(p.PagoCents))
		amountAttr(el, "PagoNS", p.PagoNSCents)
	}
	if c := d.Cesantias; c != nil {
		el := dev.CreateElement("Cesantias")
		el.CreateAttr("Pago", domain.FormatCents(c.PagoCents))
		el.CreateAttr("Porcentaje", pct(c.Porcentaje))
		el.CreateAttr("PagoIntereses", domain.FormatCents(c.PagoInteresesCents))
	}
	if len(d.Incapacidades) > 0 {
		group := dev.CreateElement("Incapacidades")
		for _, x := range d.Incapacidades {
			el := group.CreateElement("Incapacidad")
			optionalAttr(el, "FechaInicio", x.FechaInicio)
			optionalAttr(el, "FechaFin", x.FechaFin)
			el.CreateAttr("Cantidad", strconv.Itoa(x.Cantidad))
			el.CreateAttr("Tipo", x.Tipo)
			el.CreateAttr("Pago", domain.FormatCents(x.PagoCents))
		}
	}
	if l := d.Licencias; l != nil && (len(l.MP) > 0 || len(l.R) > 0 || len(l.NR) > 0) {
		group := dev.CreateElement("Licencias")
		for _, a := range l.MP {
			absence(group.CreateElement("LicenciaMP"), a, true)
		}
		for _, a := range l.R {
			absence(group.CreateElement("LicenciaR"), a, true)
		}
		for _, a := range l.NR {
			absence(group.CreateElement("LicenciaNR"), a, false)
		}
	}
	pairs(dev, "Bonificaciones", "Bonificacion", "BonificacionS", "BonificacionNS", d.Bonificaciones)
	pairs(dev, "Auxilios", "Auxilio", "AuxilioS", "AuxilioNS", d.Auxilios)
	if len(d.HuelgasLegales) > 0 {
		group := dev.CreateElement("HuelgasLegales")
		for _, h := range d.HuelgasLegales {
			el := group.CreateElement("HuelgaLegal")
			optionalAttr(el, "FechaInicio", h.FechaInicio)
			optionalAttr(el, "FechaFin", h.FechaFin)
			el.CreateAttr("Cantidad", strconv.Itoa(h.Cantidad))
		}
	}
	if len(d.OtrosConceptos) > 0 {
		group := dev.CreateElement("OtrosConceptos")
		for _, o := range d.OtrosConceptos {
			el := group.CreateElement("OtroConcepto")
			el.CreateAttr("DescripcionConcepto", o.Descripcion)
			amountAttr(el, "ConceptoS", o.SCents)
			amountAttr(el, "ConceptoNS", o.NSCents)
		}
	}
	if len(d.Compensaciones) > 0 {
		group := dev.CreateElement("Compensaciones")
		for _, c := range d.Compensaciones {
			el := group.CreateElement("Compensacion")
			el.CreateAttr("CompensacionO", domain.FormatCents(c.OCents))
			el.CreateAttr("CompensacionE", domain.FormatCents(c.ECents))
		}
	}
	if len(d.BonoEPCTVs) > 0 {
		group := dev.CreateElement("BonoEPCTVs")
		for _, b := range d.BonoEPCTVs {
			el := group.CreateElement("BonoEPCTV")
			amountAttr(el, "PagoS", b.PagoSCents)
			amountAttr(el, "PagoNS", b.PagoNSCents)
			amountAttr(el, "PagoAlimentacionS", b.PagoAlimentacionSCents)
			amountAttr(el, "PagoAlimentacionNS", b.PagoAlimentacionNSCents)
		}
	}
	amounts(dev, "Comisiones", "Comision", d.ComisionesCents)
	amounts(dev, "PagosTerceros", "PagoTercero", d.PagosTercerosCents)
	amounts(dev, "Anticipos", "Anticipo", d.AnticiposCents)
	amount(dev, "Dotacion", d.DotacionCents)
	amount(dev, "ApoyoSost", d.ApoyoSostCents)
	amount(dev, "Teletrabajo", d.TeletrabajoCents)
	amount(dev, "BonifRetiro", d.BonifRetiroCents)
	amount(dev, "Indemnizacion", d.IndemnizacionCents)
	amount(dev, "Reintegro", d.ReintegroCents)
}

func writeDeducciones(ded *etree.Element, d Deducciones) {
	for _, x := range []struct {
		name string
		v    *DeduccionPct
	}{{"Salud", d.Salud}, {"FondoPension", d.FondoPension}} {
		v := x.v
		if v == nil {
			v = &DeduccionPct{}
		}
		el := ded.CreateElement(x.name)
		el.CreateAttr("Porcentaje", pct(v.Porcentaje))
		el.CreateAttr("Deduccion", domain.FormatCents(v.DeduccionCents))
	}
	if fsp := d.FondoSP; fsp != nil {
		el := ded.CreateElement("FondoSP")
		el.CreateAttr("Porcentaje", pct(fsp.Porcentaje))
		el.CreateAttr("DeduccionSP", domain.FormatCents(fsp.DeduccionSPCents))
		el.CreateAttr("PorcentajeSub", pct(fsp.PorcentajeSub))
		el.CreateAttr("DeduccionSub", domain.FormatCents(fsp.DeduccionSubCents))
	}
	if len(d.Sindicatos) > 0 {
		group := ded.CreateElement("Sindicatos")
		for _, s := range d.Sindicatos {
			el := group.CreateElement("Sindicato")
			el.CreateAttr("Porcentaje", pct(s.Porcentaje))
			el.CreateAttr("Deduccion", domain.FormatCents(s.DeduccionCents))
		}
	}
	if len(d.Sanciones) > 0 {
		group := ded.CreateElement("Sanciones")
		for _, s := range d.Sanciones {
			el := group.CreateElement("Sancion")
			el.CreateAttr("SancionPublic", domain.FormatCents(s.PublicCents))
			el.CreateAttr("SancionPriv", domain.FormatCents(s.PrivCents))
		}
	}
	if len(d.Libranzas) > 0 {
		group := ded.CreateElement("Libranzas")
		for _, l := range d.Libranzas {
			el := group.CreateElement("Libranza")
			el.CreateAttr("Descripcion", l.Descripcion)
			el.CreateAttr("Deduccion", domain.FormatCents(l.DeduccionCents))
		}
	}
	amounts(ded, "PagosTerceros", "PagoTercero", d.PagosTercerosCents)
	amounts(ded, "Anticipos", "Anticipo", d.AnticiposCents)
	amounts(ded, "OtrasDeducciones", "OtraDeduccion", d.OtrasDeduccionesCents)
	amount(ded, "PensionVoluntaria", d.PensionVoluntariaCents)
	amount(ded, "RetencionFuente", d.RetencionFuenteCents)
	amount(ded, "AFC", d.AFCCents)
	amount(ded, "Cooperativa", d.CooperativaCents)
	amount(ded, "EmbargoFiscal", d.EmbargoFiscalCents)
	amount(ded, "PlanComplementarios", d.PlanComplementariosCents)
	amount(ded, "Educacion", d.EducacionCents)
	amount(ded, "Reintegro", d.ReintegroCents)
	amount(ded, "Deuda", d.DeudaCents)
}

// absence writes a span of days: its optional dates, its days and, when paid, its pay.
func absence(el *etree.Element, a Ausencia, paid bool) {
	optionalAttr(el, "FechaInicio", a.FechaInicio)
	optionalAttr(el, "FechaFin", a.FechaFin)
	el.CreateAttr("Cantidad", strconv.Itoa(a.Cantidad))
	if paid {
		el.CreateAttr("Pago", domain.FormatCents(a.PagoCents))
	}
}

func pairs(parent *etree.Element, group, item, s, ns string, list []ParSalarial) {
	if len(list) == 0 {
		return
	}
	g := parent.CreateElement(group)
	for _, p := range list {
		el := g.CreateElement(item)
		amountAttr(el, s, p.SCents)
		amountAttr(el, ns, p.NSCents)
	}
}

func amounts(parent *etree.Element, group, item string, list []int64) {
	if len(list) == 0 {
		return
	}
	g := parent.CreateElement(group)
	for _, c := range list {
		g.CreateElement(item).SetText(domain.FormatCents(c))
	}
}

// amount writes an optional element with an amount, only when it is not zero.
func amount(parent *etree.Element, name string, cents int64) {
	if cents != 0 {
		parent.CreateElement(name).SetText(domain.FormatCents(cents))
	}
}

// amountAttr writes an optional attribute with an amount, only when it is not zero.
func amountAttr(el *etree.Element, name string, cents int64) {
	if cents != 0 {
		el.CreateAttr(name, domain.FormatCents(cents))
	}
}

func optionalAttr(el *etree.Element, name, value string) {
	if value != "" {
		el.CreateAttr(name, value)
	}
}

func pct(v decimal.Decimal) string { return domain.FormatFixed(v, 2) }

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
