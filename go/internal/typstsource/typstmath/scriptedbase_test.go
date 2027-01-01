package typstmath

import (
	"strings"
	"testing"
	"time"
)

const (
	upLim = `<mrow><mi mathvariant="normal">l</mi><mi mathvariant="normal">i</mi><mi mathvariant="normal">m</mi></mrow>`
	upEss = `<mrow><mi mathvariant="normal">e</mi><mi mathvariant="normal">s</mi><mi mathvariant="normal">s</mi></mrow>`
	sumI  = `<munder><mo movablelimits="true">∑</mo><mi>i</mi></munder>`
)

// What stands beside, above and below a base, and where one part of a formula ends.
func TestScriptsStandWhereTeXSetsThem(t *testing.T) {
	for _, test := range []struct{ name, mathml, want string }{
		{"a power of a sum with a limit", `<math display="block"><msup>` + sumI + `<mn>2</mn></msup></math>`, `class("normal", sum_i)^2`},
		{"a power of a letter with an index", `<math><msup><msub><mi>T</mi><mi>j</mi></msub><mi>k</mi></msup></math>`, `class("normal", T_j)^k`},
		{"an index of a power", `<math><msub><msup><mi>x</mi><mn>2</mn></msup><mn>1</mn></msub></math>`, `class("normal", x^2)_1`},
		{"both at one letter", `<math><msubsup><mi>x</mi><mn>1</mn><mn>2</mn></msubsup></math>`, `x_1^2`},
		{"no limits in a display", `<math display="block"><msub>` + upLim + `<mi>i</mi></msub></math>`, `scripts(lim)_i`},
		{"an index in a line", `<math><msub>` + upLim + `<mi>i</mi></msub></math>`, `lim_i`},
		{"limits in a display", `<math display="block"><munder>` + upLim + `<mi>i</mi></munder></math>`, `lim_i`},
		{"limits of a name in a line", `<math><munder>` + upEss + `<mi>i</mi></munder></math>`, `"ess"_i`},
		{"limits of two names in a line", `<math><munder><mrow>` + upEss + `<mspace width="0.167em"/>` + upLim + `</mrow><mi>i</mi></munder></math>`, `scripts("ess" thin lim)_i`},
		{"limits of a name in a display", `<math display="block"><munder>` + upEss + `<mi>i</mi></munder></math>`, `limits("ess")_i`},
		{"fixed limits of a name", `<math><munder>` + strings.Replace(upEss, "<mrow", `<mrow movablelimits="false"`, 1) + `<mi>i</mi></munder></math>`, `limits("ess")_i`},
		{"limits of a relation in a line", `<math><munder><mo movablelimits="true">=</mo><mi>i</mi></munder></math>`, `scripts(=)_i`},
		{"limits of a sum in a line", `<math>` + sumI + `</math>`, `sum_i`},
		{"a bracket under a line", `<math><msup><mi>x</mi><mrow><mover><mrow><mo>(</mo><mi>a</mi></mrow><mo>‾</mo></mover><mo>+</mo><mi>b</mi><mo>)</mo></mrow></msup></math>`,
			`x^(overline(\( a) + b \))`},
		{"brackets of a fraction's two parts", `<math><mfrac><mrow><mo>⟦</mo><mi>x</mi></mrow><mrow><mi>y</mi><mo>⟧</mo></mrow></mfrac></math>`, `frac(\⟦ x, y \⟧)`},
		{"brackets with each other", `<math><mfrac><mrow><mo>⟦</mo><mi>x</mi><mo>⟧</mo></mrow><mi>y</mi></mfrac></math>`, `frac(⟦ x ⟧, y)`},
	} {
		if got := strings.TrimSpace((&MathWriter{}).Convert(test.mathml)); got != test.want {
			t.Errorf("%s = %q, want %q", test.name, got, test.want)
		}
	}
}

// A run of spaces with a negative one at its end is measured once and not again from each of its spaces.
func TestALongRunOfSpaces(t *testing.T) {
	mathml := `<math><mi>a</mi>` + strings.Repeat(`<mspace width="0.1em"/>`, 60000) + `<mspace width="-1em"/><mi>b</mi></math>`
	started := time.Now()
	(&MathWriter{}).Convert(mathml)
	if took := time.Since(started); took > 10*time.Second {
		t.Errorf("60,000 spaces took %v", took)
	}
}
