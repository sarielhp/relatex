package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestProofDisplayQEDAttachesTrailingMarkAndTag(t *testing.T) {
	mark := func(extra ...map[string]any) []any {
		spans := []any{map[string]any{"type": "symbol", "name": "qed_open_square"}}
		for _, s := range extra {
			spans = append(spans, s)
		}
		return spans
	}
	mathNode := func(id string) map[string]any {
		return map[string]any{
			"id": id, "type": "math",
			"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mi>a</mi><mo>=</mo><mi>b</mi></math>`,
		}
	}
	nodes := map[string]any{
		"doc": map[string]any{"id": "doc", "type": "document", "children": []any{"pf1", "pf2", "pf3"}},
		"pf1": map[string]any{"id": "pf1", "type": "proof", "children": []any{"d1", "q1"}},
		"d1":  map[string]any{"id": "d1", "type": "display_math", "content": []any{map[string]any{"type": "math", "node": "m1"}}},
		"m1":  mathNode("m1"),
		"q1":  map[string]any{"id": "q1", "type": "paragraph", "content": mark()},
		"pf2": map[string]any{"id": "pf2", "type": "proof", "children": []any{"d2", "q2"}},
		"d2":  map[string]any{"id": "d2", "type": "display_math", "content": []any{map[string]any{"type": "math", "node": "m2"}}},
		"m2":  mathNode("m2"),
		"q2":  map[string]any{"id": "q2", "type": "paragraph", "content": mark(map[string]any{"type": "text", "text": " (1)"})},
		"pf3": map[string]any{"id": "pf3", "type": "proof", "children": []any{"ul1"}},
		"ul1": map[string]any{"id": "ul1", "type": "unordered_list", "children": []any{"li1"}},
		"li1": map[string]any{"id": "li1", "type": "list_item", "children": []any{"d3", "q3"}},
		"d3":  map[string]any{"id": "d3", "type": "display_math", "content": []any{map[string]any{"type": "math", "node": "m3"}}},
		"m3":  mathNode("m3"),
		"q3":  map[string]any{"id": "q3", "type": "paragraph", "content": mark()},
	}
	doc := map[string]any{"root": "doc", "nodes": nodes, "main_block_order": []any{"d1", "q1", "d2", "q2", "d3", "q3"}}
	html := testPaper(doc, nodes).RenderNode("doc")

	if !strings.Contains(html, `<div id="d1" data-block="display_math" class="display_math" data-qed-line="mark">`) ||
		!strings.Contains(html, `<p id="q1" data-block="paragraph" class="paragraph" data-qed-mark="mark"><span data-kind="symbol" data-name="qed_open_square"`) {
		t.Fatalf("expected unnumbered display to mark d1/q1 pair, got:\n%s", html)
	}
	if !strings.Contains(html, `</div><p id="q1"`) {
		t.Fatalf("expected q1 to remain a direct sibling after d1:\n%s", html)
	}
	if !strings.Contains(html, `<div id="d2" data-block="display_math" class="display_math" data-qed-line="tag">`) ||
		!strings.Contains(html, `<p id="q2" data-block="paragraph" class="paragraph" data-qed-mark="tag">`) {
		t.Fatalf("expected tagged display to mark d2/q2 pair, got:\n%s", html)
	}
	if !strings.Contains(html, `<div id="d3" data-block="display_math" class="display_math" data-qed-line="mark">`) ||
		!strings.Contains(html, `<p id="q3" data-block="paragraph" class="paragraph" data-qed-mark="mark">`) {
		t.Fatalf("expected list-item display to mark d3/q3 pair, got:\n%s", html)
	}
	for _, id := range []string{"q1", "q2", "q3"} {
		if count := strings.Count(html, `id="`+id+`"`); count != 1 {
			t.Fatalf("expected id=%s once, got %d in:\n%s", id, count, html)
		}
	}
}

