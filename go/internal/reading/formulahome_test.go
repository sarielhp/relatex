package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/printtree"
)

// reboxedTheoremDisplay: a theorem (context 1, a scope entity) inside a tcolorbox sets its display (formula 1) in a
// math flow of its own, and the box sets it again in a paragraph of the document's context, the copy that ships; the
// display's \mbox text is an hbox flow of the theorem. Context 2 is a float of the document
// (test/cases/20261124-tcolorbox-display-mbox-hyphen, papers2/0236). The print tree places the display and its
// formula in the main flow, the theorem as a scope and the float as a box.
func reboxedTheoremDisplay(t *testing.T) *Evidence {
	t.Helper()
	records := []map[string]any{
		{"kind": "context", "seq": int64(1), "entity": int64(1), "parent": int64(0), "role": "theorem", "box_entity": int64(0)},
		{"kind": "context", "seq": int64(2), "entity": int64(2), "parent": int64(0), "role": "paragraph", "box_entity": int64(0)},
		{"kind": "float", "type": "context", "seq": int64(3), "entity": int64(2), "parent": int64(0),
			"category": "figure", "source": "latex-float-environment-hooks"},
	}
	tree := []printtree.Entity{
		{ID: 1, Type: "theorem", Class: printtree.ClassScope, Info: map[string]any{"context": float64(1)}},
		{ID: 4, Type: "display", Class: printtree.ClassBox, ScopeParent: 1, Info: map[string]any{"source": "math_shift"}},
		{ID: 5, Type: "formula", Class: printtree.ClassBox, Parent: 4, ScopeParent: 1, Info: map[string]any{"formula": float64(1)}},
		{ID: 6, Type: "float", Class: printtree.ClassBox, Info: map[string]any{"context": float64(2)}},
	}
	e := newTestEvidence(t, records, tree, &MathRetention{Occurrences: []RetentionOccurrence{}})
	e.pending = &pendingMath{formula: int64(1), block: &Block{Entity: int64(0)}}
	return e
}

// The \mbox text of a display the box set again is no flow foreign to the display, nor is the shipped copy's own
// paragraph; a float's flow still is.
func TestReboxedDisplayKeepsItsTheoremText(t *testing.T) {
	e := reboxedTheoremDisplay(t)
	if e.foreignToOpenFormula(&FlowCandidate{Entity: int64(1)}) {
		t.Error("the theorem's \\mbox text read as foreign to its display")
	}
	if e.foreignToOpenFormula(&FlowCandidate{Entity: int64(0)}) {
		t.Error("the shipped copy's own paragraph read as foreign to the display")
	}
	if !e.foreignToOpenFormula(&FlowCandidate{Entity: int64(2)}) {
		t.Error("a float's flow beside the display not foreign")
	}
}

// Without the print tree no flow is foreign to an open formula, and the formulas are declared once.
func TestNoTreeReadsEveryFlowIntoTheOpenFormula(t *testing.T) {
	records := []map[string]any{
		{"kind": "context", "seq": int64(1), "entity": int64(2), "parent": int64(0), "role": "paragraph"},
		{"kind": "float", "type": "context", "seq": int64(2), "entity": int64(2), "parent": int64(0),
			"category": "figure", "source": "latex-float-environment-hooks"},
		{"kind": "math_candidate", "seq": int64(3), "formula": int64(1)},
	}
	e := newTestEvidence(t, records, nil, &MathRetention{Occurrences: []RetentionOccurrence{}})
	e.pending = &pendingMath{formula: int64(1), block: &Block{Entity: int64(0)}}
	if e.foreignToOpenFormula(&FlowCandidate{Entity: int64(2)}) {
		t.Error("a flow read as foreign without the print tree")
	}
	declared := 0
	for _, diagnostic := range e.diagnostics {
		if diagnostic.Code == "formula_membership_untreed" {
			declared++
		}
	}
	if declared != 1 {
		t.Errorf("formula_membership_untreed declared %d times, want once", declared)
	}
}
