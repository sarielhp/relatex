package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
)

// A formula in an author-year citation label (papers2/0320: ABC$^+$24a) prints as math:
// emphasized text is no equation, and the model formula then pairs with nothing.
func TestAuthorYearCitationMathSpanPrintsAsMath(t *testing.T) {
	text := func(s string) *string { return &s }
	exp := seeded(hosted(core.DocFacts{Nodes: map[string]*paperdoc.Node{
		"m1": {ID: "m1", MathML: text(`<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mo lspace="0" rspace="0">+</mo></msup></math>`)},
	}}, &testWriter{}), core.LabelState{Names: map[string]string{"\x00cite:k1": "k1"}, Merged: map[string]bool{}, Before: map[string]string{"\x00cite:k1": markup.Anchor}})
	exp.ctx.Citations = core.NewCitations(map[string]core.CitationCall{"c1": {ID: "c1", Keys: []string{"k1"}}}, nil)
	spans := []*paperdoc.Span{
		{Type: "text", Text: text("ABC")},
		{Type: "math", Node: text("m1")},
		{Type: "text", Text: text("24a")},
	}
	got := typstinline.Citation(exp.ctx, spans, "c1")
	for _, want := range []string{`#citeas(<k1>)[`, `$""^(+)$`, `24a]`} {
		if !strings.Contains(got, want) {
			t.Errorf("citation = %q, want it to contain %q", got, want)
		}
	}
	if strings.Contains(got, "#emph[+]") {
		t.Errorf("citation = %q, the formula must not print as emphasized text", got)
	}
}
