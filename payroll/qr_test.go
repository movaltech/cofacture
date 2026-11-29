// Copyright (c) 2026 Diego Montoya
// SPDX-License-Identifier: AGPL-3.0

package payroll

import "testing"

func TestQRText(t *testing.T) {
	d := QRData{Ambiente: "2", Numero: "NE1", FechaGen: "2026-12-01", HoraGen: "09:00:00-05:00", NIT: "800199436", DocEmp: "1020304050",
		DevengadosCents: 300_000_000, DeduccionesCents: 16_000_000, TotalCents: 284_000_000, CUNE: "abc"}
	want := "NumNIE: NE1\nFecNIE: 2026-12-01\nHorNIE: 09:00:00-05:00\nNitNIE: 800199436\nDocEmp: 1020304050\n" +
		"ValDev: 3000000.00\nValDed: 160000.00\nValTol: 2840000.00\nCUNE: abc\n" +
		"QRCode: https://catalogo-vpfe-hab.dian.gov.co/document/searchqr?documentkey=abc"
	if got := QRText(d); got != want {
		t.Errorf("QRText =\n%s\nwant\n%s", got, want)
	}
	d.TipoNota = NotaEliminar
	want = "NumNIE: NE1\nFecNIE: 2026-12-01\nHorNIE: 09:00:00-05:00\nTipoNota: 2\nNitNIE: 800199436\nDocEmp: 0\n" +
		"ValDev: 0.00\nValDed: 0.00\nValTol: 0.00\nCUNE: abc\n" +
		"QRCode: https://catalogo-vpfe-hab.dian.gov.co/document/searchqr?documentkey=abc"
	if got := QRText(d); got != want {
		t.Errorf("deleting note QRText =\n%s\nwant\n%s", got, want)
	}
}
