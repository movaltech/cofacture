// Copyright (c) 2026 Diego Montoya
// SPDX-License-Identifier: AGPL-3.0

package payroll

import (
	"errors"
	"strings"
	"testing"

	"github.com/movaltech/decimal"
)

// validNomina returns a minimal but complete Nomina for a normal ("102") payroll — enough to
// get through Build() without hitting an unrelated validation error, so each test below only
// needs to override the fields it actually cares about.
func validNomina() Nomina {
	return Nomina{
		Consecutivo:            "1",
		Prefijo:                "NE",
		Numero:                 "NE1",
		TipoXML:                "102",
		Ambiente:               "2",
		FechaGen:               "2024-01-31",
		HoraGen:                "09:00:00-05:00",
		FechaIngreso:           "2020-01-01",
		FechaLiquidacionInicio: "2024-01-01",
		FechaLiquidacionFin:    "2024-01-31",
		TiempoLaborado:         31,
		Pais:                   "CO",
		DepartamentoEstado:     "11",
		MunicipioCiudad:        "001",
		Idioma:                 "es",
		PeriodoNomina:          4,
		TipoMoneda:             "COP",
		TRM:                    "1.00",
		SoftwareID:             "12345678-1234-1234-1234-123456789012",
		ProveedorNIT:           "700085371",
		ProveedorDV:            "1",
		ProveedorRazonSocial:   "Proveedor SAS",
		FechasPago:             []string{"2024-01-31"},
		Empleador: Empleador{
			RazonSocial:  "Empleador SAS",
			NIT:          "800199436",
			DV:           "1",
			Pais:         "CO",
			Departamento: "11",
			Municipio:    "001",
			Direccion:    "Calle 1 # 2-3",
		},
		Trabajador: Trabajador{
			TipoTrabajador:    "01",
			SubTipoTrabajador: "00",
			TipoDocumento:     "13",
			NumeroDocumento:   "123456789",
			PrimerApellido:    "Perez",
			PrimerNombre:      "Juan",
			LugarPais:         "CO",
			LugarDepartamento: "11",
			LugarMunicipio:    "001",
			LugarDireccion:    "Calle 1 # 2-3",
			TipoContrato:      "1",
			SueldoCents:       350_000_000,
			CodigoTrabajador:  "1",
		},
		Pago: Pago{
			Forma:        "1",
			Metodo:       "42",
			Banco:        "Banco de Prueba",
			TipoCuenta:   "AHORRO",
			NumeroCuenta: "123456789",
		},
		Devengados: Devengados{
			Basico: Basico{DiasTrabajados: 31, SueldoTrabajadoCents: 350_000_000},
		},
		DevengadosTotalCents:  350_000_000,
		DeduccionesTotalCents: 0,
		ComprobanteTotalCents: 350_000_000,
	}
}

// TestBuild_NormalPayroll_NovedadIsFalse confirms a regular "102" NominaIndividual serializes
// Novedad="false" with an empty CUNENov, and does not require CUNENovedad to be set.
func TestBuild_NormalPayroll_NovedadIsFalse(t *testing.T) {
	n := validNomina() // TipoXML "102", CUNENovedad left empty

	doc, err := Build(n, "cune-placeholder", "sc-placeholder", "https://example.test/qr")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	novedad := doc.FindElement("//Novedad")
	if novedad == nil {
		t.Fatal("Novedad element not found in the built document")
	}
	if got := novedad.Text(); got != "false" {
		t.Errorf("Novedad text = %q, want %q", got, "false")
	}
	if got := novedad.SelectAttrValue("CUNENov", "MISSING"); got != "" {
		t.Errorf("CUNENov = %q, want empty", got)
	}
}

