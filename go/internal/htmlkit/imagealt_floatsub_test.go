package htmlkit

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestFloatPanelsSubcaptions(t *testing.T) {
	check := func(t *testing.T, got, want map[*paperdoc.Span]Panel) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("FloatPanels returned %d panels, want %d", len(got), len(want))
		}
		for span, wantPanel := range want {
			panel, ok := got[span]
			if !ok {
				t.Fatalf("missing panel for image %s", *span.ID)
			}
			if panel.Index != wantPanel.Index || panel.Count != wantPanel.Count || panel.Sub != wantPanel.Sub {
				t.Errorf("panel for image %s = %+v, want %+v", *span.ID, panel, wantPanel)
			}
		}
		for span, panel := range got {
			if _, ok := want[span]; !ok {
				t.Errorf("unexpected panel for image %s: %+v", *span.ID, panel)
			}
		}
	}

	t.Run("subcaptions on numbered panels", func(t *testing.T) {
		i1 := &paperdoc.Span{Type: "image", ID: str("i1")}
		i2 := &paperdoc.Span{Type: "image", ID: str("i2")}
		float := &paperdoc.Node{
			Type:     "figure_float",
			Children: []string{"p1", "p2", "cap"},
			Semantics: &paperdoc.Semantics{Panels: []paperdoc.PanelRef{
				{Sub: 1, Caption: "s1", Images: []string{"i1"}},
				{Sub: 2, Caption: "s2", Images: []string{"i2"}},
			}},
		}
		nodes := map[string]*paperdoc.Node{
			"p1":  {Type: "paragraph", Content: []*paperdoc.Span{i1}},
			"p2":  {Type: "paragraph", Content: []*paperdoc.Span{i2}},
			"cap": {Type: "float_caption"},
			"s1":  {Type: "paragraph", Content: []*paperdoc.Span{text("(a) Left circle")}},
			"s2":  {Type: "paragraph", Content: []*paperdoc.Span{text("(b) Right box")}},
		}
		check(t, FloatPanels(float, nodes), map[*paperdoc.Span]Panel{
			i1: {Index: 1, Count: 2, Sub: "(a): Left circle"},
			i2: {Index: 2, Count: 2, Sub: "(b): Right box"},
		})
	})

	t.Run("single image gets subcaption only", func(t *testing.T) {
		i1 := &paperdoc.Span{Type: "image", ID: str("i1")}
		float := &paperdoc.Node{
			Type:     "figure_float",
			Children: []string{"p1", "cap"},
			Semantics: &paperdoc.Semantics{Panels: []paperdoc.PanelRef{
				{Sub: 1, Caption: "s1", Images: []string{"i1"}},
			}},
		}
		nodes := map[string]*paperdoc.Node{
			"p1":  {Type: "paragraph", Content: []*paperdoc.Span{i1}},
			"cap": {Type: "float_caption"},
			"s1":  {Type: "paragraph", Content: []*paperdoc.Span{text("(a) Left circle")}},
		}
		check(t, FloatPanels(float, nodes), map[*paperdoc.Span]Panel{
			i1: {Sub: "(a): Left circle"},
		})
	})

	t.Run("described image is skipped", func(t *testing.T) {
		i1 := &paperdoc.Span{Type: "image", ID: str("i1"), Alt: str("A circle")}
		i2 := &paperdoc.Span{Type: "image", ID: str("i2")}
		float := &paperdoc.Node{
			Type:     "figure_float",
			Children: []string{"p1", "p2", "cap"},
			Semantics: &paperdoc.Semantics{Panels: []paperdoc.PanelRef{
				{Sub: 1, Caption: "s1", Images: []string{"i1"}},
				{Sub: 2, Caption: "s2", Images: []string{"i2"}},
			}},
		}
		nodes := map[string]*paperdoc.Node{
			"p1":  {Type: "paragraph", Content: []*paperdoc.Span{i1}},
			"p2":  {Type: "paragraph", Content: []*paperdoc.Span{i2}},
			"cap": {Type: "float_caption"},
			"s1":  {Type: "paragraph", Content: []*paperdoc.Span{text("(a) Left circle")}},
			"s2":  {Type: "paragraph", Content: []*paperdoc.Span{text("(b) Right box")}},
		}
		check(t, FloatPanels(float, nodes), map[*paperdoc.Span]Panel{
			i2: {Index: 2, Count: 2, Sub: "(b): Right box"},
		})
	})

	t.Run("unlisted image keeps empty subcaption", func(t *testing.T) {
		i1 := &paperdoc.Span{Type: "image", ID: str("i1")}
		i2 := &paperdoc.Span{Type: "image", ID: str("i2")}
		i3 := &paperdoc.Span{Type: "image", ID: str("i3")}
		float := &paperdoc.Node{
			Type:     "figure_float",
			Children: []string{"p1", "p2", "p3", "cap"},
			Semantics: &paperdoc.Semantics{Panels: []paperdoc.PanelRef{
				{Sub: 1, Caption: "s1", Images: []string{"i1"}},
				{Sub: 2, Caption: "s2", Images: []string{"i2"}},
			}},
		}
		nodes := map[string]*paperdoc.Node{
			"p1":  {Type: "paragraph", Content: []*paperdoc.Span{i1}},
			"p2":  {Type: "paragraph", Content: []*paperdoc.Span{i2}},
			"p3":  {Type: "paragraph", Content: []*paperdoc.Span{i3}},
			"cap": {Type: "float_caption"},
			"s1":  {Type: "paragraph", Content: []*paperdoc.Span{text("(a) Left circle")}},
			"s2":  {Type: "paragraph", Content: []*paperdoc.Span{text("(b) Right box")}},
		}
		check(t, FloatPanels(float, nodes), map[*paperdoc.Span]Panel{
			i1: {Index: 1, Count: 3, Sub: "(a): Left circle"},
			i2: {Index: 2, Count: 3, Sub: "(b): Right box"},
			i3: {Index: 3, Count: 3},
		})
	})
}
