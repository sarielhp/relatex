package typstsource

import "testing"

// Reduced from papers6/1367: the cases brace and both bars of the norm in its
// first cell must survive as separate delimiters in the product.
func TestCasesBraceBesideNormBars(t *testing.T) {
	const norm = `<mrow><mo fence="true">‖</mo><mi>x</mi><mo fence="true">‖</mo></mrow>`
	formula := `<math><mrow><mo fence="true">{</mo><mtable><mtr><mtd>` + norm + `</mtd></mtr></mtable></mrow></math>`
	if got := (&mathWriter{}).convert(formula); got != "cases(|| x ||)" {
		t.Errorf("cases around a norm = %q", got)
	}
}
