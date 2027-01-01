package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// tagPaper is a paper with a display "d" that a verified label targets and an inline formula "t"
// printed as its tag.
func tagPaper(tag string) (*Paper, *paperdoc.Node) {
	p := testPaper(map[string]any{}, map[string]any{
		"d": map[string]any{"type": "display_math"},
		"t": map[string]any{"type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML">` + tag + `</math>`},
	})
	p.focusTargets = map[string]bool{"d": true}
	open, shut, id := "(", ")", "t"
	node := p.node("d")
	node.Content = []*paperdoc.Span{{Type: "text", Text: &open}, {Type: "math", Node: &id}, {Type: "text", Text: &shut}}
	return p, node
}

// A formula as a tag is named by its linear form, so the name never states another number.
func TestEquationNameOfMathTag(t *testing.T) {
	for tag, want := range map[string]string{
		`<mfrac><mn>1</mn><mn>2</mn></mfrac>`:              "Equation (1/2)",
		`<msup><msqrt><mn>2</mn></msqrt><mi>n</mi></msup>`: "Equation (√(2)^n)",
		`<msub><mi>E</mi><mn>1</mn></msub>`:                "Equation (E_1)",
	} {
		p, node := tagPaper(tag)
		if got, attr := p.equationGroup("d", node), ` role="group" aria-label="`+want+`"`; got != attr {
			t.Errorf("%s: %q, want %q", tag, got, attr)
		}
	}
}

// No linked display stays without a name, whatever it prints.
func TestLinkedDisplayAlwaysNamed(t *testing.T) {
	p, node := tagPaper(`<mn>1</mn>`)
	node.Content = nil
	if got := p.equationGroup("d", node); got != ` role="group" aria-label="Equation"` {
		t.Errorf("display without a tag: %q", got)
	}
	for _, row := range []struct {
		cells        []string
		beside, want string
	}{
		{nil, "", "Equation"},
		{nil, " .", "Equation"},
		{nil, "B", "Equation B"},
		{nil, "Eq.\u00a0A", "Eq. A"},
		{nil, "Equilibrium", "Equation Equilibrium"},
		{[]string{"(Eqn 2)"}, "", "(Eqn 2)"},
		{[]string{"(1)", "(2)"}, "", "Equations (1), (2)"},
		{[]string{"( 1/2 )"}, "", "Equation (1/2)"},
	} {
		if got := equationName(row.cells, row.beside); got != row.want {
			t.Errorf("equationName(%q, %q) = %q, want %q", row.cells, row.beside, got, row.want)
		}
	}
}

// A link to an equation tagged in math is named by its content, the linear form, with the MathML
// hidden and no aria-label; any other formula link keeps its aria-label and its MathML exposed.
func TestFormulaLinkNamedByContent(t *testing.T) {
	target, label, id := "d", "l", "t"
	span := &paperdoc.Span{Type: "math", Node: &id, LinkTarget: &target, LinkLabel: &label}
	for tag, want := range map[string]string{`<mfrac><mn>1</mn><mn>2</mn></mfrac>`: "1/2", `<msub><mi>E</mi><mn>1</mn></msub>`: "E_1"} {
		p, _ := tagPaper(tag)
		got := p.formulaLink(span, "<math></math>")
		for _, part := range []string{`<span aria-hidden="true"><math></math></span><span data-link-name style="`, `">` + want + `</span></a>`} {
			if !strings.Contains(got, part) || strings.Contains(got, "aria-label") {
				t.Errorf("%s: %q, want %q and no aria-label", tag, got, part)
			}
		}
	}
	p, _ := tagPaper(`<mn>3</mn>`)
	if got := p.formulaLink(span, "<math></math>"); !strings.Contains(got, `aria-label="`) || strings.Contains(got, "aria-hidden") {
		t.Errorf("a printed number: %q", got)
	}
}