// TestBuild_EmptyNamesLeftOut confirms the name attributes nobody filled are not written: DIAN
// rejects one present but empty (NIE049, NIE206 to NIE213). A company carries RazonSocial
// alone, a natural person their names alone, and an employee without other names no OtrosNombres.
func TestBuild_EmptyNamesLeftOut(t *testing.T) {
	n := validNomina()
	n.Empleador = Empleador{PrimerApellido: "Montoya", SegundoApellido: "Vallejo", PrimerNombre: "Diego",
		NIT: "6382356", DV: "7", Pais: "CO", Departamento: "76", Municipio: "76520", Direccion: "Calle 13"}

	doc, err := Build(n, "cune-placeholder", "sc-placeholder", "https://example.test/qr")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, c := range []struct {
		path    string
		present []string
		absent  []string
	}{
		{"//ProveedorXML", []string{"RazonSocial"}, []string{"PrimerApellido", "SegundoApellido", "PrimerNombre", "OtrosNombres"}},
		{"//Empleador", []string{"PrimerApellido", "SegundoApellido", "PrimerNombre"}, []string{"RazonSocial", "OtrosNombres"}},
		{"//Trabajador", []string{"PrimerApellido", "PrimerNombre"}, []string{"OtrosNombres"}},
	} {
		el := doc.FindElement(c.path)
		if el == nil {
			t.Fatalf("%s not found", c.path)
		}
		for _, a := range c.present {
			if el.SelectAttr(a) == nil {
				t.Errorf("%s: %s missing", c.path, a)
			}
		}
		for _, a := range c.absent {
			if at := el.SelectAttr(a); at != nil {
				t.Errorf("%s: %s=%q written though empty", c.path, a, at.Value)
			}
		}
	}
}

// TestBuild_RetireDateOnlyWhenRetired confirms FechaRetiro is written only for an employee who
// left: until 2.12.2 an active one carried "9999-12-31".
func TestBuild_RetireDateOnlyWhenRetired(t *testing.T) {
	n := validNomina()
	doc, err := Build(n, "cune-placeholder", "sc-placeholder", "https://example.test/qr")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if at := doc.FindElement("//Periodo").SelectAttr("FechaRetiro"); at != nil {
		t.Errorf("FechaRetiro = %q for an active employee", at.Value)
	}
	n.FechaRetiro = "2024-01-20"
	if doc, err = Build(n, "cune-placeholder", "sc-placeholder", "https://example.test/qr"); err != nil {
		t.Fatalf("Build: %v", err)
	}
	if got := doc.FindElement("//Periodo").SelectAttrValue("FechaRetiro", ""); got != "2024-01-20" {
		t.Errorf("FechaRetiro = %q, want 2024-01-20", got)
	}
}

// TestBuild_RejectsAdjustmentType confirms Build only builds a NominaIndividual: a Nota de
// Ajuste ("103") is a NominaIndividualDeAjuste, built with BuildReplace or BuildDelete. Until
// 2.12.0 Build wrote it as a NominaIndividual with Novedad="true" and a "104" type, neither of
// which the annex has.
func TestBuild_RejectsAdjustmentType(t *testing.T) {
	for _, tipoXML := range []string{"103", "104"} {
		n := validNomina()
		n.TipoXML = tipoXML
		if _, err := Build(n, "cune", "sc", "qr"); !errors.Is(err, ErrAdjustmentType) {
			t.Errorf("TipoXML %q: err = %v, want ErrAdjustmentType", tipoXML, err)
		}
	}
}

// TestBuild_Novedad confirms a contractual news carries the CUNE it is about, and that a normal
// payroll writes Novedad "false".
func TestBuild_Novedad(t *testing.T) {
	n := validNomina()
	doc, err := Build(n, "cune", "sc", "qr")
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.FindElement("//Novedad").Text(); got != "false" {
		t.Errorf("Novedad = %q, want false", got)
	}
	n.Novedad = true
	if _, err := Build(n, "cune", "sc", "qr"); err == nil {
		t.Error("a Novedad without CUNENovedad was built")
	}
	n.CUNENovedad = "abc"
	doc, err = Build(n, "cune", "sc", "qr")
	if err != nil {
		t.Fatal(err)
	}
	if el := doc.FindElement("//Novedad"); el.Text() != "true" || el.SelectAttrValue("CUNENov", "") != "abc" {
		t.Errorf("Novedad = %q, CUNENov = %q", el.Text(), el.SelectAttrValue("CUNENov", ""))
	}
}

