package pdftag

import "testing"

// papers/0191, books/0007: a picture drawn inside a display is a Figure beside the display's formulas, so its
// painting has an element to belong to.
func TestPictureInADisplayIsAFigure(t *testing.T) {
	b := newBuilder(&document{Nodes: map[string]node{"m0": {}}})
	elements := b.formulas("d0", []contentItem{
		{Type: "math", Node: "m0"},
		{Type: "image", Source: "rendered/a.pdf", Alt: "A braid"},
	})
	if len(elements) != 2 || elements[1].role != "Figure" || b.leaves["d0#i1"] != elements[1] {
		t.Fatalf("elements %v", elements)
	}
}
