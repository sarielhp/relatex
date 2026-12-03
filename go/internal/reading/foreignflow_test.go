package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/printtree"
)

// floatWithDisplay: section 34 holds the main paragraph 35 (formula 1, an inline formula a page break left open) and
// table float 50, whose text paragraph 51 holds formula 2 and whose alignat (equation context 52) is a display set in
// the float (papers6/0519). A second float 60 has text of its own (61). The print tree places the float, its display
// and formula 2 under the float's box; the paragraphs and the section by their context records.
func floatWithDisplay(t *testing.T) *Evidence {
	t.Helper()
	records := []map[string]any{
		{"kind": "context", "seq": int64(1), "entity": int64(34), "parent": int64(32), "role": "paragraph", "box_entity": int64(0)},
		{"kind": "context", "seq": int64(2), "entity": int64(35), "parent": int64(34), "role": "paragraph", "box_entity": int64(0)},
		{"kind": "context", "seq": int64(3), "entity": int64(50), "parent": int64(34), "role": "paragraph", "box_entity": int64(0)},
		{"kind": "float", "type": "context", "seq": int64(4), "entity": int64(50), "parent": int64(34),
			"category": "table", "source": "latex-float-environment-hooks"},
		{"kind": "context", "seq": int64(5), "entity": int64(51), "parent": int64(50), "role": "paragraph", "box_entity": int64(150)},
		{"kind": "context", "seq": int64(6), "entity": int64(52), "parent": int64(34), "role": "paragraph", "box_entity": int64(150)},
		{"kind": "context", "seq": int64(7), "entity": int64(60), "parent": int64(34), "role": "paragraph", "box_entity": int64(0)},
		{"kind": "float", "type": "context", "seq": int64(8), "entity": int64(60), "parent": int64(34),
			"category": "table", "source": "latex-float-environment-hooks"},
		{"kind": "context", "seq": int64(9), "entity": int64(61), "parent": int64(60), "role": "paragraph", "box_entity": int64(160)},
	}
	box := func(id, parent int64, kind string, info map[string]any) printtree.Entity {
		return printtree.Entity{ID: id, Type: kind, Class: printtree.ClassBox, Parent: parent, Info: info}
	}
	tree := []printtree.Entity{
		box(101, 0, "formula", map[string]any{"formula": float64(1)}),
		box(150, 0, "float", map[string]any{"context": float64(50)}),
		box(151, 150, "formula", map[string]any{"formula": float64(2)}),
		box(152, 150, "display", map[string]any{"context": float64(52), "environment": "alignat"}),
		box(153, 152, "formula", map[string]any{"formula": float64(3)}),
		box(160, 0, "float", map[string]any{"context": float64(60)}),
	}
	return newTestEvidence(t, records, tree, &MathRetention{Occurrences: []RetentionOccurrence{}})
}

// The float's text and its display are foreign to a formula of the main text; the float's own text is no foreign flow
// to a formula set in it, nor is the main paragraph that holds the open formula.
func TestFlowsOfAFloatAreForeignToTheMainFormula(t *testing.T) {
	e := floatWithDisplay(t)
	e.pending = &pendingMath{formula: int64(1), block: &Block{Entity: int64(35)}}
	for _, context := range []int64{50, 51, 52, 60, 61} {
		if !e.foreignToOpenFormula(&FlowCandidate{Entity: context}) {
			t.Errorf("a flow of context %d not foreign to the main text's formula", context)
		}
	}
	for _, context := range []int64{34, 35} {
		if e.foreignToOpenFormula(&FlowCandidate{Entity: context}) {
			t.Errorf("the main flow's context %d foreign to its own formula", context)
		}
	}
	e.pending = &pendingMath{formula: int64(2), block: &Block{Entity: int64(51)}}
	if e.foreignToOpenFormula(&FlowCandidate{Entity: int64(51)}) || e.foreignToOpenFormula(&FlowCandidate{Entity: int64(50)}) {
		t.Error("the float's own text foreign to the float's formula")
	}
	if !e.foreignToOpenFormula(&FlowCandidate{Entity: int64(61)}) {
		t.Error("another float's text not foreign to the float's formula")
	}
}

// A foreign flow reads in the float its context was set in: the float's text and its display are one flow.
func TestForeignFlowIsTheFloat(t *testing.T) {
	e := floatWithDisplay(t)
	for context, want := range map[int64]any{50: int64(50), 51: int64(50), 52: int64(50), 61: int64(60), 35: int64(35)} {
		if got := e.foreignFlowOf(&FlowCandidate{Entity: context}); !equalValues(got, want) {
			t.Errorf("flow of context %d = %v, want %v", context, got, want)
		}
	}
}

// An inline formula over two lines of a float's text, beside a formula of the main text a page
// break left open, is read across the float's lines (its text and its display are flows of the same
// float): the next line resumes it, and the main text resumes only after it closed (papers6/0519).
func TestForeignFormulaOpenAcrossLinesResumes(t *testing.T) {
	e := floatWithDisplay(t)
	suspended := &pendingMath{formula: "main", block: &Block{Entity: int64(35)}}
	e.pending, e.mathIndex = suspended, 10
	floatFormula := &pendingMath{formula: "float", remaining: 3}
	if err := e.besideOpenFormula(e.foreignFlowOf(&FlowCandidate{Entity: int64(51)}), func() error {
		if e.pending != nil {
			t.Fatal("a foreign flow starts with a formula of its own")
		}
		e.pending = floatFormula
		e.mathIndex++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if e.pending != suspended || e.foreignPending != floatFormula {
		t.Fatalf("after the first line: pending %v, foreign %v", e.pending, e.foreignPending)
	}
	if err := e.besideOpenFormula(e.foreignFlowOf(&FlowCandidate{Entity: int64(52)}), func() error {
		if e.pending != floatFormula {
			t.Fatalf("the next line does not resume the float's formula: %v", e.pending)
		}
		e.pending = nil
		e.mathIndex++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if e.pending != suspended || e.foreignPending != nil || suspended.foreign != 2 || e.mathIndex != 10 {
		t.Errorf("after the second line: pending %v, foreign %v, used %d, index %d", e.pending, e.foreignPending,
			suspended.foreign, e.mathIndex)
	}
}

// Another float's flow between the lines of the open formula is refused, not read into it.
func TestForeignFormulaResumedByAnotherFloatFails(t *testing.T) {
	e := floatWithDisplay(t)
	e.pending = &pendingMath{formula: "main", block: &Block{Entity: int64(35)}}
	if err := e.besideOpenFormula(e.foreignFlowOf(&FlowCandidate{Entity: int64(51)}), func() error {
		e.pending = &pendingMath{formula: "float", remaining: 3}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.besideOpenFormula(e.foreignFlowOf(&FlowCandidate{Entity: int64(61)}), func() error {
		t.Error("another float's flow was read")
		return nil
	}); err == nil {
		t.Error("another float's flow resumed the open formula")
	}
}

// The float's formula still open when the reading ends is missing mathematics, never dropped.
func TestForeignFormulaLeftOpenFails(t *testing.T) {
	e := &Evidence{retention: &MathRetention{}, foreignPending: &pendingMath{formula: "float"}}
	if err := e.finishCoverage(); err == nil {
		t.Error("a foreign formula left open passed the coverage")
	}
}
