package reading

import (
	"testing"
)

// An eqnarray row after \lefteqn leaves \@currentcounter at the subsection: the label keeps the heading's counter and
// context as its target entity but carries the equation's anchor (equation.1.D.3). It names the display printing its
// number, not the heading of its target entity (D.2), nor the next heading that prints the same number (papers4/1034
// eq:sumpartitioned).
func TestSectionCounterLabelOnAnEquationAnchorNamesItsDisplay(t *testing.T) {
	heading := textBlock("heading", "section", int64(195), "D.2 Coefficients Theorem")
	next := textBlock("next", "section", int64(203), "D.3 Coefficients of directed cycles")
	display := &Block{ID: "display", Type: "display_math", Entity: int64(202), Pages: []any{int64(2)},
		Content: []*Span{{Type: "text", Text: "(D.3)", HasText: true}}}
	label := &LabelRecord{Name: "eq:sumpartitioned", Counter: "subsection", Number: "D.3",
		Anchor: "equation.1.D.3", Entity: int64(202), TargetEntity: int64(195), Seq: int64(2)}
	e := testEvidence([]map[string]any{{"kind": "label", "name": "eq:sumpartitioned"}}, []*Block{heading, next, display})
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "display" {
		t.Fatalf("label targets %v, want the display printing (D.3)", got)
	}
}

// A sectioning label on a heading's own anchor still names its heading.
func TestSectionCounterLabelOnItsOwnAnchorKeepsItsHeading(t *testing.T) {
	heading := textBlock("heading", "section", int64(195), "D.2 Coefficients Theorem")
	label := &LabelRecord{Name: "sec:coeff", Counter: "subsection", Number: "D.2",
		Anchor: "subsection.D.2", Entity: int64(196), TargetEntity: int64(195), Seq: int64(1)}
	e := testEvidence([]map[string]any{{"kind": "label", "name": "sec:coeff"}}, []*Block{heading})
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "heading" {
		t.Fatalf("label targets %v, want the heading", got)
	}
}
