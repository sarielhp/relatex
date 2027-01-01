package html

import (
	"strings"
	"testing"
)

// Every element with a class that gets a text font holds letters that font has: the letters of the mathematical alphabets
// keep the font of the formula, and a face only they are printed in gets no rule (decision 227).
func TestAFaceOfMathematicalLettersAloneHasNoRule(t *testing.T) {
	css := func(mathML string) string {
		return testPaper(nil, map[string]any{"n-1": map[string]any{"id": "n-1", "type": "math",
			"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML">` + mathML + `</math>`}}).wordFaceCSS()
	}
	if got := css(`<mtext data-relatex-face="serif bx n">𝐱</mtext>`); got != "" {
		t.Errorf("a letter of an alphabet: %s", got)
	}
	got := css(`<mtext data-relatex-face="serif bx n" class="bold">3 </mtext><mtext data-relatex-face="monospace m n" class="mono">baz</mtext>`)
	for _, want := range []string{"mtext.bold.words-serif,mi.bold.words-serif{font-family:serif;", `mtext.words-mono,mi.words-mono{font-family:"Latin Modern Mono", monospace;`} {
		if !strings.Contains(got, want) {
			t.Errorf("%s lacks %s", got, want)
		}
	}
}
