package html

import (
	"strings"
	"testing"
)

func TestFlushRightRendersGapAndWrapper(t *testing.T) {
	style := map[string]any{"source": "nfss-font-id", "font_name": "LMRoman10-Regular", "encoding": "TU",
		"family": "lmr", "series": "m", "shape": "n", "generic": "serif", "font_id": int64(15), "size_sp": int64(655360)}
	document := map[string]any{
		"root": "doc",
		"nodes": map[string]any{
			"doc": map[string]any{"id": "doc", "type": "document", "children": []any{"p1", "p2", "p3", "h1"}},
			"p1": map[string]any{"id": "p1", "type": "paragraph", "content": []any{
				map[string]any{"type": "text", "text": "A line of text", "style": style},
				map[string]any{"type": "text", "text": "  "},
				map[string]any{"type": "text", "text": "with words at the right.", "style": style},
			}},
			"p2": map[string]any{"id": "p2", "type": "paragraph", "content": []any{
				map[string]any{"type": "text", "text": "Line 1", "style": style},
				map[string]any{"type": "text", "text": "  "},
				map[string]any{"type": "text", "text": "right 1", "style": style},
				map[string]any{"type": "text", "text": " ", "line_break": true},
				map[string]any{"type": "text", "text": "Line 2", "style": style},
			}},
			"p3": map[string]any{"id": "p3", "type": "paragraph", "content": []any{
				map[string]any{"type": "text", "text": "  "},
				map[string]any{"type": "text", "text": "leading spaces only"},
			}},
			"h1": map[string]any{"id": "h1", "type": "heading", "content": []any{
				map[string]any{"type": "text", "text": "1"},
				map[string]any{"type": "text", "text": "  "},
				map[string]any{"type": "text", "text": "Heading"},
			}},
		},
	}
	paper := testPaper(document, nil)

	p1 := paper.RenderNode("p1")
	for _, want := range []string{`data-flush-right`, `<span data-fill-gap data-kind="text">  </span><span data-join="flush-right">`, `>with words at the right.</span></span></p>`} {
		if !strings.Contains(p1, want) {
			t.Errorf("p1 missing %q in %s", want, p1)
		}
	}

	p2 := paper.RenderNode("p2")
	if !strings.Contains(p2, `>right 1</span></span><span data-line-break data-kind="text"> <br></span>`) {
		t.Errorf("p2 did not close flush-right before line break: %s", p2)
	}

	p3 := paper.RenderNode("p3")
	if strings.Contains(p3, "flush-right") || strings.Contains(p3, "data-fill-gap") {
		t.Errorf("p3 leading spaces should not trigger flush-right: %s", p3)
	}

	h1 := paper.RenderNode("h1")
	if strings.Contains(h1, "flush-right") || strings.Contains(h1, "data-fill-gap") {
		t.Errorf("heading should not trigger flush-right: %s", h1)
	}

	for _, rule := range []string{`p[data-flush-right] { display: flow-root; }`, `[data-join="flush-right"] { float: right;`, `[data-fill-gap]::after`} {
		if !strings.Contains(pageStyle, rule) {
			t.Errorf("pageStyle missing %q", rule)
		}
	}
}
