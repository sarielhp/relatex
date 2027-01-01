package typstsource

import (
	"strings"
	"testing"
)

// A standard class with the fleqn option sets a numbered equation as a line of text, its number at the right edge
// (papers2/0487); a paragraph that only holds a formula and a number, or an equation with other words, stays text.
func TestNumberedEquationSetAsALine(t *testing.T) {
	const line = "#h(1fr) (17)"
	for name, test := range map[string]struct {
		kind, before, after string
		want                int
	}{
		"equation":             {"equation", " ", " (17)", 1},
		"a sentence":           {"paragraph", " ", " (17)", 0},
		"words before it":      {"equation", "where ", " (17)", 0},
		"no number after it":   {"equation", " ", " holds", 0},
		"nothing but formulas": {"equation", " ", " ", 0},
	} {
		equation := paragraphOf("eq", "")
		equation["semantics"] = map[string]any{"kind": test.kind}
		equation["content"] = []any{map[string]any{"type": "text", "text": test.before}, mathSpan("m"), map[string]any{"type": "text", "text": test.after}}
		document := testDocument([]map[string]any{equation}, []map[string]any{markNode("m", "5")}, nil)
		if output, _ := renderTest(t, document); strings.Count(output, line) != test.want {
			t.Errorf("%s: the number stands at the edge %d times, want %d:\n%s", name, strings.Count(output, line), test.want, output)
		}
	}
}

// A paragraph that is one formula in display style alone is a line of its own without the indent of a paragraph (ntheorem's display); one
// in text style, two formulas or words beside it stay a paragraph.
func TestDisplayAloneInAParagraph(t *testing.T) {
	const line = "#block(width: 100%, spacing: ltd-room)["
	display := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mstyle displaystyle="true"><mi>x</mi></mstyle></math>`
	for name, test := range map[string]struct {
		mathML  string
		content []any
		want    int
	}{
		"a display":    {display, []any{map[string]any{"type": "text", "text": " "}, mathSpan("m")}, 1},
		"text style":   {strings.Replace(display, "true", "false", 1), []any{mathSpan("m")}, 0},
		"two formulas": {display, []any{mathSpan("m"), mathSpan("m")}, 0},
		"words":        {display, []any{map[string]any{"type": "text", "text": "where "}, mathSpan("m")}, 0},
	} {
		paragraph, formula := paragraphOf("p", ""), markNode("m", "5")
		paragraph["content"], formula["mathml"] = test.content, test.mathML
		if output, _ := renderTest(t, testDocument([]map[string]any{paragraph}, []map[string]any{formula}, nil)); strings.Count(output, line) != test.want {
			t.Errorf("%s: %d lines, want %d:\n%s", name, strings.Count(output, line), test.want, output)
		}
	}
}
