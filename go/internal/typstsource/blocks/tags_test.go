package blocks

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// \tag*{Rule 1} is what an equation prints behind its formula; a footnote mark set again there is no tag, and words behind another display
// are none.
func TestATagOfWords(t *testing.T) {
	super, equation, other := "super", "equation*", "displaymath"
	word := func(text string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &text} }
	mark := word("∗")
	mark.Script = &super
	in := func(environment *string) *paperdoc.Node {
		return &paperdoc.Node{Type: "display_math", Semantics: &paperdoc.Semantics{Environment: environment}}
	}
	for _, test := range []struct {
		name   string
		node   *paperdoc.Node
		behind []*paperdoc.Span
		want   string
	}{
		{"words", in(&equation), []*paperdoc.Span{word("Rule "), word("1")}, "Rule 1"},
		{"words and a mark", in(&equation), []*paperdoc.Span{mark, word("Rule 1")}, "Rule 1"},
		{"a mark", in(&equation), []*paperdoc.Span{mark}, ""},
		{"another display", in(&other), []*paperdoc.Span{word("if")}, ""},
		{"no environment", &paperdoc.Node{Type: "display_math"}, []*paperdoc.Span{word("if")}, ""},
	} {
		got := ""
		if tag := namedTag(test.node, test.behind); tag != nil {
			got = *tag
		}
		if got != test.want {
			t.Errorf("%s: %q, want %q", test.name, got, test.want)
		}
	}
}
