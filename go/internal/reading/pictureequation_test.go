package reading

import (
	"testing"
)

// An equation that is only an xy-pic picture prints its number in a text block of its own beside
// the rendered picture: the label names the block printing "(number)", and the picture only when
// no block prints it.
func TestPictureOnlyEquationLabelNamesItsTagBlock(t *testing.T) {
	tag := textBlock("p1", "paragraph", int64(9), "(3.1)")
	picture := &Block{ID: "p2", Type: "paragraph", Entity: int64(9), Pages: []any{int64(1)},
		Content: []*Span{{Type: "rendered_graphic"}}}
	e := testEvidence([]map[string]any{{"kind": "equation", "type": "context", "source": "latex-equation-hooks",
		"entity": int64(9), "seq": int64(1)}}, nil)
	label := &LabelRecord{Name: "eq", Counter: "equation", Number: "3.1", TargetEntity: int64(9), Seq: int64(5)}

	if got := blockIDs(e.equationBlocks(label, []*Block{tag, picture})); len(got) != 1 || got[0] != "p1" {
		t.Fatalf("tagged picture equation targets %v, want the tag block p1", got)
	}
	if got := blockIDs(e.equationBlocks(label, []*Block{picture})); len(got) != 1 || got[0] != "p2" {
		t.Fatalf("untagged picture equation targets %v, want the picture p2", got)
	}
}
