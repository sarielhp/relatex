package front

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// A paragraph that begins with an author's address and goes on, in another font too, is a sentence and stays where it is.
func TestAMailLineHoldsNothingBehindItsAddress(t *testing.T) {
	text := func(words string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &words} }
	for _, test := range []struct {
		spans []*paperdoc.Span
		want  bool
	}{
		{[]*paperdoc.Span{text("∗"), text("alice@example.org")}, true},
		{[]*paperdoc.Span{text("∗"), text("alice@example.org"), text(" ")}, true},
		{[]*paperdoc.Span{text("alice@example.org"), text(" is obsolete.")}, false},
		{[]*paperdoc.Span{text("alice@example.org is obsolete.")}, false},
	} {
		if _, ok := marksBefore(&core.Ctx{}, &paperdoc.Node{Content: test.spans}, "alice@example.org"); ok != test.want {
			t.Errorf("%d spans: a mail line %v, want %v", len(test.spans), ok, test.want)
		}
	}
}
