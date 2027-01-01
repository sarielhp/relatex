package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figures"
)

func TestPanelsAreSetOnlyInsideAFloat(t *testing.T) {
	document := figurePaper(figure("figs/a.pdf", "10"), figure("figs/b.pdf", "11"))
	nodes := fetchMap(document, "nodes")
	asMap(nodes["n-0"])["type"] = "paragraph"
	asMap(nodes["n-1"])["type"] = "paragraph"
	nodes["cap"] = map[string]any{"id": "cap", "type": "float_caption", "children": []any{"cap-text"}}
	nodes["cap-text"] = map[string]any{"id": "cap-text", "type": "paragraph", "children": []any{},
		"content": []any{map[string]any{"type": "text", "text": "Figure 3: A plot."}}}
	nodes["f"] = map[string]any{"id": "f", "type": "figure_float", "children": []any{"cap", "n-0", "n-1"}}
	displayed, _ := figures.Plan("../../..", document)
	p := testPaper(document, nodes)
	p.figures = displayed
	if p.panels != nil {
		t.Errorf("panels before float = %v, want nil", p.panels)
	}
	page := p.RenderNode("f")
	if !strings.Contains(page, `<figure id="f"`) {
		t.Errorf("missing figure in %s", page)
	}
	if p.panels != nil {
		t.Errorf("panels after float = %v, want nil", p.panels)
	}
}
