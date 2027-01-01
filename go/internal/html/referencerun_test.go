package html

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A run holds the pieces of one use of a label (and the blanks between them); two uses side by
// side are two links, and a heading's edge ends a run.
func TestReferenceRunEnd(t *testing.T) {
	word := func(s string) *string { return &s }
	use := func(n int64) *int64 { return &n }
	text := &paperdoc.Span{Type: "reference", Text: word("NLS"), Label: word("e"), Target: word("t"), Use: use(1)}
	math := &paperdoc.Span{Type: "math", LinkLabel: word("e"), LinkTarget: word("t"), Use: use(1)}
	next := &paperdoc.Span{Type: "math", LinkLabel: word("e"), LinkTarget: word("t"), Use: use(2)}
	kind := &paperdoc.Span{Type: "reference", Text: word("Problem"), Label: word("e"), Target: word("t")}
	number := &paperdoc.Span{Type: "reference", Text: word(" 4"), Label: word("e"), Target: word("t"), Use: use(2)}
	other := &paperdoc.Span{Type: "reference", Text: word(" 5"), Label: word("f"), Target: word("u"), Use: use(3)}
	lone := &paperdoc.Span{Type: "reference", Text: word("3"), Label: word("e"), Target: word("t")}
	blank := &paperdoc.Span{Type: "text", Text: word(" ")}
	and := &paperdoc.Span{Type: "text", Text: word("and")}
	for _, test := range []struct {
		name    string
		content []*paperdoc.Span
		edge    int
		want    int
	}{
		{"text and formula", []*paperdoc.Span{text, math}, 0, 2},
		{"formula first", []*paperdoc.Span{math, text}, 0, 2},
		{"text around a formula", []*paperdoc.Span{text, math, text}, 0, 3},
		{"two text pieces of a use", []*paperdoc.Span{text, text}, 0, 2},
		{"two formulas and a space", []*paperdoc.Span{math, blank, math}, 0, 3},
		{"a trailing space", []*paperdoc.Span{math, blank, and}, 0, 1},
		{"a word between", []*paperdoc.Span{math, and, math}, 0, 1},
		{"another use", []*paperdoc.Span{math, next}, 0, 1},
		{"the words and the number of nested uses", []*paperdoc.Span{kind, number, kind}, 0, 3},
		{"two numbers of a label", []*paperdoc.Span{number, {Type: "reference", Text: word("4"), Label: word("e"), Target: word("t"), Use: use(3)}}, 0, 1},
		{"words and another label's number", []*paperdoc.Span{kind, other}, 0, 1},
		{"unmarked uses", []*paperdoc.Span{lone, lone}, 0, 1},
		{"across a heading's edge", []*paperdoc.Span{text, math}, 1, 1},
	} {
		if got := referenceRunEnd(test.content, 0, joinRun{boundary: test.edge}); got != test.want {
			t.Errorf("%s: run ends at %d, want %d", test.name, got, test.want)
		}
	}
}
