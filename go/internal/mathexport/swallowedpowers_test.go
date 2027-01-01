package mathexport

import (
	"strings"
	"testing"
)

// Heard before: "e raised to the fraction with numerator x squared; and denominator 2; power", without the minus.
func TestExponentsThatLoseTheirFirstWordsAreNamed(t *testing.T) {
	const (
		half    = `<mfrac><msup><mi>𝑥</mi><mn>2</mn></msup><mn>2</mn></mfrac>`
		root    = `<msqrt><mi>𝑥</mi></msqrt>`
		minus   = `<mo>−</mo>`
		plain   = "_($base,_raised,_to,$high,_power)"
		bracket = "_(_open,_paren,$body,_close,_paren,_raised,_to,$high,_power)"
	)
	power := func(base, raised string) string { return `<msup>` + base + `<mrow>` + raised + `</mrow></msup>` }
	for name, form := range map[string]struct{ body, want string }{
		"a fraction":       {power(`<mi>𝑒</mi>`, minus+half), plain},
		"a root":           {power(`<mn>2</mn>`, `<mi>𝑛</mi>`+minus+root), plain},
		"bars":             {power(`<mn>2</mn>`, minus+`<mo>|</mo><mi>𝐶</mi><mo>|</mo>`), plain},
		"a sum":            {power(`<mi>𝑒</mi>`, minus+`<munder><mo>∑</mo><mi>𝑖</mi></munder><mi>𝑥</mi>`), plain},
		"behind an index":  {`<msubsup><mi>𝑥</mi><mi>𝑖</mi><mrow>` + minus + half + `</mrow></msubsup>`, "_($base,_sub,$low,_raised,_to,$high,_power)"},
		"one in the other": {power(`<mi>𝑒</mi>`, power(`<mi>𝑒</mi>`, minus+half)), plain + " " + plain},
		"brackets":         {testOpen + `<mi>𝑎</mi><mo>+</mo><mi>𝑏</mi>` + power(testShut, minus+half), bracket},
		"a power of a log": {power(`<mn>2</mn>`, minus+`<msup><mi>log</mi><mn>2</mn></msup><mi>𝑛</mi>`), plain},
		"a lone integral":  {power(`<mi>𝑒</mi>`, minus+`<mo>∫</mo><mi>𝑓</mi>`), plain},
		"behind bars": {`<mrow><mo stretchy="false">|</mo><mi>𝑞</mi>` + power(`<mo stretchy="false">|</mo>`, minus+half) + `</mrow>`,
			"_(_absolute,_value,_of,$body,_end,_absolute,_value,_raised,_to,$high,_power)"},
		"behind two pairs of bars":        {`<mrow><mo>|</mo><mi>𝑝</mi><mo>|</mo><mo>|</mo><mi>𝑞</mi>` + power(`<mo>|</mo>`, minus+half) + `</mrow>`, ""},
		"a log of a letter with an index": {power(`<mi>𝑒</mi>`, "<mi>𝑚</mi><mi>log</mi><mo>\u2061</mo><msub><mi>𝜌</mi><mn>1</mn></msub>"), plain},
		"a log of a letter":               {power(`<mi>𝑒</mi>`, "<mi>𝑚</mi><mi>log</mi><mo>\u2061</mo><mi>𝜌</mi>"), ""},
		"a power of a letter":             {power(`<mi>𝑒</mi>`, minus+`<msup><mi>𝑥</mi><mi>𝑘</mi></msup>`), ""},
		"no word before":                  {power(`<mi>𝑒</mi>`, half), ""},
		"a minus in the part":             {power(`<mi>𝑒</mi>`, `<mfrac><mrow>`+minus+root+`</mrow><mn>2</mn></mfrac>`), ""},
		"a short fraction":                {power(`<mi>𝑒</mi>`, minus+`<mfrac><mi>𝑥</mi><mn>2</mn></mfrac>`), ""},
		"a letter":                        {power(`<mi>𝑒</mi>`, minus+`<mi>𝑥</mi>`), ""},
		"a sum's bound":                   {`<msubsup><mo>∑</mo><mi>𝑖</mi><mrow><mi>𝑛</mi>` + minus + half + `</mrow></msubsup><mi>𝑥</mi>`, ""},
	} {
		if got := namesIn(form.body); got != form.want {
			t.Errorf("%s: %q, want %q", name, got, form.want)
		}
	}
}

// Heard before: "1 mu".
func TestBracketsInATableHaveARowInside(t *testing.T) {
	const minus = `<mo lspace="0" rspace="0">−</mo>`
	cell := func(inside string) string {
		return `<mtable><mtr><mtd><mrow>` + testOpen + inside + testShut + `</mrow></mtd></mtr></mtable>`
	}
	const braced = `<mtable><mtr><mtd><mrow><mo stretchy="false">{</mo><mi>𝑎</mi><mo lspace="0" rspace="0">,</mo><mi>𝑏</mi><mo stretchy="false">}</mo></mrow></mtd></mtr></mtable>`
	for body, rows := range map[string]int{
		braced: 1,
		cell(`<mn>1</mn>` + minus + `<mi>𝛿</mi>`): 1,
		cell(`<mi>𝑡</mi>`):                        0,
		cell(`<mo>−</mo><mi>𝛿</mi>`):              0, // the sign would take another space
		cell(`<mi>𝑎</mi><mo stretchy="false">)</mo><mo stretchy="false">(</mo><mi>𝑏</mi>`): 0,
		// the closing bracket with an index, in a longer row
		`<mtable><mtr><mtd><mrow><mn>2</mn>` + testOpen + `<mi>𝑝</mi>` + minus + `<mi>𝑞</mi><msub>` + testShut + `<mi>𝐻</mi></msub></mrow></mtd></mtr></mtable>`: 1,
		`<mrow>` + testOpen + `<mn>1</mn>` + minus + `<mi>𝛿</mi>` + testShut + `</mrow>`:                                                                         0,
	} {
		root := ParseRaw(`<math>` + body + `</math>`)
		before := strings.Count(root.String(), "<mrow")
		heardWhole(root)
		if got := strings.Count(root.String(), "<mrow") - before; got != rows {
			t.Errorf("%s: %d new rows, want %d", body, got, rows)
		}
	}
}
