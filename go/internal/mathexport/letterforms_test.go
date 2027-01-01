package mathexport

import (
	"strings"
	"testing"
)

// papers2/0482 has 602 ϕ and 403 φ, papers6/1048 the prime ϖ beside π: the two of a pair sounded the same.
func TestVariantLettersAreNamed(t *testing.T) {
	const plain = `<math><mi>𝜙</mi></math>`
	for name, test := range map[string]struct{ letter, other, want string }{
		"beside the plain letter":     {"𝜑", plain, "_variant-phi"},
		"typed upright":               {"φ", plain, "_variant-phi"},
		"in bold":                     {"𝝋", plain, "_bold-variant-phi"},
		"without serifs":              {"𝞅", plain, ""},
		"the plain letter itself":     {"𝜙", `<math><mi>𝜑</mi></math>`, ""},
		"beside another letter":       {"𝜑", `<math><mi>𝜗</mi></math>`, ""},
		"beside a bold plain one":     {"𝜀", `<math><mi>𝝐</mi></math>`, "_variant-epsilon"},
		"a pi that is not the number": {"𝜛", "", "_variant-pi"},
	} {
		root := ParseRaw(`<math><mi>` + test.letter + `</mi></math>`)
		MarkPaperLetters(root, PaperLettersOf([]string{root.String(), test.other}))
		heardWhole(root)
		if got := root.Elements()[0].Get("intent"); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}

func TestTheSun(t *testing.T) {
	for source, want := range map[string]bool{
		`<msub><mi>𝑀</mi><mi>⊙</mi></msub>`:                        true,
		`<msub><mi>𝑀</mi><mrow><mo>⊙</mo></mrow></msub>`:           true,
		`<msub><mo>)</mo><mo>⊙</mo></msub>`:                        false,
		`<msub><mi>𝑀</mi><mrow><mo>⊙</mo><mi>𝑥</mi></mrow></msub>`: false,
	} {
		root := ParseRaw("<math>" + source + "</math>")
		heardWhole(root)
		if got := strings.Contains(root.String(), `intent='_sun'`); got != want {
			t.Errorf("%s: %v", source, got)
		}
	}
}

func TestSeveralRaisedSigns(t *testing.T) {
	for source, want := range map[string]string{
		`<msup><mi>𝑥</mi><mrow><mo>+</mo><mo>+</mo></mrow></msup>`:                                         "_($base,_super,_plus,_plus,_end,_super)",
		`<msubsup><mi>𝑥</mi><mi>𝑖</mi><mrow><mo>+</mo><mo>−</mo></mrow></msubsup>`:                         "_($base,_sub,$low,_super,_plus,_minus,_end,_super)",
		`<msubsup><mi>𝑥</mi><mrow><mspace width="0pt"/></mrow><mrow><mo>+</mo><mo>+</mo></mrow></msubsup>`: "_($base,_super,_plus,_plus,_end,_super)",
		`<msup><mi>𝑥</mi><mo>+</mo></msup>`:                                                                "",
	} {
		if got := namesIn(source); got != want {
			t.Errorf("%s: %q, want %q", source, got, want)
		}
	}
}
