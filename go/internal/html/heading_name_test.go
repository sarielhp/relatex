package html

import (
	"testing"
)

// A heading of rules only is decoration hidden from assistive technology (titlesec's rule after
// a title, papers5 1187; a box before an appendix title, papers4 0919), a heading of formulas only
// is named by its formula (slides 0015), and a heading with text or an image keeps its own name:
// Ace reported the first two as empty-heading.
func TestHeadingsWithoutTextHaveANameOrAreHidden(t *testing.T) {
	rule := map[string]any{"type": "rule", "width_sp": int64(15953254), "height_sp": int64(32768), "depth_sp": int64(0)}
	paper := testPaper(nil, nil)
	ruleHTML := paper.renderSpan(testSpan(rule))
	formula := `<span data-kind="math"><math alttext="n=4"><mi>n</mi><mo>=</mo><mn>4</mn></math></span>`
	supFormula := `<span data-kind="math"><math><msup><mi>𝐿</mi><mi>𝑝</mi></msup></math></span>`
	supAlt := `<span data-kind="math"><math alttext='a &lt; b'><mi>𝑎</mi><mo>&lt;</mo><mi>𝑏</mi></math></span>`
	for _, test := range []struct {
		content []any
		html    string
		want    string
	}{
		{[]any{rule}, ruleHTML, ` aria-hidden="true"`},
		{[]any{map[string]any{"type": "text", "text": " "}, rule}, " " + ruleHTML, ` aria-hidden="true"`},
		{[]any{map[string]any{"type": "math", "node": "m"}}, formula, ` aria-label="n=4"`},
		{[]any{map[string]any{"type": "math", "node": "m"}}, supFormula, ` aria-label="L^p"`},
		{[]any{map[string]any{"type": "math", "node": "m"}}, supAlt, ` aria-label="a &lt; b"`},
		{[]any{map[string]any{"type": "text", "text": "Introduction"}, rule}, "Introduction" + ruleHTML, ""},
		{[]any{map[string]any{"type": "image", "id": "i", "alt": "Growth"}},
			`<svg data-kind="image" aria-label="Growth"><text>axis</text></svg>`, ""},
		{[]any{map[string]any{"type": "image", "id": "i", "alt": "Growth"}, map[string]any{"type": "math", "node": "m"}},
			`<img alt="Growth" src="figs/a.png"/>` + formula, ` aria-label="Growth n=4"`},
		{[]any{map[string]any{"type": "image", "id": "i"}}, `<img alt="" src="figs/a.png">`, ""},
	} {
		if got := headingName(testNode(map[string]any{"type": "heading", "content": test.content}), test.html); got != test.want {
			t.Errorf("headingName(%s) = %q, want %q", test.html, got, test.want)
		}
	}
}
