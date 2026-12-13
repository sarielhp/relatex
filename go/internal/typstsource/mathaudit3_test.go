package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The Typst audit 2 math defects (plans/status/typst-audit2-2026-12-11), from the real MathML of
// the stored models.

// papers4/1065: \dot{\bar{\Omega}} is a mover over an mstyle holding a mover over phantom mspaces.
func TestNestedPhantomAccentsKeepBothAccents(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mi mathvariant="normal">Δ</mi><mrow><mover><mstyle displaystyle="true" scriptlevel="0"><mover><mrow><mspace depth="0.000000pt" height="6.918498pt" width="4.953653pt"/><mspace width="1.660pt"/></mrow><mo>¯</mo></mover></mstyle><mo>˙</mo></mover><mspace width="-6.614pt"/></mrow><mi mathvariant="normal">Ω</mi></mrow></math>`,
		`Delta dot(macron(Omega))`)
	// A single accent is unchanged.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mover><mrow><mspace depth="0.000000pt" height="4.289457pt" width="5.693919pt"/><mspace width="0.553pt"/></mrow><mo>˙</mo></mover><mspace width="-0.553pt"/></mrow><mi>𝑥</mi></math>`,
		`dot(x)`)
}

// papers2/0408: N{=}2 reaches the model as one mi "N=" followed by the number.
func TestBracedRelationInAnIdentifierIsKept(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝑁=</mi><mn>2</mn></math>`, `N = 2`)
	// Refusal: a letter with a combining accent stays one identifier.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝑥</mi></math>`, `x`)
}

func equationExporter() *exporter {
	return &exporter{equations: newSeries("(%s)"), labelNumbers: map[string]string{}, placed: map[string]string{},
		labels:   map[string]string{"eq:a": "eq:a"},
		document: &paperdoc.Document{Labels: map[string]*paperdoc.Label{"eq:a": {Number: new("1")}}}}
}

// papers5/1190, papers6/0785: the numbering carries the parentheses ("(1.3)" in the paper), so the reference leaves them
// off (relatex-setup) and the source's own parentheses are the only ones printed: LaTeX's "(1.3)"
// for \eqref, "1.3" for \ref, never "((1.3))".
func TestEquationReferencesPrintLatexParentheses(t *testing.T) {
	e := equationExporter()
	tag := "(1)"
	e.equation("x", &tag, "eq:a")
	e.placedBefore = e.placed
	for printed, want := range map[string]string{"1": refMark("eq:a"), "(1)": "(" + refMark("eq:a") + ")"} {
		got := e.reference(&paperdoc.Span{Type: "reference", Text: &printed, Label: new("eq:a")})
		if got != want {
			t.Errorf("reference %q = %q, want %q", printed, got, want)
		}
	}
	printed := "Eq. 1"
	if got := e.reference(&paperdoc.Span{Type: "reference", Text: &printed, Label: new("eq:a")}); !strings.Contains(got, "#link(<eq:a>)[Eq. 1]") {
		t.Errorf("unrelated printed text = %q, want a link carrying it", got)
	}
}

// papers4/1065: \mathbf{r} is the bold upright 𝐫, which Typst's bold(r) would set bold italic; the
// bold italic 𝒓 (\boldsymbol) keeps bold(r).
func TestBoldUprightLettersStayUpright(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝐫</mi></math>`, `bold(upright(r))`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝒓</mi></math>`, `bold(r)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi mathvariant="bold">H</mi></math>`, `bold(upright(H))`)
}
