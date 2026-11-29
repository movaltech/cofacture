// Copyright (c) 2026 Diego Montoya
// SPDX-License-Identifier: AGPL-3.0

package payroll

import (
	"strings"

	"github.com/movaltech/cofacture/v2/domain"
	"github.com/movaltech/cofacture/v2/qr"
)

// QRData is what the printed QR of a payroll document shows (section 13.1 of the annex).
type QRData struct {
	Ambiente string // "1" production, "2" habilitación
	Numero   string // NumeroSecuenciaXML/@Numero
	FechaGen string
	HoraGen  string // with its offset, "10:53:10-05:00"
	// TipoNota is "1" (replace) or "2" (delete) on a Nota de Ajuste; empty on a NominaIndividual.
	TipoNota string
	NIT      string // the employer's, without check digit
	// DocEmp is the employee's document; a deleting note shows "0" and zero amounts, which
	// QRText writes when TipoNota is "2".
	DocEmp                                        string
	DevengadosCents, DeduccionesCents, TotalCents int64
	CUNE                                          string
}

// QRText builds the text of the QR printed on the graphic representation of a payroll document
// (a payslip), as section 13.1 of the annex defines it:
//
//	NumNIE: <Numero>
//	FecNIE: <FechaGen>
//	HorNIE: <HoraGen>
//	TipoNota: <1 or 2, only on a Nota de Ajuste>
//	NitNIE: <employer's NIT>
//	DocEmp: <employee's document>
//	ValDev: <DevengadosTotal>
//	ValDed: <DeduccionesTotal>
//	ValTol: <ComprobanteTotal>
//	CUNE: <cune>
//	QRCode: <search URL>
//
// What goes in CodigoQR is the search URL alone (qr.URL).
func QRText(d QRData) string {
	if d.TipoNota == NotaEliminar {
		d.DocEmp, d.DevengadosCents, d.DeduccionesCents, d.TotalCents = "0", 0, 0, 0
	}
	fields := [][2]string{{"NumNIE", d.Numero}, {"FecNIE", d.FechaGen}, {"HorNIE", d.HoraGen}}
	if d.TipoNota != "" {
		fields = append(fields, [2]string{"TipoNota", d.TipoNota})
	}
	fields = append(fields,
		[2]string{"NitNIE", d.NIT}, [2]string{"DocEmp", d.DocEmp},
		[2]string{"ValDev", domain.FormatCents(d.DevengadosCents)}, [2]string{"ValDed", domain.FormatCents(d.DeduccionesCents)},
		[2]string{"ValTol", domain.FormatCents(d.TotalCents)}, [2]string{"CUNE", d.CUNE})
	var b strings.Builder
	for _, f := range fields {
		b.WriteString(f[0] + ": " + f[1] + "\n")
	}
	b.WriteString("QRCode: " + qr.URL(d.Ambiente, d.CUNE))
	return b.String()
}
