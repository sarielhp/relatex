package reading

import (
	"testing"
)

// A display's tag is split off its formula only where the collector marked glyphs of that formula
// as a tag (a recorded equation number or \tag); a trailing "(s)" nobody marked stays (papers5/1229).
func TestDisplayTagNeedsTheCollectorRecord(t *testing.T) {
	display := func(int64) string {
		return `<math display="block"><mi>x</mi><mtext>(s)</mtext></math>`
	}
	records := []map[string]any{
		{"kind": "math", "formula": int64(1), "mathml": display(1)},
		{"kind": "math", "formula": int64(2), "mathml": display(2)},
		{"kind": "flow_candidate", "items": []any{
			map[string]any{"type": "math", "formula": int64(1), "tag": true},
			map[string]any{"type": "math", "formula": int64(2)},
			map[string]any{"type": "math", "formula": int64(0), "tag": true},
		}},
	}
	e := testEvidence(records, nil)
	if tag := e.displayTag(int64(1)); tag != "(s)" {
		t.Errorf("recorded tag: got %q, want (s)", tag)
	}
	if tag := e.displayTag(int64(2)); tag != "" {
		t.Errorf("unrecorded trailing text: got %q, want none", tag)
	}
	if got := e.taggedFormulaList(); len(got) != 1 {
		t.Errorf("tagged formulas: got %v, want only formula 1", got)
	}
}
