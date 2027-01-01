package reading

import "testing"

// A label before its caption names the float it stands in, by its first block, or the caption where the float has no block of its own
// (a picture); the same anchor on the label of a box, left over from a float before it, names nothing here.
func TestALabelBeforeItsCaptionNamesItsFloat(t *testing.T) {
	block := func(id string, entity int64) *Block { return &Block{ID: id, Type: "paragraph", Entity: entity} }
	e := &Evidence{input: &StreamInput{Diagnostics: []*DiagnosticRecord{{Code: "caption_context", Entity: int64(4), Float: int64(3)},
		{Code: "caption_context", Entity: int64(8), Float: int64(7)}}},
		blocks: []*Block{block("cells", 3), block("caption", 4), block("under the picture", 8), block("box title", 9)}}
	for _, want := range []struct {
		entity int64
		block  string
	}{{3, "cells"}, {7, "under the picture"}} {
		label := &LabelRecord{Name: "x", Anchor: "table.caption.1", Entity: want.entity}
		got, ok := e.captionlessBlocks(label)
		if !ok || len(got) != 1 || got[0].ID != want.block {
			t.Fatalf("label in float %d: %v %v", want.entity, got, ok)
		}
	}
	box := &LabelRecord{Name: "x", Anchor: "table.caption.1", Entity: int64(9)}
	if got, ok := e.captionlessBlocks(box); ok {
		t.Fatalf("a box is no float: %v", got)
	}
}