func TestProofQEDTrailingDoesNotAttachOrdinaryText(t *testing.T) {
	nodes := map[string]any{
		"doc": map[string]any{"id": "doc", "type": "document", "children": []any{"pf", "d2", "q2"}},
		"pf":  map[string]any{"id": "pf", "type": "proof", "children": []any{"d1", "q1"}},
		"d1": map[string]any{"id": "d1", "type": "display_math", "content": []any{
			map[string]any{"type": "math", "node": "m1"},
		}},
		"m1": map[string]any{"id": "m1", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mi>x</mi></math>`},
		"q1": map[string]any{"id": "q1", "type": "paragraph", "content": []any{
			map[string]any{"type": "symbol", "name": "qed_open_square"},
			map[string]any{"type": "text", "text": " which completes the case."},
		}},
		"d2": map[string]any{"id": "d2", "type": "display_math", "content": []any{
			map[string]any{"type": "math", "node": "m2"},
		}},
		"m2": map[string]any{"id": "m2", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mi>y</mi></math>`},
		"q2": map[string]any{"id": "q2", "type": "paragraph", "content": []any{
			map[string]any{"type": "symbol", "name": "qed_open_square"},
		}},
	}
	doc := map[string]any{"root": "doc", "nodes": nodes, "main_block_order": []any{"d1", "q1", "d2", "q2"}}
	html := testPaper(doc, nodes).RenderNode("doc")
	if strings.Contains(html, "data-qed-line") {
		t.Fatalf("did not expect data-qed-line on ordinary text or outside proof:\n%s", html)
	}
}

func TestProofAndTheoremPageStyleRules(t *testing.T) {
	for _, want := range []string{
		`.proof { display: flow-root;`,
		`.theorem > [role="doc-pagebreak"]:first-child + *`,
		`.display_math[data-qed-line]`,
		`.display_math[data-qed-line][data-aligned-row]`,
		`.display_math[data-qed-line="below"]`,
		`p[data-qed-mark="below"]`,
		`.display_math[data-qed-line="mark"]:has(> [data-kind="text"]:first-child)`,
	} {
		if !strings.Contains(pageStyle, want) {
			t.Errorf("pageStyle missing %s", want)
		}
	}
}

func TestProofDisplayQEDBelowTrailingTag(t *testing.T) {
	mathNode := func(id string) map[string]any {
		return map[string]any{
			"id": id, "type": "math",
			"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mi>a</mi><mo>=</mo><mi>b</mi></math>`,
		}
	}
	nodes := map[string]any{
		"doc": map[string]any{"id": "doc", "type": "document", "children": []any{"pf1", "pf2"}},
		"pf1": map[string]any{"id": "pf1", "type": "proof", "children": []any{"d1", "q1"}},
		"d1": map[string]any{"id": "d1", "type": "display_math", "content": []any{
			map[string]any{"type": "math", "node": "m1"},
			map[string]any{"type": "text", "text": "(2)"},
		}},
		"m1": mathNode("m1"),
		"q1": map[string]any{"id": "q1", "type": "paragraph", "content": []any{
			map[string]any{"type": "symbol", "name": "qed_open_square"},
		}},
		"pf2": map[string]any{"id": "pf2", "type": "proof", "children": []any{"d2", "q2"}},
		"d2": map[string]any{"id": "d2", "type": "display_math", "content": []any{
			map[string]any{"type": "text", "text": "(1)"},
			map[string]any{"type": "math", "node": "m2"},
		}},
		"m2": mathNode("m2"),
		"q2": map[string]any{"id": "q2", "type": "paragraph", "content": []any{
			map[string]any{"type": "symbol", "name": "qed_open_square"},
		}},
	}
	doc := map[string]any{"root": "doc", "nodes": nodes, "main_block_order": []any{"d1", "q1", "d2", "q2"}}
	html := testPaper(doc, nodes).RenderNode("doc")

	if !strings.Contains(html, `<div id="d1" data-block="display_math" class="display_math" data-qed-line="below">`) ||
		!strings.Contains(html, `<p id="q1" data-block="paragraph" class="paragraph" data-qed-mark="below">`) {
		t.Fatalf("expected trailing-tag display to place QED below d1/q1, got:\n%s", html)
	}
	if !strings.Contains(html, `<div id="d2" data-block="display_math" class="display_math" data-qed-line="mark">`) ||
		!strings.Contains(html, `<p id="q2" data-block="paragraph" class="paragraph" data-qed-mark="mark">`) {
		t.Fatalf("expected leading-tag (leqno) display to keep QED on d2/q2 line, got:\n%s", html)
	}
}

// amsart's end mark is text in the document (papers3/0853); a box among words is none.
func TestProofEndMarkAsText(t *testing.T) {
	text := func(value string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &value} }
	for want, content := range map[string][]*paperdoc.Span{
		"mark": {text("□")},
		"tag":  {text("□"), text(" (1)")},
		"":     {text("□ is a box")},
	} {
		if got := qedTrailingKind(&paperdoc.Node{Type: "paragraph", Content: content}); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