// TestBuild_Earnings confirms the earnings and deductions the platform settles are written in
// the order of the XSD, and that zero optional amounts are left out.
func TestBuild_Earnings(t *testing.T) {
	n := validNomina()
	n.Devengados.Transporte = &Transporte{AuxilioTransporteCents: 12_454_800}
	n.Devengados.HEDs = []Hora{{Cantidad: decimal.MustParse("4"), Porcentaje: decimal.MustParse("25"), PagoCents: 4_761_900}}
	n.Devengados.HRDDFs = []Hora{{HoraInicio: "2026-11-08T08:00:00", HoraFin: "2026-11-08T16:00:00", Cantidad: decimal.MustParse("8"), Porcentaje: decimal.MustParse("75"), PagoCents: 7_200_000}}
	n.Devengados.Vacaciones = &Vacaciones{Comunes: []Ausencia{{FechaInicio: "2026-11-20", FechaFin: "2026-11-30", Cantidad: 10, PagoCents: 66_666_700}}}
	n.Devengados.Incapacidades = []Incapacidad{{Ausencia: Ausencia{FechaInicio: "2026-11-14", FechaFin: "2026-11-17", Cantidad: 4, PagoCents: 23_345_400}, Tipo: "1"}}
	n.Devengados.Licencias = &Licencias{NR: []Ausencia{{Cantidad: 2, PagoCents: 999}}}
	n.Devengados.Bonificaciones = []ParSalarial{{NSCents: 20_000_000}}
	n.Devengados.OtrosConceptos = []OtroConcepto{{Descripcion: "Retroactivo", SCents: 5_000_000}}
	n.Deducciones.Libranzas = []Libranza{{Descripcion: "Préstamo", DeduccionCents: 15_000_000}}
	n.Deducciones.OtrasDeduccionesCents = []int64{1_000_000}
	n.Deducciones.RetencionFuenteCents = 245_500_000

	doc, err := Build(n, "cune", "sc", "qr")
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, el := range doc.FindElement("//Devengados").ChildElements() {
		order = append(order, el.Tag)
	}
	if got := strings.Join(order, " "); got != "Basico Transporte HEDs HRDDFs Vacaciones Incapacidades Licencias Bonificaciones OtrosConceptos" {
		t.Errorf("Devengados order = %s", got)
	}
	order = nil
	for _, el := range doc.FindElement("//Deducciones").ChildElements() {
		order = append(order, el.Tag)
	}
	if got := strings.Join(order, " "); got != "Salud FondoPension Libranzas OtrasDeducciones RetencionFuente" {
		t.Errorf("Deducciones order = %s", got)
	}
	checks := map[string]string{
		"//HED/@Porcentaje":                      "25.00",
		"//HED/@Pago":                            "47619.00",
		"//HRDDF/@HoraInicio":                    "2026-11-08T08:00:00",
		"//VacacionesComunes/@Cantidad":          "10",
		"//Incapacidad/@Tipo":                    "1",
		"//Bonificacion/@BonificacionNS":         "200000.00",
		"//OtroConcepto/@DescripcionConcepto":    "Retroactivo",
		"//Libranza/@Deduccion":                  "150000.00",
		"//Deducciones/FondoPension/@Porcentaje": "0.00",
	}
	for path, want := range checks {
		el := doc.FindElement(path[:strings.LastIndex(path, "/@")])
		if el == nil {
			t.Fatalf("%s: element not found", path)
		}
		if got := el.SelectAttrValue(path[strings.LastIndex(path, "@")+1:], "MISSING"); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if doc.FindElement("//HED").SelectAttr("HoraInicio") != nil {
		t.Error("an empty HoraInicio was written")
	}
	if doc.FindElement("//LicenciaNR").SelectAttr("Pago") != nil {
		t.Error("an unpaid leave carries a Pago")
	}
	if doc.FindElement("//Bonificacion").SelectAttr("BonificacionS") != nil {
		t.Error("a zero BonificacionS was written")
	}
	if got := doc.FindElement("//RetencionFuente").Text(); got != "2455000.00" {
		t.Errorf("RetencionFuente = %q", got)
	}
}

// TestBuildReplace confirms a replacing Nota de Ajuste is a NominaIndividualDeAjuste with
// TipoNota 1, its predecessor first and the whole document under Reemplazar.
func TestBuildReplace(t *testing.T) {
	n := validNomina()
	pred := Predecesor{Numero: "NE1", CUNE: "abc", FechaGen: "2024-01-31"}
	if _, err := BuildReplace(n, Predecesor{}, "cune", "sc", "qr"); err == nil {
		t.Error("a replacement without predecessor was built")
	}
	doc, err := BuildReplace(n, pred, "cune", "sc", "qr")
	if err != nil {
		t.Fatal(err)
	}
	root := doc.Root()
	if root.Tag != "NominaIndividualDeAjuste" || root.SelectAttrValue("xmlns", "") != nsAjuste {
		t.Fatalf("root = %s %s", root.Tag, root.SelectAttrValue("xmlns", ""))
	}
	if got := doc.FindElement("//TipoNota").Text(); got != "1" {
		t.Errorf("TipoNota = %q", got)
	}
	r := doc.FindElement("//Reemplazar")
	if first := r.ChildElements()[0]; first.Tag != "ReemplazandoPredecesor" || first.SelectAttrValue("CUNEPred", "") != "abc" {
		t.Errorf("first child = %s", first.Tag)
	}
	info := r.FindElement("InformacionGeneral")
	if info.SelectAttrValue("TipoXML", "") != "103" || info.SelectAttrValue("Version", "") != VersionAjuste {
		t.Errorf("InformacionGeneral = %s, %s", info.SelectAttrValue("TipoXML", ""), info.SelectAttrValue("Version", ""))
	}
	if doc.FindElement("//Novedad") != nil {
		t.Error("a Nota de Ajuste carries Novedad")
	}
}

// TestBuildDelete confirms a deleting Nota de Ajuste carries only what the annex asks: no
// employee, no amounts, and an InformacionGeneral without the period's attributes.
func TestBuildDelete(t *testing.T) {
	e := Eliminacion{Consecutivo: "2", Prefijo: "NA", Numero: "NA2", Ambiente: "2", FechaGen: "2024-02-05", HoraGen: "10:00:00-05:00",
		Pais: "CO", DepartamentoEstado: "11", MunicipioCiudad: "11001", Idioma: "es", SoftwareID: "sw", ProveedorNIT: "700085371", ProveedorDV: "1",
		ProveedorRazonSocial: "Proveedor SAS", Empleador: validNomina().Empleador}
	doc, err := BuildDelete(e, Predecesor{Numero: "NE1", CUNE: "abc", FechaGen: "2024-01-31"}, "cune", "sc", "qr")
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.FindElement("//TipoNota").Text(); got != "2" {
		t.Errorf("TipoNota = %q", got)
	}
	var order []string
	for _, el := range doc.FindElement("//Eliminar").ChildElements() {
		order = append(order, el.Tag)
	}
	if got := strings.Join(order, " "); got != "EliminandoPredecesor NumeroSecuenciaXML LugarGeneracionXML ProveedorXML CodigoQR InformacionGeneral Empleador" {
		t.Errorf("Eliminar = %s", got)
	}
	info := doc.FindElement("//InformacionGeneral")
	if info.SelectAttr("PeriodoNomina") != nil || info.SelectAttrValue("TipoXML", "") != "103" {
		t.Error("InformacionGeneral of a deletion carries the period's attributes or a wrong type")
	}
	if doc.FindElement("//NumeroSecuenciaXML").SelectAttr("CodigoTrabajador") != nil {
		t.Error("a deletion carries CodigoTrabajador")
	}
}

// TestBuild_DeductionPercentages confirms deduction percentages are rendered exactly with 2
// decimals from decimal.Decimal values.
func TestBuild_DeductionPercentages(t *testing.T) {
	n := validNomina()
	n.Deducciones.Salud = &DeduccionPct{Porcentaje: decimal.MustParse("4"), DeduccionCents: 5_200_000}
	n.Deducciones.FondoSP = &FondoSP{
		Porcentaje: decimal.MustParse("0.5"), DeduccionSPCents: 650_000,
		PorcentajeSub: decimal.MustParse("0.5"), DeduccionSubCents: 650_000,
	}

	doc, err := Build(n, "cune-placeholder", "sc-placeholder", "https://example.test/qr")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	checks := map[string]string{
		"//Deducciones/Salud/@Porcentaje":      "4.00",
		"//Deducciones/FondoSP/@Porcentaje":    "0.50",
		"//Deducciones/FondoSP/@PorcentajeSub": "0.50",
	}
	for path, want := range checks {
		el := doc.FindElement(path[:strings.LastIndex(path, "/@")])
		if el == nil {
			t.Fatalf("%s: element not found", path)
		}
		if got := el.SelectAttrValue(path[strings.LastIndex(path, "@")+1:], ""); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
}
