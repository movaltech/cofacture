// Copyright (c) 2026 Diego Montoya
// SPDX-License-Identifier: AGPL-3.0

// Package payroll builds the Documento Soporte de Pago de Nómina Electrónica (NominaIndividual,
// TipoXML "102") and its Nota de Ajuste (NominaIndividualDeAjuste, TipoXML "103"), replacing
// (Reemplazar) or deleting (Eliminar) an earlier one, and computes their CUNE (Resolución 000013
// de 2021, Anexo Técnico V1.0, XSD 1.0.6).
//
// The documents are signed like an invoice (builder.SignaturePlaceholder + signer.Sign) and
// sent with soap.Client.SendNominaSync (SendNominaSyncTestSet in habilitación). Their XML is not
// UBL 2.1, so the package has its own builder.
//
// Field names below intentionally mirror DIAN's own Spanish XML attribute names
// (NominaIndividualElectronicaXSD.xsd) so the mapping between this struct and the wire format
// stays obvious — only the doc comments are in English.
package payroll

import "github.com/movaltech/decimal"

// Nomina gathers all the data needed to generate, sign and send a NominaIndividual or
// NominaIndividualDeAjuste.
type Nomina struct {
	// Sequence and type.
	Consecutivo string // e.g. "1"
	Prefijo     string // e.g. "NE"
	Numero      string // full number = Prefijo + Consecutivo

	// TipoXML is "102" (table 5.5.7); Build sets it when empty. A Nota de Ajuste is "103" and is
	// built with BuildReplace or BuildDelete, which set it.
	TipoXML string

	// Novedad marks a contractual news reported within the period (Novedad, section 11 of the
	// annex), with CUNENovedad the CUNE of the document it is about. Most documents leave both
	// empty: the element then goes with "false".
	Novedad     bool
	CUNENovedad string

	// DIAN environment: "1" production, "2" certification/testing.
	Ambiente string

	// Period and document-generation dates/times.
	FechaGen               string // "2024-01-31"
	HoraGen                string // "09:00:00-05:00"
	FechaIngreso           string // "2020-01-01"
	FechaRetiro            string // "" empty = not applicable
	FechaLiquidacionInicio string // "2024-01-01"
	FechaLiquidacionFin    string // "2024-01-31"
	TiempoLaborado         int    // days worked in the period

	// Place of generation.
	Pais               string // "CO"
	DepartamentoEstado string // DIAN code, e.g. "11"
	MunicipioCiudad    string // DIAN code, e.g. "001"
	Idioma             string // ISO 639-1, e.g. "es"

	// Document metadata.
	PeriodoNomina int    // table 5.5.1: 1 weekly, 2 ten-day, 3 fourteen-day, 4 fortnightly, 5 monthly, 6 other
	TipoMoneda    string // "COP"
	TRM           string // "1.00" (exchange rate; "1.00" for COP→COP)
	Notas         string // optional free text

	// Own software / Technology Provider (PT).
	SoftwareID string // UUID registered with DIAN
	PIN        string // numeric software PIN

	// XML provider (who generates the document — company or PT).
	// For natural persons use PrimerApellido/PrimerNombre; for companies use RazonSocial.
	ProveedorNIT         string
	ProveedorDV          string
	ProveedorRazonSocial string
	ProveedorApellido1   string
	ProveedorApellido2   string
	ProveedorNombre1     string
	ProveedorNombre2     string // OtrosNombres

	// Payroll payment dates.
	FechasPago []string // []"2024-01-31"

	Empleador   Empleador
	Trabajador  Trabajador
	Pago        Pago
	Devengados  Devengados
	Deducciones Deducciones

	// Totals (if zero, they are computed from Devengados/Deducciones in Build).
	RedondeoCents         int64
	DevengadosTotalCents  int64
	DeduccionesTotalCents int64
	ComprobanteTotalCents int64
}

// Empleador identifies the company or person paying the payroll.
// For natural persons use PrimerApellido/PrimerNombre/etc.; for companies use RazonSocial.
type Empleador struct {
	RazonSocial     string
	PrimerApellido  string
	SegundoApellido string
	PrimerNombre    string
	OtrosNombres    string
	NIT             string
	DV              string
	Pais            string // "CO"
	Departamento    string // DIAN code
	Municipio       string // DIAN code
	Direccion       string
}

// Trabajador identifies the employee.
type Trabajador struct {
	TipoTrabajador    string // "01" employee, etc.
	SubTipoTrabajador string // "00" not applicable, "01" dependent, etc.
	AltoRiesgoPension bool
	TipoDocumento     string // "13" national ID, "31" NIT, etc.
	NumeroDocumento   string
	PrimerApellido    string
	SegundoApellido   string
	PrimerNombre      string
	OtrosNombres      string
	LugarPais         string // "CO"
	LugarDepartamento string // DIAN code
	LugarMunicipio    string // DIAN code
	LugarDireccion    string
	SalarioIntegral   bool
	TipoContrato      string // table 5.5.2: "1" fixed term, "2" indefinite, "3" work or task, "4" apprenticeship, "5" internship
	SueldoCents       int64  // base monthly salary
	CodigoTrabajador  string // internal employee code
}

// Pago describes the payroll's payment method to the worker.
type Pago struct {
	Forma        string // "1" cash, "2" credit
	Metodo       string // "10" cash, "42" bank transfer, etc.
	Banco        string
	TipoCuenta   string // "AHORRO" (savings), "CORRIENTE" (checking)
	NumeroCuenta string
}

