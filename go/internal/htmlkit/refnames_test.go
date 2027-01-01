package htmlkit

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestAPageNumberIsNamedByNoKind(t *testing.T) {
	number := func(text string) *string { return &text }
	names := NewReferenceNames(&paperdoc.Document{Nodes: map[string]*paperdoc.Node{"f": {Type: "figure_float"}},
		Labels: map[string]*paperdoc.Label{"l": {Target: "f", Counter: "figure", Number: number("8.2")}, "i": {Target: "f", Counter: "figure", Number: number("iv")}}})
	cases := []struct{ label, text, want string }{{"l", "81", ""}, {"l", "xii", ""}, {"l", "8.2", "Figure 8.2"}, {"l", "2", "Figure 2"},
		{"l", "8.2b", "Figure 8.2b"}, {"l", "this one", "Figure this one"}, {"l", "c", "Figure c"}, {"l", "𝑖", "Figure 𝑖"}, {"i", "iv", "Figure iv"}, {"i", "7", ""}}
	for _, c := range cases {
		if got := names.Name(c.text, c.label, "f", "see "); got != c.want {
			t.Errorf("%s %q: got %q, want %q", c.label, c.text, got, c.want)
		}
	}
}

func TestFormulaLinkNames(t *testing.T) {
	names := NewReferenceNames(&paperdoc.Document{Nodes: map[string]*paperdoc.Node{"f": {Type: "figure_float"}},
		Labels: map[string]*paperdoc.Label{"l": {Target: "f", Counter: "figure"}}})
	cases := map[string]string{"4.1": "Figure 4.1", "Figure4.1": "Figure 4.1", "Figure 4.1": "Figure 4.1", "the figure": "the figure"}
	for text, want := range cases {
		if got := names.FormulaLink("l", "f", text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

// "Figure 1" and "Table 1" are two links heard as "1" out of their sentences; the one Section 2 is said by its sentence.
func TestANumberOfTwoThingsIsNamedInEverySentence(t *testing.T) {
	reference := func(text, target string) *paperdoc.Span {
		return &paperdoc.Span{Type: "reference", Text: &text, Target: &target, Label: &target}
	}
	names := NewReferenceNames(&paperdoc.Document{
		Nodes: map[string]*paperdoc.Node{"f": {Type: "figure_float"}, "t": {Type: "table_float"}, "s": {Type: "heading"},
			"p": {Type: "paragraph", Content: []*paperdoc.Span{reference("1", "f"), reference("(1)", "t"), reference("2", "s"), reference("2", "s")}}},
		Labels: map[string]*paperdoc.Label{"f": {Target: "f", Counter: "figure"}, "t": {Target: "t", Counter: "table"}, "s": {Target: "s", Counter: "section"}}})
	for _, c := range []struct{ text, target, previous, want string }{{"1", "f", "see Figure ", "Figure 1"}, {"1", "t", "Table ", "Table 1"},
		{"2", "s", "Section ", ""}, {"2", "s", "see ", "Section 2"}, {"Figure 1", "f", "", ""}} {
		if got := names.Name(c.text, c.target, c.target, c.previous); got != c.want {
			t.Errorf("%q after %q: got %q, want %q", c.text, c.previous, got, c.want)
		}
	}
}
