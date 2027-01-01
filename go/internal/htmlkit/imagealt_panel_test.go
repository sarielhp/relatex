package htmlkit

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func str(s string) *string { return &s }

func text(s string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: str(s)} }

func img() *paperdoc.Span { return &paperdoc.Span{Type: "image"} }

type panelWant struct {
	span  *paperdoc.Span
	index int
	count int
}

func TestFloatPanels(t *testing.T) {
	tests := []struct {
		name  string
		setup func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant)
	}{
		{
			name: "printed labels do not change positions",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				img1 := img()
				img2 := img()
				nodes := map[string]*paperdoc.Node{
					"p": {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{img1, text("(a)"), img2, text("(b)")}},
					"c": {ID: "c", Type: "float_caption"},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p", "c"}}
				return float, nodes, []panelWant{{img1, 1, 2}, {img2, 2, 2}}
			},
		},
		{
			name: "three panels",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				img1, img2, img3 := img(), img(), img()
				nodes := map[string]*paperdoc.Node{
					"p": {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{img1, text(" "), img2, img3}},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p"}}
				return float, nodes, []panelWant{{img1, 1, 3}, {img2, 2, 3}, {img3, 3, 3}}
			},
		},
		{
			name: "single image is not a panel sequence",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				img1 := img()
				nodes := map[string]*paperdoc.Node{
					"p": {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{img1}},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p"}}
				return float, nodes, nil
			},
		},
		{
			name: "described middle image still counts",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				img1 := img()
				img2 := &paperdoc.Span{Type: "image", Alt: str("A plot")}
				img3 := img()
				nodes := map[string]*paperdoc.Node{
					"p": {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{img1, img2, img3}},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p"}}
				return float, nodes, []panelWant{{img1, 1, 3}, {img3, 3, 3}}
			},
		},
		{
			name: "two captions mean separate figures",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				img1, img2 := img(), img()
				nodes := map[string]*paperdoc.Node{
					"p":  {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{img1, img2}},
					"c1": {ID: "c1", Type: "float_caption"},
					"c2": {ID: "c2", Type: "float_caption"},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p", "c1", "c2"}}
				return float, nodes, nil
			},
		},
		{
			name: "decorative image is not counted",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				img1, img2 := img(), img()
				decorative := true
				dec := &paperdoc.Span{Type: "image", Decorative: &decorative}
				nodes := map[string]*paperdoc.Node{
					"p": {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{img1, dec, img2}},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p"}}
				return float, nodes, []panelWant{{img1, 1, 2}, {img2, 2, 2}}
			},
		},
		{
			name: "images across paragraphs keep order",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				img1, img2 := img(), img()
				nodes := map[string]*paperdoc.Node{
					"p1": {ID: "p1", Type: "paragraph", Content: []*paperdoc.Span{img1}},
					"p2": {ID: "p2", Type: "paragraph", Content: []*paperdoc.Span{text("(a) first")}},
					"p3": {ID: "p3", Type: "paragraph", Content: []*paperdoc.Span{img2}},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p1", "p2", "p3"}}
				return float, nodes, []panelWant{{img1, 1, 2}, {img2, 2, 2}}
			},
		},
		{
			name: "undescribed second image gets its position",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				described := &paperdoc.Span{Type: "image", Alt: str("A plot")}
				undescribed := img()
				nodes := map[string]*paperdoc.Node{
					"p": {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{described, undescribed}},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p"}}
				return float, nodes, []panelWant{{undescribed, 2, 2}}
			},
		},
		{
			name: "all described images return nil",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				img1 := &paperdoc.Span{Type: "image", Alt: str("A plot")}
				img2 := &paperdoc.Span{Type: "image", Alt: str("A plot")}
				nodes := map[string]*paperdoc.Node{
					"p": {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{img1, img2}},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p"}}
				return float, nodes, nil
			},
		},
		{
			name: "nested float child is not descended",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				img1, img2 := img(), img()
				nodes := map[string]*paperdoc.Node{
					"p":      {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{img1}},
					"nested": {ID: "nested", Type: "figure_float", Children: []string{"p2"}},
					"p2":     {ID: "p2", Type: "paragraph", Content: []*paperdoc.Span{img2}},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p", "nested"}}
				return float, nodes, nil
			},
		},
		{
			name: "nil float",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				return nil, map[string]*paperdoc.Node{}, nil
			},
		},
		{
			name: "images in a grid are panels",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				img1, img2, img3 := img(), img(), img()
				grid := &paperdoc.Span{Type: "table_grid", Grid: &paperdoc.Grid{Cells: []*paperdoc.Cell{
					{Content: []*paperdoc.Span{img1}},
					{Content: []*paperdoc.Span{img2}},
					{Content: []*paperdoc.Span{img3}},
				}}}
				nodes := map[string]*paperdoc.Node{
					"p": {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{grid}},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p"}}
				return float, nodes, []panelWant{{img1, 1, 3}, {img2, 2, 3}, {img3, 3, 3}}
			},
		},
		{
			name: "direct image before a grid keeps order",
			setup: func() (*paperdoc.Node, map[string]*paperdoc.Node, []panelWant) {
				img1, img2, img3 := img(), img(), img()
				grid := &paperdoc.Span{Type: "table_grid", Grid: &paperdoc.Grid{Cells: []*paperdoc.Cell{
					{Content: []*paperdoc.Span{img2}},
					{Content: []*paperdoc.Span{img3}},
				}}}
				nodes := map[string]*paperdoc.Node{
					"p": {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{img1, grid}},
				}
				float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"p"}}
				return float, nodes, []panelWant{{img1, 1, 3}, {img2, 2, 3}, {img3, 3, 3}}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			float, nodes, want := tt.setup()
			got := FloatPanels(float, nodes)
			if want == nil {
				if got != nil {
					t.Fatalf("FloatPanels = %v, want nil", got)
				}
				return
			}
			if len(got) != len(want) {
				t.Fatalf("FloatPanels returned %d panels, want %d", len(got), len(want))
			}
			for _, w := range want {
				panel, ok := got[w.span]
				if !ok {
					t.Fatalf("missing panel for image %p", w.span)
				}
				if panel.Index != w.index || panel.Count != w.count {
					t.Errorf("panel = %+v, want index %d count %d", panel, w.index, w.count)
				}
			}
		})
	}
}

