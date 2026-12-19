package typstmath

import (
	"os"
	"strings"
	"testing"
)

// bmFixture: a formula as the collector records it (testdata/bm: \bm under mathptmx at 10pt
// from case 20261217-m2-math-tokens; 11pt and 12pt, each with a subscript, from the
// document.json of build/relatex convert on main).
func bmFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/bm/" + name + ".mml")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

// M9: bm.sty's poor man's bold (three overstruck copies) prints as one bold symbol, at every
// recorded size and in a script, and compiles to the model's bold glyph.
func TestBmOverstrikeFoldsToOneBoldSymbol(t *testing.T) {
	convertAndCompile(t, [][3]string{
		{bmFixture(t, "sigma-10pt"), `bold(Sigma) in bb(R)^(3 times 3)`, "𝚺∈ℝ3×3"},
		{bmFixture(t, "mu-10pt"), `bold(mu)`, "𝝁"},
		{bmFixture(t, "sigma-11pt"), `bold(Sigma)`, "𝚺"},
		{bmFixture(t, "mu-12pt"), `bold(mu)`, "𝝁"},
		{bmFixture(t, "mu-script-12pt"), `x_bold(mu)`, "𝑥𝝁"},
		{bmFixture(t, "mu-script-11pt"), `x_bold(mu)`, "𝑥𝝁"},
	})
}

// Near misses: the same recorded shape with one thing wrong is no overstrike and prints
// its copies as before.
func TestBmOverstrikeNearMissesStayCopies(t *testing.T) {
	mu := bmFixture(t, "mu-10pt")
	const kern = `<mspace width="0.221pt"/>`
	const raise = `voffset="0.332053pt"`
	secondKern := strings.LastIndex(mu, kern)
	cases := map[string]string{
		// The kerns differ.
		"unequal kerns": mu[:secondKern] + `<mspace width="0.250pt"/>` + mu[secondKern+len(kern):],
		// The middle copy is not raised: two unrelated zero-width runs with gaps between.
		"middle not raised": strings.Replace(mu, raise, `voffset="0.000000pt"`, 1),
		// Raised, but not by 1.5 kerns (0.3315pt): 0.002pt beyond, past the recording precision.
		"raise off": strings.Replace(mu, raise, `voffset="0.333500pt"`, 1),
		// Raised a hair low: 0.0008pt under 1.5 kerns, just past the 0.00075pt the
		// three-decimal kern allows.
		"raise just off": strings.Replace(mu, raise, `voffset="0.330700pt"`, 1),
		// The first copy is raised too.
		"first raised": strings.Replace(mu, `<mpadded depth="2.246519pt" height="4.916560pt" width="0.000000pt">`, `<mpadded depth="2.246519pt" height="4.916560pt" voffset="0.332053pt" width="0.000000pt">`, 1),
		// The last copy is raised.
		"last raised": strings.Replace(mu, `<mpadded depth="2.246519pt" height="4.916560pt" width="6.814290pt"><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mrow><mi>𝜇</mi></mrow></mpadded></mpadded></math>`,
			`<mpadded depth="2.246519pt" height="4.916560pt" voffset="0.332053pt" width="6.814290pt"><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mrow><mi>𝜇</mi></mrow></mpadded></mpadded></math>`, 1),
		// The last copy is an \rlap too (zero width): no copy is set in full.
		"no full copy": strings.Replace(mu, `<mpadded depth="2.246519pt" height="4.916560pt" width="6.814290pt"><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mrow><mi>𝜇</mi></mrow></mpadded></mpadded></math>`,
			`<mpadded depth="2.246519pt" height="4.916560pt" width="0.000000pt"><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mrow><mi>𝜇</mi></mrow></mpadded></mpadded></math>`, 1),
		// The last copy is another symbol.
		"other symbol": strings.Replace(mu, `<mrow><mi>𝜇</mi></mrow></mpadded></mpadded></math>`, `<mrow><mi>𝜈</mi></mrow></mpadded></mpadded></math>`, 1),
	}
	for name, mathml := range cases {
		if mathml == mu {
			t.Fatalf("%s: the fixture edit did not apply", name)
		}
		if got := (&MathWriter{}).Convert(mathml); strings.Contains(got, "bold(") {
			t.Errorf("%s: folded to %q", name, got)
		}
	}
	// Inside the precision: 0.0006pt over 1.5 kerns still folds.
	convertMathml(t, strings.Replace(mu, raise, `voffset="0.332100pt"`, 1), `bold(mu)`)
	// An author's own repeat (\Sigma\Sigma\Sigma) is three symbols.
	convertMathml(t, mathOpen+`<mi mathvariant="normal">Σ</mi><mi mathvariant="normal">Σ</mi><mi mathvariant="normal">Σ</mi></math>`, `Sigma Sigma Sigma`)
}
