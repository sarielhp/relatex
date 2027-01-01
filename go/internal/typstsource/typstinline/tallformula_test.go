package typstinline

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// A formula with a fraction, a matrix or cases in running text keeps clear of the next line (papers5/1352); other formulas, displays
// and headings stay plain.
func TestTallFormula(t *testing.T) {
	ctx := &core.Ctx{Doc: core.DocFacts{Nodes: map[string]*paperdoc.Node{"head": {Type: "heading"}, "text": {Type: "paragraph"}}}}
	for _, test := range []struct{ owner, formula, want string }{
		{"text", "$x stretch(\\}, size: #1.293em)_(n = 1)$", "#ltd-tall[$x stretch(\\}, size: #1.293em)_(n = 1)$]"},
		{"text", "$stretch(\\(, size: #1.293em) x_1$", "$stretch(\\(, size: #1.293em) x_1$"},
		{"text", "$g = frac(a, b)$", "#ltd-tall[$g = frac(a, b)$]"},
		{"none", "$( mat(1, 2) )$", "#ltd-tall[$( mat(1, 2) )$]"},
		{"text", "$a + b$", "$a + b$"},
		{"text", "$ frac(a, b) $", "$ frac(a, b) $"},
		{"head", "$frac(a, b)$", "$frac(a, b)$"},
	} {
		if got := tallFormula(ctx, test.owner, test.formula); got != test.want {
			t.Errorf("%s in %s: got %s, want %s", test.formula, test.owner, got, test.want)
		}
	}
}
