// suite: unit
package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The number of an entry that touches its title gets its space back, but only where a heading has that number and that title.
func TestTheNumberOfAContentsEntryStandsApartFromItsTitle(t *testing.T) {
	heading := func(number, text string) *paperdoc.Node {
		kind := "heading"
		return &paperdoc.Node{Type: "heading", Content: []*paperdoc.Span{{Type: "text", Text: &text}},
			Semantics: &paperdoc.Semantics{Kind: &kind, HeadingParts: &paperdoc.HeadingParts{Number: number}}}
	}
	for _, test := range []struct {
		spans []string
		want  string
	}{
		{[]string{"23.10Exercises", "  ", "454"}, "23.10 Exercises  454"},
		{[]string{"VIII", "Data structures", "  ", "563"}, "VIII Data structures  563"},
		{[]string{"23.10 Exercises", "  ", "454"}, "23.10 Exercises  454"},
		{[]string{"23.1", "0Exercises", " 454"}, "23.10 Exercises 454"},
		{[]string{"243D printing 7"}, "24 3D printing 7"},
		{[]string{"23.10Others 454"}, "23.10Others 454"},
		{[]string{"IVory towers 9"}, "IVory towers 9"},
	} {
		entry := &paperdoc.Node{Type: "paragraph"}
		for _, text := range test.spans {
			entry.Content = append(entry.Content, &paperdoc.Span{Type: "text", Text: &text})
		}
		doc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{"e": entry, "a": heading("23.10", "23.10 Exercises"),
			"b": heading("VIII", "Part VIII Data structures"), "c": heading("24", "24 3D printing"), "d": heading("IV", "Part IV Randomized algorithms"),
			"f": heading("23.1", "23.1 Paths")}}
		numbersApart(doc, map[string]bool{"e": true})
		if got := spansText(entry.Content); got != test.want {
			t.Errorf("%q, want %q", got, test.want)
		}
	}
}
