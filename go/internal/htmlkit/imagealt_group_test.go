package htmlkit

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestFloatPanelsCaptionGroups(t *testing.T) {
	tests := []struct {
		name  string
		setup func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant)
	}{
		{
			name: "three and one",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				i1, i2, i3, j1 := img(), img(), img(), img()
				nodes := map[string]*paperdoc.Node{
					"p1": {ID: "p1", Type: "paragraph", Content: []*paperdoc.Span{i1, i2, i3}},
					"c1": {ID: "c1", Type: "float_caption"},
					"p2": {ID: "p2", Type: "paragraph", Content: []*paperdoc.Span{j1}},
					"c2": {ID: "c2", Type: "float_caption"},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p1", "c1", "p2", "c2"}}
				want := []panelWant{
					{span: i1, index: 1, count: 3},
					{span: i2, index: 2, count: 3},
					{span: i3, index: 3, count: 3},
				}
				return float, nodes, want
			},
		},
		{
			name: "two and two",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				a1, a2, b1, b2 := img(), img(), img(), img()
				nodes := map[string]*paperdoc.Node{
					"pa": {ID: "pa", Type: "paragraph", Content: []*paperdoc.Span{a1, a2}},
					"ca": {ID: "ca", Type: "float_caption"},
					"pb": {ID: "pb", Type: "paragraph", Content: []*paperdoc.Span{b1, b2}},
					"cb": {ID: "cb", Type: "float_caption"},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"pa", "ca", "pb", "cb"}}
				want := []panelWant{
					{span: a1, index: 1, count: 2},
					{span: a2, index: 2, count: 2},
					{span: b1, index: 1, count: 2},
					{span: b2, index: 2, count: 2},
				}
				return float, nodes, want
			},
		},
		{
			name: "leading captions",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				a1, a2, b1, b2 := img(), img(), img(), img()
				nodes := map[string]*paperdoc.Node{
					"c1": {ID: "c1", Type: "float_caption"},
					"p1": {ID: "p1", Type: "paragraph", Content: []*paperdoc.Span{a1, a2}},
					"c2": {ID: "c2", Type: "float_caption"},
					"p2": {ID: "p2", Type: "paragraph", Content: []*paperdoc.Span{b1, b2}},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"c1", "p1", "c2", "p2"}}
				want := []panelWant{
					{span: a1, index: 1, count: 2},
					{span: a2, index: 2, count: 2},
					{span: b1, index: 1, count: 2},
					{span: b2, index: 2, count: 2},
				}
				return float, nodes, want
			},
		},
		{
			name: "one caption",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				a1, a2 := img(), img()
				nodes := map[string]*paperdoc.Node{
					"p": {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{a1, a2}},
					"c": {ID: "c", Type: "float_caption"},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p", "c"}}
				want := []panelWant{
					{span: a1, index: 1, count: 2},
					{span: a2, index: 2, count: 2},
				}
				return float, nodes, want
			},
		},
		{
			name: "decorative excluded",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				a1, a2, b1, b2 := img(), img(), img(), img()
				d := true
				dec := &paperdoc.Span{Type: "image", Decorative: &d}
				nodes := map[string]*paperdoc.Node{
					"p1": {ID: "p1", Type: "paragraph", Content: []*paperdoc.Span{a1, dec, a2}},
					"c1": {ID: "c1", Type: "float_caption"},
					"p2": {ID: "p2", Type: "paragraph", Content: []*paperdoc.Span{b1, b2}},
					"c2": {ID: "c2", Type: "float_caption"},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p1", "c1", "p2", "c2"}}
				want := []panelWant{
					{span: a1, index: 1, count: 2},
					{span: a2, index: 2, count: 2},
					{span: b1, index: 1, count: 2},
					{span: b2, index: 2, count: 2},
				}
				return float, nodes, want
			},
		},
		{
			name: "group of one beside a group of two",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				a1, b1, b2 := img(), img(), img()
				nodes := map[string]*paperdoc.Node{
					"p1": {ID: "p1", Type: "paragraph", Content: []*paperdoc.Span{a1}},
					"c1": {ID: "c1", Type: "float_caption"},
					"p2": {ID: "p2", Type: "paragraph", Content: []*paperdoc.Span{b1, b2}},
					"c2": {ID: "c2", Type: "float_caption"},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p1", "c1", "p2", "c2"}}
				want := []panelWant{
					{span: b1, index: 1, count: 2},
					{span: b2, index: 2, count: 2},
				}
				return float, nodes, want
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			float, nodes, want := tt.setup()
			got := FloatPanels(float, nodes)
			if len(got) != len(want) {
				t.Fatalf("got %d panels, want %d", len(got), len(want))
			}
			for _, w := range want {
				p, ok := got[w.span]
				if !ok {
					t.Errorf("missing panel for span: %+v", w)
					continue
				}
				if p.Index != w.index || p.Count != w.count {
					t.Errorf("panel = %+v, want index %d and count %d", p, w.index, w.count)
				}
			}
		})
	}
}
