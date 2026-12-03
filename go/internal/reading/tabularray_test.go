package reading

import (
	"testing"
)

// A tabularray table TeX set as one positioned-layout formula is declared with its source line; a formula set in
// one of its cells (no layout of its own) and a positioned formula of another environment are not (papers/0146,
// papers6/0290).
func TestDeclareTabularray(t *testing.T) {
	layout := `<math><mpadded><mrow><mpadded voffset="129.0pt"><mtext>a</mtext></mpadded></mrow></mpadded></math>`
	records := []map[string]any{
		{"kind": "math", "formula": int64(280), "mathml": layout, "source": map[string]any{"environment": "tblr", "line": int64(359)}},
		{"kind": "math", "formula": int64(214), "mathml": "<math><mo>×</mo></math>",
			"source": map[string]any{"environment": "tblr", "line": int64(359)}},
		{"kind": "math", "formula": int64(73), "mathml": layout, "source": map[string]any{"environment": "equation", "line": int64(233)}},
		{"kind": "math", "formula": int64(74), "mathml": layout},
		{"kind": "math", "formula": int64(464), "mathml": "<math><mtable><mtr><mtd><mtext>Dataset</mtext></mtd></mtr></mtable></math>",
			"source": map[string]any{"environment": "tblr", "line": int64(209)}},
	}
	e := testEvidence(records, nil)
	for _, formula := range []int64{280, 214, 73, 74, 464} {
		e.declareTabularray(&FlowItem{Formula: formula}, int64(7))
	}
	if len(e.diagnostics) != 2 || e.diagnostics[1].Line != int64(209) {
		t.Fatalf("diagnostics = %v, want formulas 280 and 464", e.diagnostics)
	}
	got := e.diagnostics[0]
	if got.Code != "tabularray_formula" || got.Formula != int64(280) || got.Line != int64(359) || got.Page != int64(7) {
		t.Fatalf("diagnostic = %+v", got)
	}
}
