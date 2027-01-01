package mathexport

import (
	"strings"
	"testing"
)

// TestSmallestRootAtEverySize locks what is under a root whose sign would depend on the size of the letters in pixels: a part of its depth is not
// counted, so that the sign is the smallest one and the room behind it is right (papers/0051). What surely fits or surely does not is left alone.
func TestSmallestRootAtEverySize(t *testing.T) {
	cases := []struct {
		name, body string
		trimmed    bool
	}{
		{"a letter with both ends", `<mi>𝑗</mi>`, true},
		{"a name", `<mrow><mi>log</mi><mi>𝑛</mi></mrow>`, true},
		{"a deep letter behind a digit", `<mrow><mn>1</mn><mo>−</mo><mi>𝑦</mi></mrow>`, true},
		{"a comma", `<mrow><mn>2</mn><mo>,</mo><mn>3</mn></mrow>`, true},
		{"an index", `<msub><mi>𝑑</mi><mi>𝑖</mi></msub>`, true},
		{"a deep index", `<msub><mi>𝑥</mi><mi>𝑗</mi></msub>`, true},
		{"a small letter", `<mi>𝑛</mi>`, false},
		{"a digit", `<mn>2</mn>`, false},
		{"a square", `<msup><mi>𝑥</mi><mn>2</mn></msup>`, false},
		{"a fraction", `<mfrac><mn>1</mn><mn>2</mn></mfrac>`, false},
	}
	for _, test := range cases {
		got := project(t, `<msqrt>`+test.body+`</msqrt>`)
		if strings.Contains(got, trimDepth) != test.trimmed {
			t.Errorf("%s: trimmed %v, want %v: %s", test.name, !test.trimmed, test.trimmed, got)
		}
		if test.trimmed && !strings.Contains(got, afterLowRoot) {
			t.Errorf("%s has not the room of the smallest root: %s", test.name, got)
		}
	}
}

// The bar over a small j touched it at 5 of 24 heights between two pixels: in a script it has the whole pixel, whatever its own style says.
func TestTheBarOfAScriptHasItsPixel(t *testing.T) {
	for _, script := range []string{"msub", "msup", "msubsup"} {
		for _, rule := range []string{script + " > * + mover > mo[style*='Accents Narrow']", script + " > * + * mover > mo[style*='Accents Narrow']"} {
			if !strings.Contains(scriptBarStyle, rule) {
				t.Errorf("no rule %s", rule)
			}
		}
	}
	if !strings.Contains(NarrowFamily, "Accents Narrow") || !strings.Contains(SignRoomStyle, scriptBarStyle) {
		t.Error("the rule does not reach the page or its accents")
	}
}
