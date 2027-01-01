package mathexport

import (
	"strings"
	"testing"
)

const primeStyle = "font-family:&apos;L2D Math Accents Narrow&apos;,&quot;Latin Modern Math&quot;, &quot;STIX Two Math&quot;, math"

func primeMath(body string) string {
	return `<math xmlns="http://www.w3.org/1998/Math/MathML">` + body + `</math>`
}

// TestScriptPrimeStyle: only a token of primes in a script takes the narrow font; one in the
// base or the text row keeps the math font.
func TestScriptPrimeStyle(t *testing.T) {
	cases := []struct {
		name, body string
		want       int
	}{
		{"single", `<msup><mi>x</mi><mo>′</mo></msup>`, 1},
		{"script mrow", `<msup><mi>x</mi><mrow><mo>′</mo><mo>′</mo></mrow></msup>`, 2},
		{"reversed", `<msup><mo>=</mo><mo>‶</mo></msup>`, 1},
		{"composed", `<msubsup><mi>x</mi><mi>i</mi><mo>″</mo></msubsup>`, 1},
		{"triple as mi", `<munderover><mi>x</mi><mi>i</mi><mi>‴</mi></munderover>`, 1},
		{"quadruple", `<msup><mi>x</mi><mo>⁗</mo></msup>`, 1},
		{"reversed", `<msup><mi>x</mi><mo>‵</mo></msup>`, 1},
		{"nested script mrow", `<msup><mi>x</mi><mrow><mrow><mo>″</mo></mrow></mrow></msup>`, 1},
		{"text row", `<mi>x</mi><mo>′</mo>`, 0},
		{"base prime", `<msup><mo>′</mo><mi>x</mi></msup>`, 0},
		{"not only primes", `<msup><mi>x</mi><mo>′+</mo></msup>`, 0},
	}
	for _, c := range cases {
		got := Project(ParsePaper(primeMath(c.body)))
		if count := strings.Count(got, primeStyle); count != c.want {
			t.Errorf("%s: %d styled primes, want %d: %s", c.name, count, c.want, got)
		}
	}
}

func primeDocument(body string) map[string]any {
	return map[string]any{"nodes": map[string]any{
		"m1": map[string]any{"type": "math", "mathml": primeMath(body)},
	}}
}

// TestAccentFontShipsForScriptPrimes: a script prime ships the narrow font without any accent;
// a text-row or base prime alone does not.
func TestAccentFontShipsForScriptPrimes(t *testing.T) {
	for _, body := range []string{
		`<msup><mi>x</mi><mo>′</mo></msup>`,
		`<msup><mi>x</mi><mrow><mo>′</mo><mo>′</mo></mrow></msup>`,
		`<munderover><mi>H</mi><mi>i</mi><mo>″</mo></munderover>`,
	} {
		if !AccentFontUsed(primeDocument(body)) {
			t.Errorf("script prime %s does not ship the font", body)
		}
	}
	for _, body := range []string{
		`<mi>x</mi><mo>′</mo>`,
		`<msup><mo>′</mo><mi>x</mi></msup>`,
	} {
		if AccentFontUsed(primeDocument(body)) {
			t.Errorf("prime outside a script %s ships the font", body)
		}
	}
}
