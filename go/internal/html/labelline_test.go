package html

import (
	"strings"
	"testing"
)

// A label on a line of its own before a formula of an alignment (papers6/0519): the display's first line holds the label's glyphs.
func TestLabelOnALineOfItsOwn(t *testing.T) {
	text := func(words string) map[string]any { return map[string]any{"type": "text", "text": words} }
	inline := map[string]any{"type": "math", "node": "k"}
	formula := map[string]any{"type": "math", "node": "f"}
	nodes := func(environment string, runs ...[]any) map[string]any {
		var flow []any
		for _, run := range runs {
			flow = append(flow, run)
		}
		return map[string]any{
			"doc": map[string]any{"id": "doc", "type": "document", "children": []any{"d"}},
			"k":   map[string]any{"id": "k", "type": "math", "mathml": `<math><semantics><mi>κ</mi><annotation>\kappa</annotation></semantics></math>`},
			"f":   map[string]any{"id": "f", "type": "math", "mathml": `<math display="block"><mi>a</mi></math>`},
			"d": map[string]any{"id": "d", "type": "display_math", "content": []any{text(" ("), inline, text(" rule fi) (2)"), formula},
				"semantics": map[string]any{"kind": "equation", "environment": environment}, "provenance": map[string]any{"flow": flow}},
		}
	}
	// "(κrulefi)(2)" is twelve characters, eleven glyphs with the ligature.
	own := []any{int64(5), int64(1), int64(12)}
	next := []any{int64(6), int64(1), int64(3)}
	for name, test := range map[string]struct {
		environment string
		runs        [][]any
		want        bool
	}{
		"own line":          {"alignat*", [][]any{own, next}, true},
		"beside the line":   {"align", [][]any{{int64(5), int64(1), int64(15)}, next}, false},
		"one line":          {"align", [][]any{own}, false},
		"not an alignment":  {"equation", [][]any{own, next}, false},
		"with a ligature":   {"align", [][]any{{int64(5), int64(1), int64(11)}, next}, true},
		"other line length": {"align", [][]any{{int64(5), int64(1), int64(9)}, next}, false},
	} {
		doc := map[string]any{"root": "doc", "main_block_order": []any{"d"}}
		p := testPaper(doc, nodes(test.environment, test.runs...))
		if got := p.labelLine(p.doc.Nodes["d"]); got != test.want {
			t.Errorf("%s: label line %v", name, got)
		}
		if got := strings.Contains(p.equationNumberCSS(), "data-label-line"); got != test.want {
			t.Errorf("%s: rule for it %v", name, got)
		}
		if got := strings.Contains(p.alignedRowMark("d", p.doc.Nodes["d"]), "data-label-line"); got != test.want {
			t.Errorf("%s: mark %v", name, got)
		}
	}
}
