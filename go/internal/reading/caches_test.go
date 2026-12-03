package reading

import "testing"

// The tabularray, picture-home and tagged-formula caches hold integer ids: each method returns a
// map[string]int64 (the assignments below compile only so), and the records' ids survive as integers.
func TestTypedIntegerEvidenceCaches(t *testing.T) {
	layout := `<math><mtable><mtr><mtd><mtext>a</mtext></mtd></mtr></mtable></math>`
	records := []map[string]any{
		{"kind": "math", "formula": int64(7), "mathml": layout, "source": map[string]any{"environment": "tblr", "line": int64(3)}},
		{"kind": "flow_candidate", "seq": int64(1), "owner": int64(1), "entity": int64(2), "group": "paragraph", "items": []any{
			map[string]any{"type": "math", "formula": int64(9), "tag": true},
		}},
	}
	e := testEvidence(records, nil)
	var tabularray map[string]int64 = e.tabularrayLines()
	var tagged map[string]int64 = e.taggedFormulaSet()
	e.homes = map[string]int64{"5": int64(33)}
	var homes map[string]int64 = e.pictureHomes()
	if tabularray["7"] != int64(3) || tagged["9"] != int64(9) || homes["5"] != int64(33) {
		t.Fatalf("caches = %v, %v, %v", tabularray, tagged, homes)
	}
}
