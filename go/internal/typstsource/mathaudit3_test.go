package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/blocks"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
)

func equationExporter() *testWriter {
	return seeded(hosted(core.DocFacts{Document: &paperdoc.Document{Labels: map[string]*paperdoc.Label{"eq:a": {Number: new("1")}}}}, &testWriter{}), core.LabelState{Numbers: map[string]string{}, Placed: map[string]string{}, Names: map[string]string{"eq:a": "eq:a"}})
}

// papers5/1190, papers6/0785: the numbering carries the parentheses ("(1.3)" in the paper), so the reference leaves them
// off (relatex-setup) and the source's own parentheses are the only ones printed: LaTeX's "(1.3)"
// for \eqref, "1.3" for \ref, never "((1.3))".
func TestEquationReferencesPrintLatexParentheses(t *testing.T) {
	e := equationExporter()
	tag := "(1)"
	blocks.Equation(e.ctx, core.Env{}, "x", &blocks.Tag{Text: tag}, "eq:a")
	e.ctx.Labels.BeginPass()
	for printed, want := range map[string]string{"1": typstinline.RefMark("eq:a"), "(1)": "(" + typstinline.RefMark("eq:a") + ")"} {
		got := typstinline.Reference(e.ctx, &paperdoc.Span{Type: "reference", Text: &printed, Label: new("eq:a")})
		if got != want {
			t.Errorf("reference %q = %q, want %q", printed, got, want)
		}
	}
	printed := "Eq. 1"
	if got := typstinline.Reference(e.ctx, &paperdoc.Span{Type: "reference", Text: &printed, Label: new("eq:a")}); !strings.Contains(got, "#link(<eq:a>)[Eq. 1]") {
		t.Errorf("unrelated printed text = %q, want a link carrying it", got)
	}
}
