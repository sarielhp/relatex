package mathexport

import (
	"strings"
	"testing"
)

func TestBarsAreSaidAsWhatTheyAre(t *testing.T) {
	const norm, dot, bar = `<mo stretchy="false">‖</mo>`, `<mo>⋅</mo>`, `<mo stretchy="false">|</mo>`
	const large = `<mo minsize="1.2em" maxsize="1.2em" stretchy="true">|</mo>`
	const boxed = `<mpadded voffset="0pt"><mrow>` + large + `<mspace/></mrow></mpadded>` // \big|
	const zero, one = `<mrow><mi>𝑥</mi><mo>=</mo><mn>0</mn></mrow>`, `<mrow><mi>𝑥</mi><mo>=</mo><mn>1</mn></mrow>`
	at := func(body, low string) string { return "<msub><mrow>" + body + large + "</mrow>" + low + "</msub>" }
	between := func(low, high string) string {
		return "<msubsup><mrow><mi>𝑓</mi>" + large + "</mrow>" + low + high + "</msubsup>"
	}
	for marks, want := range map[string]string{
		norm + dot + norm: `_(_norm,_of,_dot)`,
		`<mi>𝐶</mi>` + norm + dot + `<msub>` + norm + `<mi>𝑋</mi></msub>`:       `_(_norm,_of,_dot,_sub,$low)`,
		norm + `<mspace width="1pt"/>` + dot + norm:                             `_(_norm,_of,_dot)`,
		bar + dot + `<msub>` + bar + `<mrow><mo>−</mo><mn>1</mn></mrow></msub>`: `_(_absolute,_value,_of,_dot,_sub,$low,_end,_sub)`,
		norm + dot + `<msup>` + norm + `<mn>2</mn></msup>`:                      "",
		bar + `<mi>𝑎</mi>` + bar + dot + bar + `<mi>𝑏</mi>` + bar:               "",
		boxed + `<mi>𝑎</mi>` + boxed + dot + bar + `<mi>𝑏</mi>` + bar:           "",
		boxed + `<mi>𝑎</mi>` + boxed + `<mi>𝑥</mi>` + boxed + dot + boxed:       `_(_absolute,_value,_of,_dot)`,
		at(`<mfrac><mi>𝑑</mi><mi>𝑥</mi></mfrac><mi>𝑓</mi>`, zero):               `_($body,_evaluated,_at,$low)`,
		at(`<mi>𝑓</mi>`, `<mrow><mi>𝑈</mi><mo>∩</mo><mi>𝑉</mi></mrow>`):         `_($body,_restricted,_to,$low)`,
		at(large+`<mi>𝑓</mi>`, `<mi>𝑝</mi>`):                                    "",
		at(`<mi>𝑓</mi><mo>+</mo>`, zero):                                        "",
		between(`<mn>0</mn>`, `<mn>1</mn>`):                                     `_($body,_evaluated,_at,$high,_minus,_the,_same,_expression,_evaluated,_at,$low)`,
		between(zero, one):                                                      `_($body,_evaluated,_at,$high,_minus,_the,_same,_expression,_evaluated,_at,$low)`,
		between(`<mrow><mo>−</mo><mi>∞</mi></mrow>`, `<mi>∞</mi>`):              `_($body,_evaluated,_at,$high,_minus,_the,_same,_expression,_evaluated,_at,$low)`,
		between(`<mi>𝑎</mi>`, `<mn>2</mn>`):                                     "",
		between(`<mi>𝑈</mi>`, `<mi>𝑛</mi>`):                                     "",
	} {
		if got := namesIn(marks); got != want {
			t.Errorf("%s:\n got %q\nwant %q", marks, got, want)
		}
	}
}

// ⟨a|A|b⟩, heard before as "a, the absolute value of cap a, b".
func TestAnOperatorStandsBetweenStates(t *testing.T) {
	// \bigl⟨a\bigl|A\bigr|b\bigr⟩ has every sign in a box.
	const grown = `<mrow><mo lspace="0" rspace="0" stretchy="true" minsize="1.2em" maxsize="1.2em">|</mo><mspace/></mrow>`
	const open, shut, bar = `<mo stretchy="false">⟨</mo>`, `<mo stretchy="false">⟩</mo>`, `<mo lspace="0" rspace="0" stretchy="false">|</mo>`
	for inside, want := range map[string]int{
		`<mi>a</mi>` + bar + `<mi>A</mi>` + bar + `<mi>b</mi>`:                                                                                    2,
		`<mi>x</mi><mo>+</mo>` + bar + `<mi>y</mi>` + bar + `<mi>b</mi>`:                                                                          0,
		bar + `<mi>y</mi>` + bar + `<mi>b</mi>`:                                                                                                   0,
		`<mi>a</mi>` + bar + `<mi>A</mi>` + bar + `<mo>+</mo><mi>b</mi>`:                                                                          0,
		`<mi>a</mi>` + bar + `<mi>A</mi>` + bar + `<mi>B</mi>` + bar + `<mi>b</mi>`:                                                               0,
		`<mi>a</mi>` + bar + `<mrow>` + bar + `<mi>A</mi>` + bar + `</mrow><mi>b</mi>`:                                                            0,
		`<mi>a</mi><mo>|</mo><mfrac><mi>A</mi><mi>B</mi></mfrac><mo>|</mo><mi>b</mi>`:                                                             0,
		`<mi>a</mi>` + bar + `<mi>A</mi><mrow>` + testOpen + `<mi>x</mi>` + testShut + `</mrow>` + bar + `<mi>b</mi>`:                             2,
		`<mi>P</mi><mo>(</mo><mi>x</mi>` + bar + `<mi>y</mi><msup><mo>)</mo><mn>2</mn></msup>` + bar + `<mi>c</mi>`:                               1,
		`<mo>(</mo><mi>a</mi>` + bar + `<mi>b</mi><msup><mo>)</mo><mn>2</mn></msup>` + bar + `<mi>c</mi>`:                                         1,
		`<mpadded><mrow><mo>(</mo><mspace/></mrow></mpadded><mi>a</mi>` + bar + `<mi>b</mi><mrow><mo>)</mo><mspace/></mrow>` + bar + `<mi>c</mi>`: 1,
		`<mo>[</mo><mn>0</mn>` + bar + `<mi>f</mi>` + bar + `<mn>1</mn><mo>)</mo>`:                                                                0,
		`<mi>a</mi>` + grown + `<mi>A</mi>` + grown + `<mi>b</mi>`:                                                                                2,
		`<mi>a</mi>` + bar + `<mo>−</mo><mi>A</mi>` + bar + `<mi>b</mi>`:                                                                          0,
	} {
		root := ParseRaw(`<math><mrow>` + open + inside + shut + `</mrow></math>`)
		heardWhole(root)
		if got := strings.Count(root.String(), `intent='bar'`) + strings.Count(root.String(), `intent="bar"`); got != want {
			t.Errorf("%s: %d bars, want %d: %s", inside, got, want, root)
		}
	}
}
