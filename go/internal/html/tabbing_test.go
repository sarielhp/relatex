package html

import (
	"strings"
	"testing"
)

func TestTabbingCellsRenderAtTabStops(t *testing.T) {
	span := func(text string) map[string]any { return map[string]any{"type": "text", "text": text} }
	nodes := map[string]any{
		"root": map[string]any{"id": "root", "type": "document", "children": []any{"p1", "p2", "p3", "c1"}},
		"p1":   map[string]any{"id": "p1", "type": "paragraph", "content": []any{span("3a."), span("\t\t"), span("If can refine")}},
		"p2":   map[string]any{"id": "p2", "type": "paragraph", "content": []any{span("\u2003\u2003"), span("0."), span("\t"), span("If")}},
		"p3":   map[string]any{"id": "p3", "type": "paragraph", "content": []any{span("A"), span("\t"), span("B"), span("\t\t"), span("C")}},
		"c1":   map[string]any{"id": "c1", "type": "code", "children": []any{"cp1"}},
		"cp1":  map[string]any{"id": "cp1", "type": "paragraph", "content": []any{span("x"), span("\t"), span("y")}},
	}
	paper := testPaper(map[string]any{"root": "root", "block_order": []any{"p1", "p2", "p3", "cp1"}, "main_block_order": []any{"p1", "p2", "p3", "cp1"}}, nodes)
	out := paper.Render()
	for _, want := range []string{
		`span[data-join="tab"] { display: inline-block; max-width: 100%; white-space: pre-wrap; vertical-align: baseline; }`,
		`span[data-tab-gap] { white-space: normal; }`,
		`<span data-join="tab" style="min-width:3.75em"><span data-kind="text">3a.</span></span><span data-tab-gap data-kind="text">` + "\t\t" + `</span><span data-kind="text">If can refine</span>`,
		`<span data-kind="text">` + "\u2003\u2003" + `</span><span data-join="tab" style="min-width:1.75em"><span data-kind="text">0.</span></span><span data-tab-gap data-kind="text">` + "\t" + `</span><span data-kind="text">If</span>`,
		`<span data-join="tab" style="min-width:1.75em"><span data-kind="text">A</span></span><span data-tab-gap data-kind="text">` + "\t" + `</span><span data-join="tab" style="min-width:3.75em"><span data-kind="text">B</span></span><span data-tab-gap data-kind="text">` + "\t\t" + `</span><span data-kind="text">C</span>`,
		`<code id="cp1" data-block="paragraph" class="code-line"><span data-kind="text">x</span><span data-kind="text">` + "\t" + `</span><span data-kind="text">y</span></code>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered HTML missing %q\nin:\n%s", want, out)
		}
	}
}
