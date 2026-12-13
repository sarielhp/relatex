package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A formula in an author-year citation label (papers2/0320: ABC$^+$24a) prints as math:
// emphasized text is no equation, and the model formula then pairs with nothing.
func TestAuthorYearCitationMathSpanPrintsAsMath(t *testing.T) {
	text := func(s string) *string { return &s }
	exp := &exporter{
		nodes: map[string]*paperdoc.Node{
			"m1": {ID: "m1", MathML: text(`<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mo lspace="0" rspace="0">+</mo></msup></math>`)},
		},
		math:           &mathWriter{},
		citationCalls:  map[string]citationCall{"c1": {id: "c1", keys: []string{"k1"}}},
		citationLabels: map[string]string{},
		labels:         map[string]string{"cite:k1": "k1"},
		labelsMerged:   map[string]bool{},
		placedBefore:   map[string]string{"cite:k1": anchor},
	}
	spans := []*paperdoc.Span{
		{Type: "text", Text: text("ABC")},
		{Type: "math", Node: text("m1")},
		{Type: "text", Text: text("24a")},
	}
	got := exp.citation(spans, "c1")
	for _, want := range []string{`#citeas(<k1>)[`, `$""^(+)$`, `24a]`} {
		if !strings.Contains(got, want) {
			t.Errorf("citation = %q, want it to contain %q", got, want)
		}
	}
	if strings.Contains(got, "#emph[+]") {
		t.Errorf("citation = %q, the formula must not print as emphasized text", got)
	}
}
