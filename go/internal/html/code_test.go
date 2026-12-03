package html

import (
	"strings"
	"testing"
)

func codeNodes() map[string]any {
	line := func(id string, spans ...any) map[string]any {
		return map[string]any{"id": id, "type": "paragraph", "children": []any{}, "content": spans}
	}
	bold := map[string]any{"type": "text", "text": "int", "color": "#0000ff"}
	return map[string]any{
		"c":  map[string]any{"id": "c", "type": "code", "children": []any{"l1", "l2"}},
		"l1": line("l1", map[string]any{"type": "text", "text": "1 struct customer {"}),
		"l2": line("l2", map[string]any{"type": "text", "text": "2 "}, bold, map[string]any{"type": "text", "text": " acct;"}),
	}
}

// A listing is one pre whose lines are code elements, one per line, in order, with the printed
// line numbers as text and the runs' own styles (decision 120).
func TestCodeIsPreWithOneCodeElementPerLine(t *testing.T) {
	paper := testPaper(map[string]any{"main_block_order": []any{"l1", "l2"}}, codeNodes())
	got := paper.RenderNode("c")
	if !strings.HasPrefix(got, `<pre id="c" data-structure="code" class="code"><code id="l1" data-block="paragraph" class="code-line">`) ||
		!strings.HasSuffix(got, "</code></pre>") {
		t.Fatalf("code = %s", got)
	}
	if strings.Count(got, "<code ") != 2 || strings.Count(got, "</code>\n<code id=\"l2\"") != 1 {
		t.Errorf("lines = %s", got)
	}
	if !strings.Contains(got, ">1 struct customer {</span>") || !strings.Contains(got, ">int</span>") {
		t.Errorf("text or colour lost: %s", got)
	}
}

// Only lines (paragraph blocks) may sit in a code block.
func TestCodeRefusesOtherChildren(t *testing.T) {
	nodes := codeNodes()
	nodes["l2"] = map[string]any{"id": "l2", "type": "display_math", "children": []any{}, "content": []any{}}
	paper := testPaper(nil, nodes)
	defer func() {
		if recover() == nil {
			t.Error("a display in a code block was written")
		}
	}()
	paper.RenderNode("c")
}

// A float printed between the lines of a listing (the page break gave it that place) is not a
// line and not an error: the listing is written as runs of lines around it (2611.18363).
func TestCodeHoldsAFloatBetweenItsLines(t *testing.T) {
	nodes := codeNodes()
	nodes["c"] = map[string]any{"id": "c", "type": "code", "children": []any{"l1", "f", "l2"}}
	nodes["f"] = map[string]any{"id": "f", "type": "table_float", "children": []any{}, "content": []any{}}
	paper := testPaper(map[string]any{"main_block_order": []any{"l1", "l2"}}, nodes)
	got := paper.RenderNode("c")
	float, first, second := strings.Index(got, `id="f"`), strings.Index(got, `id="l1"`), strings.Index(got, `id="l2"`)
	if !strings.HasPrefix(got, `<div id="c" data-structure="code" class="code-split"><pre class="code"><code id="l1"`) ||
		strings.Count(got, "<pre ") != 2 || float < first || float > second {
		t.Fatalf("code = %s", got)
	}
}

// The page keeps the listing's own fonts: pre and code inherit the font, and long lines wrap.
func TestCodeStyleInheritsTheFont(t *testing.T) {
	if !strings.Contains(pageStyle, "pre.code { font: inherit;") || !strings.Contains(pageStyle, "white-space: pre-wrap") {
		t.Error("code style missing")
	}
}