// Devengados groups the worker's earnings for the period, in the order of the XSD. A nil
// pointer, an empty list or a zero amount leaves its element out.
type Devengados struct {
	Basico     Basico
	Transporte *Transporte // nil = not applicable

	// Overtime and surcharges by kind (table 5.5.5): HED extra by day, HEN extra by night, HRN
	// night surcharge, HEDDF/HRDDF/HENDF/HRNDF the same on Sundays and holidays.
	HEDs, HENs, HRNs, HEDDFs, HRDDFs, HENDFs, HRNDFs []Hora

	Vacaciones    *Vacaciones
	Primas        *Primas
	Cesantias     *Cesantias
	Incapacidades []Incapacidad
	Licencias     *Licencias

	Bonificaciones []ParSalarial // BonificacionS / BonificacionNS
	Auxilios       []ParSalarial // AuxilioS / AuxilioNS
	HuelgasLegales []Periodo
	OtrosConceptos []OtroConcepto
	Compensaciones []Compensacion
	BonoEPCTVs     []BonoEPCTV

	ComisionesCents    []int64
	PagosTercerosCents []int64
	AnticiposCents     []int64

	DotacionCents      int64
	ApoyoSostCents     int64 // apprentices' support
	TeletrabajoCents   int64
	BonifRetiroCents   int64
	IndemnizacionCents int64
	ReintegroCents     int64
}

// Hora is a number of overtime or surcharge hours of one kind: Porcentaje is the one of table
// 5.5.5 (rule NIE077), PagoCents what was paid. HoraInicio and HoraFin ("2021-01-05T18:00:00")
// are optional.
type Hora struct {
	HoraInicio, HoraFin string
	Cantidad            decimal.Decimal
	Porcentaje          decimal.Decimal
	PagoCents           int64
}

// Vacaciones are the vacations enjoyed (Comunes, with their dates) and paid in money
// (Compensadas, whose dates are ignored).
type Vacaciones struct {
	Comunes     []Ausencia
	Compensadas []Ausencia
}

// Ausencia is a span of days off with its pay: a vacation, an incapacity, a leave. The dates
// are optional; Cantidad is the number of days.
type Ausencia struct {
	FechaInicio, FechaFin string
	Cantidad              int
	PagoCents             int64
}

// Primas is the service bonus paid in the period: Cantidad days, Pago the salary part, PagoNS
// the non-salary one.
type Primas struct {
	Cantidad    int
	PagoCents   int64
	PagoNSCents int64
}

// Cesantias is the severance (and its interest at Porcentaje) paid in the period.
type Cesantias struct {
	PagoCents          int64
	Porcentaje         decimal.Decimal
	PagoInteresesCents int64
}

// Incapacidad is a sick leave: Tipo is table 5.5.6 (1 common, 2 occupational illness, 3 work
// accident).
type Incapacidad struct {
	Ausencia
	Tipo string
}

// Licencias are the leaves: maternity or paternity (MP), paid (R) and unpaid (NR, whose pay is
// ignored).
type Licencias struct {
	MP, R, NR []Ausencia
}

// ParSalarial is an amount split into its salary (S) and non-salary (NS) parts.
type ParSalarial struct {
	SCents, NSCents int64
}

// Periodo is a span of days without pay, such as a legal strike.
type Periodo struct {
	FechaInicio, FechaFin string
	Cantidad              int
}

// OtroConcepto is another earning with its description (retroactive pay goes here, FAQ 1 of
// the annex).
type OtroConcepto struct {
	Descripcion     string
	SCents, NSCents int64
}

// Compensacion is an ordinary (O) or extraordinary (E) compensation.
type Compensacion struct {
	OCents, ECents int64
}

// BonoEPCTV is a bonus paid in electronic vouchers, its food part apart.
type BonoEPCTV struct {
	PagoSCents, PagoNSCents                         int64
	PagoAlimentacionSCents, PagoAlimentacionNSCents int64
}

// Basico is the base salary for the period (required).
type Basico struct {
	DiasTrabajados       int
	SueldoTrabajadoCents int64
}

// Transporte covers the transportation allowance and per diems.
type Transporte struct {
	AuxilioTransporteCents int64
	ViaticoManuAlojSCents  int64 // salary-affecting
	ViaticoManuAlojNSCents int64 // non-salary-affecting
}

// Deducciones groups the worker's deductions for the period, in the order of the XSD. Salud and
// FondoPension are always written (with zeros when nil, as for a pensioner who no longer
// contributes); the rest only when set.
type Deducciones struct {
	Salud        *DeduccionPct
	FondoPension *DeduccionPct
	FondoSP      *FondoSP // only from 4 minimum wages

	Sindicatos []DeduccionPct
	Sanciones  []Sancion
	Libranzas  []Libranza

	PagosTercerosCents    []int64
	AnticiposCents        []int64
	OtrasDeduccionesCents []int64

	PensionVoluntariaCents   int64
	RetencionFuenteCents     int64
	AFCCents                 int64
	CooperativaCents         int64
	EmbargoFiscalCents       int64
	PlanComplementariosCents int64
	EducacionCents           int64
	ReintegroCents           int64
	DeudaCents               int64
}

// Sancion is a disciplinary sanction, public or private.
type Sancion struct {
	PublicCents, PrivCents int64
}

// Libranza is a payroll loan installment with its description.
type Libranza struct {
	Descripcion    string
	DeduccionCents int64
}

// DeduccionPct is a deduction defined by percentage and amount.
type DeduccionPct struct {
	Porcentaje     decimal.Decimal
	DeduccionCents int64
}

// FondoSP is the deduction for the Solidarity Pension Fund (Fondo de Solidaridad Pensional).
type FondoSP struct {
	Porcentaje        decimal.Decimal
	DeduccionSPCents  int64
	PorcentajeSub     decimal.Decimal
	DeduccionSubCents int64
}
