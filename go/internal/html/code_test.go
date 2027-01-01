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

// A display in a listing is a fault of the reading, not a reason to write no page (books/0001): it stands between
// the lines where it is printed.
func TestCodeKeepsAForeignBlockBetweenItsLines(t *testing.T) {
	nodes := codeNodes()
	nodes["c"] = map[string]any{"id": "c", "type": "code", "children": []any{"l1", "d", "l2"}}
	nodes["d"] = map[string]any{"id": "d", "type": "display_math", "children": []any{}, "content": []any{}}
	got := testPaper(map[string]any{"main_block_order": []any{"l1", "d", "l2"}}, nodes).RenderNode("c")
	display, first, second := strings.Index(got, `id="d"`), strings.Index(got, `id="l1"`), strings.Index(got, `id="l2"`)
	if strings.Count(got, "<pre ") != 2 || first < 0 || display < first || second < display {
		t.Fatalf("code = %s", got)
	}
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

// The strip of colour behind a line TeX broke begins in the middle of the line and is as wide as the print's: it ends at the edge of
// the listing and doesn't widen the page (papers3/0639).
func TestListingEndsTheStripsBehindItsLines(t *testing.T) {
	if !strings.Contains(pageStyle, "padding-left: 4rem; overflow-x: clip; white-space: pre-wrap; }") {
		t.Error("the listing lets its strips out")
	}
}

// A listing with a strip of one colour and one width behind every line is one panel of the colour; with a line without one, or boxes of
// the width of their words, it is none.
func TestCodeOnStripsOfOneColourIsAPanel(t *testing.T) {
	strip := func(color string, width int64) map[string]any {
		return map[string]any{"type": "rule", "color": color, "width_sp": width, "height_sp": int64(435_812), "depth_sp": int64(186_779),
			"margin_left_sp": int64(0), "margin_right_sp": -width}
	}
	for name, test := range map[string]struct {
		strips []map[string]any
		want   bool
	}{
		"even":        {[]map[string]any{strip("#e6e6e6", 22_609_920), strip("#e6e6e6", 22_609_920)}, true},
		"one line":    {[]map[string]any{strip("#e6e6e6", 22_609_920)}, false},
		"two colours": {[]map[string]any{strip("#e6e6e6", 22_609_920), strip("#ffe6e6", 22_609_920)}, false},
		"boxes":       {[]map[string]any{strip("#e6e6e6", 6_553_600), strip("#e6e6e6", 9_830_400)}, false},
	} {
		nodes := codeNodes()
		for at, painted := range test.strips {
			line := nodes[[]string{"l1", "l2"}[at]].(map[string]any)
			line["content"] = append([]any{painted}, line["content"].([]any)...)
		}
		got := testPaper(map[string]any{"main_block_order": []any{"l1", "l2"}}, nodes).RenderNode("c")
		if strings.Contains(got, `class="code" style="background:var(--fill-e6e6e6,transparent) content-box">`) != test.want {
			t.Errorf("%s: %s", name, got)
		}
	}
}