func TestPanelAltSpan(t *testing.T) {
	tests := []struct {
		label   string
		panel   Panel
		english bool
		want    string
	}{
		{"Figure 15.1", Panel{Index: 2, Count: 3}, true, "Figure 15.1, panel 2 of 3"},
		{"Fig. 1", Panel{Index: 12, Count: 16}, true, "Fig. 1, panel 12 of 16"},
		{"Figure 15.1", Panel{Index: 1, Count: 1}, true, "Figure 15.1"},
		{"Figure 15.1", Panel{Index: 0, Count: 0}, true, "Figure 15.1"},
		{"Figure 15.1", Panel{Index: 4, Count: 3}, true, "Figure 15.1"},
		{"Abbildung 3", Panel{Index: 2, Count: 3}, false, "Abbildung 3"},
		{"", Panel{Index: 1, Count: 2}, true, "Undescribed image"},
		{"  Figure 2 ", Panel{Index: 1, Count: 2}, true, "Figure 2, panel 1 of 2"},
		{"  Figure 2 ", Panel{Index: 1, Count: 1}, true, "Figure 2"},
	}
	for _, tt := range tests {
		if got := PanelAltSpan(tt.label, tt.panel, tt.english); got != tt.want {
			t.Errorf("PanelAltSpan(%q, %+v, %t) = %q, want %q", tt.label, tt.panel, tt.english, got, tt.want)
		}
	}
}
