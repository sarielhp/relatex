package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The line of the names ends inside "T. Grant" (papers6/0418): it runs on. A line that ends between two names stays.
func TestALineEndInsideAName(t *testing.T) {
	style := &paperdoc.Style{}
	text := func(words string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &words, Style: style} }
	raised := func(words string) *paperdoc.Span {
		return &paperdoc.Span{Type: "text", Text: &words, Style: style, Script: new("super")}
	}
	for name, test := range map[string]struct {
		content []*paperdoc.Span
		want    []string
	}{
		"inside a name":     {[]*paperdoc.Span{text("Z. Fisk,"), raised("2"), text(" T."), lineEndSpan(), text("Grant,"), raised("1")}, []string{"Z. Fisk,", "2", " T. Grant,", "1"}},
		"behind a mark":     {[]*paperdoc.Span{text("T."), lineEndSpan(), text("Grant,"), raised("2"), lineEndSpan(), text("Z. Fisk")}, []string{"T. Grant,", "2", " Z. Fisk"}},
		"between two":       {[]*paperdoc.Span{text("Z. Fisk,"), lineEndSpan(), text("T. Grant")}, []string{"Z. Fisk,", " ", "T. Grant"}},
		"behind an address": {[]*paperdoc.Span{text("J. Wagle"), lineEndSpan(), text("of one house")}, []string{"J. Wagle", " ", "of one house"}},
		"behind a surname":  {[]*paperdoc.Span{text("T. Grant"), lineEndSpan(), text("Irvine")}, []string{"T. Grant", " ", "Irvine"}},
	} {
		document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{"p": {ID: "p", Type: "paragraph", Content: test.content}}}
		document.Frontmatter = &frontpage.Frontmatter{Authors: []frontpage.Author{{Name: "Z. Fisk"}, {Name: "T. Grant"}, {Name: "J. Wagle of one house"}}}
		joinBrokenNames(document)
		got := []string{}
		for _, span := range document.Nodes["p"].Content {
			got = append(got, *span.Text)
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}
