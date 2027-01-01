package typstheadings

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// A chapter heading starts a new page when LaTeX printed it on a later page than the
// content before it: odd-page break on an odd page of a two-sided setup, plain break on
// an even one or in a one-sided setup (openany chapters), none otherwise.
func TestChapterHeadingPageBreak(t *testing.T) {
	chapter, section := "chapter", "section"
	for _, test := range []struct {
		name, counter string
		pages         map[string][]int
		oneSided      bool
		want          string
	}{
		{"odd new page", chapter, map[string][]int{"p": {4}, "h": {5}}, false, "#pagebreak(to: \"odd\")"},
		{"even new page", chapter, map[string][]int{"p": {3}, "h": {4}}, false, "#pagebreak()"},
		{"odd after gap", chapter, map[string][]int{"p": {5}, "h": {9}}, false, "#pagebreak(to: \"odd\")"},
		{"same page", chapter, map[string][]int{"p": {5}, "h": {5}}, false, ""},
		{"no preceding page", chapter, map[string][]int{"h": {5}}, false, ""},
		{"not printed", chapter, nil, false, ""},
		{"one-sided odd page", chapter, map[string][]int{"p": {4}, "h": {5}}, true, "#pagebreak()"},
		{"a part with its own page", "part", map[string][]int{"p": {4}, "h": {6}, "b": {7}}, true, "#pagebreak()"},
		{"a part above text", "part", map[string][]int{"p": {4}, "h": {6}, "b": {6}}, true, ""},
		{"not a chapter", section, map[string][]int{"p": {4}, "h": {5}}, false, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			counter := test.counter
			nodes := map[string]*paperdoc.Node{
				"p": {ID: "p", Type: "paragraph"},
				"h": {ID: "h", Type: "heading", Semantics: &paperdoc.Semantics{Counter: &counter}},
				"b": {ID: "b", Type: "paragraph"},
			}
			doc := &paperdoc.Document{Nodes: nodes, MainBlockOrder: []string{"p", "h", "b"}}
			ctx := core.New(core.DocFacts{Document: doc, Nodes: nodes}, nil)
			ctx.Page.Printed = pagesetup.NewPrintedPages(test.pages)
			ctx.Page.TwoSided = !test.oneSided
			if got := chapterBreak(ctx, "h", 1); got != test.want {
				t.Errorf("chapterBreak = %q, want %q", got, test.want)
			}
		})
	}
}
