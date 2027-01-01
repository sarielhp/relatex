package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Two bars of one line of TeX with displays between them are the sides of a box; other bars stay as they are.
func TestDrawSides(t *testing.T) {
	bar := func(id string, line, height int64) *paperdoc.Node {
		width, depth := int64(13107), int64(0)
		return &paperdoc.Node{ID: id, Type: "paragraph", Content: []*paperdoc.Span{{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &depth}},
			Extra: map[string]any{"provenance": map[string]any{"flow": []any{[]any{line, int64(1), int64(1)}}}}}
	}
	for name, test := range map[string]struct {
		end, middle *paperdoc.Node
		boxed       bool
	}{
		"a display between two bars": {bar("z", 17, 550500), &paperdoc.Node{ID: "m", Type: "display_math"}, true},
		"bars of two lines":          {bar("z", 18, 550500), &paperdoc.Node{ID: "m", Type: "display_math"}, false},
		"bars of two heights":        {bar("z", 17, 550501), &paperdoc.Node{ID: "m", Type: "display_math"}, false},
		"words alone between them":   {bar("z", 17, 550500), &paperdoc.Node{ID: "m", Type: "paragraph"}, false},
		"a figure between them":      {bar("z", 17, 550500), &paperdoc.Node{ID: "m", Type: "figure_float"}, false},
	} {
		order := []string{"a", "m", "z"}
		document := &paperdoc.Document{Root: "root", MainBlockOrder: slices.Clone(order), BlockOrder: slices.Clone(order), Nodes: map[string]*paperdoc.Node{
			"root": {ID: "root", Type: "document", Children: slices.Clone(order)}, "a": bar("a", 17, 550500), "m": test.middle, "z": test.end}}
		(&Source{}).drawSides(document)
		if test.boxed {
			order = []string{"m"}
		}
		panel := test.middle.Panel
		if !slices.Equal(document.Nodes["root"].Children, order) || (panel != nil) != test.boxed || panel != nil && (!panel.Sides || panel.LinePt != 0.2 || panel.Line != "#000000") {
			t.Errorf("%s: %v %+v", name, document.Nodes["root"].Children, panel)
		}
	}
}
