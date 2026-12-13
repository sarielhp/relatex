package reading

import (
	"strings"
	"testing"
)

// A tag of math alone (\tag{$A$}) is no word tag and no mixed tag: its row stays a display
// formula, nothing is dismantled or folded.
func TestTagOnlyAlignRowMathOnlyTagUnchanged(t *testing.T) {
	mathOnly := strings.Replace(holderTagOnlyMathML, "<mtext>((by Hölder’s ineq (55.4)))</mtext>",
		`<mrow class="tag-formula"><mi>A</mi></mrow>`, 1)
	if _, _, parts, ok := tagOnlyRowMathML(mathOnly); ok || parts != nil {
		t.Fatalf("math-only tag read as a tag-only row (ok %v parts %v)", ok, parts)
	}
	records := []map[string]any{
		{"kind": "math", "formula": int64(3), "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>A</mi></math>`},
		{"kind": "math", "formula": int64(1), "mathml": alignRowMathML},
		{"kind": "math", "formula": int64(2), "mathml": mathOnly},
		{"kind": "flow_candidate", "owner": int64(99), "entity": int64(9), "group": "math",
			"items": []any{map[string]any{"type": "math", "formula": int64(3), "tag": true}}},
	}
	display := func(id string, formula int64, occurrence string) *Block {
		return &Block{ID: id, Type: "display_math", Entity: int64(9), Pages: []any{int64(1)},
			Content: []*Span{{Type: "math", Formula: formula, Occurrence: occurrence}}}
	}
	e := testEvidence(records, []*Block{display("r1", 1, "o1"), display("r2", 2, "o2")})
	e.attachFlushLeftNumbers()
	if len(e.blocks) != 2 || len(e.tagOccurrences) != 0 || len(e.nestedMath) != 0 {
		t.Errorf("blocks %v occurrences %v nested %v, want both displays kept", blockIDs(e.blocks), e.tagOccurrences, e.nestedMath)
	}
}
