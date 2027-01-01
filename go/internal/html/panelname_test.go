package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figures"
)

func floatPage(t *testing.T, described int, count int) string {
	t.Helper()
	pairs := make([]figurePair, count)
	for i := range pairs {
		pairs[i] = figure("figs/p"+string(rune('0'+i))+".pdf", "10")
	}
	if described >= 0 {
		pairs[described].span["alt"] = "A plot."
		pairs[described].span["alt_provenance"] = "source"
	}
	document := figurePaper(pairs...)
	nodes := fetchMap(document, "nodes")
	children := []any{"cap"}
	for i := 0; i < count; i++ {
		id := "n-" + string(rune('0'+i))
		asMap(nodes[id])["type"] = "paragraph"
		children = append(children, id)
	}
	nodes["cap"] = map[string]any{"id": "cap", "type": "float_caption", "children": []any{"cap-text"}}
	nodes["cap-text"] = map[string]any{"id": "cap-text", "type": "paragraph", "children": []any{},
		"content": []any{map[string]any{"type": "text", "text": "Figure 1: Plots."}}}
	nodes["f"] = map[string]any{"id": "f", "type": "figure_float", "children": children}
	displayed, _ := figures.Plan("../../..", document)
	p := testPaper(document, nodes)
	p.figures = displayed
	return p.RenderNode("f")
}

func TestPanelsOfAFloatAreNamedApart(t *testing.T) {
	page := floatPage(t, -1, 3)
	for _, want := range []string{`alt="Figure 1, panel 1 of 3"`, `alt="Figure 1, panel 2 of 3"`, `alt="Figure 1, panel 3 of 3"`} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q in %s", want, page)
		}
	}
}

func TestSingleImageFloatIsNotNumbered(t *testing.T) {
	page := floatPage(t, -1, 1)
	if !strings.Contains(page, `alt="Figure 1"`) {
		t.Errorf("missing %q in %s", `alt="Figure 1"`, page)
	}
	if strings.Contains(page, "panel") {
		t.Errorf("single-image float mentions panels: %s", page)
	}
}

func TestDescribedPanelKeepsItsDescription(t *testing.T) {
	page := floatPage(t, 1, 3)
	for _, want := range []string{`alt="Figure 1, panel 1 of 3"`, `alt="Figure 1, panel 3 of 3"`, `alt="A plot."`} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q in %s", want, page)
		}
	}
	if strings.Contains(page, "panel 2") {
		t.Errorf("described panel is numbered: %s", page)
	}
}
