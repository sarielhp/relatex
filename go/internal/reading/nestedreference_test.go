package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// A tabular set inside an open formula (paper 198: \begin{tabular} inside $...$) is a nested
// formula. Its glyphs print references ("Theorem \ref{9876}" in a cell), and each such use is a
// reference span of the open formula, the one TeX typesets as a formula, not a lost use.
func TestNestedFormulaReferenceBelongsToOpenFormula(t *testing.T) {
	e := &Evidence{
		references: referenceDefinitions(),
		retention: &MathRetention{Occurrences: []RetentionOccurrence{
			{ID: "m-outer", Formula: "outer", Fragments: []any{"f-outer"}},
			{ID: "m-inner", Formula: "inner", Fragments: []any{"f-inner"}},
		}},
		fragments: omap.New[any, *MathFragment](),
		mathNodes: []nodeKey{{"inner", "f-inner", int64(1)}},
	}
	e.fragments.Set("f-outer", &MathFragment{Fragment: "f-outer", Nodes: 1})
	e.fragments.Set("f-inner", &MathFragment{Fragment: "f-inner", Nodes: 1})
	pending := &pendingMath{formula: "outer", remaining: 1, nested: map[any]int64{}, block: &Block{}}
	e.pending = pending
	e.mathIndex = 0

	item := &FlowItem{Formula: "inner", Fragment: "f-inner", Position: int64(1),
		Reference: int64(7), Text: "1.5", HasText: true}
	requireReadingSuccess(t, e.observeMath(item, &FlowCandidate{}, int64(1)))

	if len(pending.references) != 1 {
		t.Fatalf("open formula references %v", pending.references)
	}
	span := pending.references[0]
	if span.Type != "reference" || span.Text != "1.5" || span.Target != "eq:a" {
		t.Errorf("span %+v", span)
	}
	if len(e.diagnostics) != 0 {
		t.Errorf("diagnostics %v", e.diagnostics)
	}
}
