package reading

import (
	"testing"
)

// LaTeX's eqnarray steps the equation counter without an anchor: its label keeps the section's
// anchor (section.2) and here prints the section's number (2). It names the block holding its
// formula, not the heading "2 Isobar Model" an earlier label with that anchor and number names
// (papers/0203 elementary_tr_op, papers2/0281 O(n,n|R):eq stopped the reconcile).
func TestEqnarrayLabelSharingTheSectionAnchorAndNumberNamesItsFormula(t *testing.T) {
	heading := textBlock("heading", "section", int64(5), "2 Isobar Model")
	display := &Block{ID: "display", Type: "display", Entity: int64(8), Pages: []any{int64(2)},
		Content: []*Span{{Type: "math", Formula: int64(54), Occurrence: "m54"}}}
	section := &LabelRecord{Name: "sec:model", Counter: "section", Number: "2", Anchor: "section.2",
		Entity: int64(6), TargetEntity: int64(5), Seq: int64(1)}
	e := testEvidence([]map[string]any{{"kind": "label", "name": "sec:model"}}, []*Block{heading, display})
	if got := blockIDs(testTargetBlocks(t, e, section)); len(got) != 1 || got[0] != "heading" {
		t.Fatalf("section label targets %v, want the heading", got)
	}
	label := &LabelRecord{Name: "elementary_tr_op", Counter: "equation", Number: "2", Anchor: "section.2",
		Entity: int64(8), TargetEntity: int64(8), Formula: int64(54), MathEnvironment: "eqnarray",
		MathRow: int64(1), Seq: int64(2)}
	e.input.Labels = append(e.input.Labels, label)
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "display" {
		t.Errorf("eqnarray label targets %v, want the display holding formula 54", got)
	}
}
