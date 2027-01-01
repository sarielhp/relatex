package mathexport

import (
	"strings"
	"testing"
)

func TestABarInABracketThatClosesInTheNextLine(t *testing.T) {
	const x, more = `<mi>𝑥</mi>`, `<mo>∈</mo><mi>𝑆</mi><mo>,</mo>`
	for name, one := range map[string]struct{ inside, want string }{
		"set":              {`<mo>{</mo>` + x + `<mo>|</mo><mi>𝑔</mi>` + more, "such-that"},
		"probability":      {`<mi>𝑃</mi><mo>(</mo>` + x + `<mo>|</mo><mi>𝑔</mi>` + more, "given"},
		"density":          {`<mi>𝑝</mi><mo>(</mo>` + x + `<mo>|</mo>`, "given"},
		"no name":          {`<mo>(</mo>` + x + `<mo>|</mo><mi>𝑔</mi>` + more, ""},
		"a number":         {`<mi>𝑃</mi><mo>(</mo><mn>2</mn><mo>|</mo><mi>𝑔</mi>` + more, ""},
		"a length":         {`<mo>{</mo>` + x + `<mo>|</mo><mi>𝑔</mi><mo>|</mo>` + more, ""},
		"no bracket":       {x + `<mo>|</mo><mi>𝑔</mi>` + more, ""},
		"closed before it": {`<mo>{</mo>` + x + `<mo>}</mo><mo>|</mo><mi>𝑔</mi>`, ""},
		"a colon":          {`<mo>{</mo><mi>𝑑</mi><mo>:</mo><mi>𝑑</mi><mo>∣</mo><mi>𝑛</mi><mo>,</mo>`, ""},
	} {
		root := ParseRaw("<math><mrow>" + one.inside + "</mrow></math>")
		got := ""
		for _, node := range root.Elements()[0].Elements() {
			if among(signOf(node), "|∣") {
				got = openBarName(node)
			}
		}
		if got != one.want {
			t.Errorf("%s: %q, want %q", name, got, one.want)
		}
	}
}

func TestThreeDotsTypedOneBehindTheOther(t *testing.T) {
	const dot = `<mo>⋅</mo>`
	for inside, want := range map[string]int{
		dot + dot + dot: 3,
		`<mi>𝑎</mi><mo>×</mo>` + dot + dot + dot + `<mo>×</mo><mi>𝑏</mi>`:               3,
		`<mi>𝑎</mi>` + dot + dot + `<mi>𝑏</mi>`:                                         0,
		`<mi>𝑎</mi><mrow intent="dot-dot-dot">` + dot + dot + dot + `</mrow><mi>𝑏</mi>`: 0,
		dot + dot + dot + dot + `<mi>𝑏</mi>`:                                            0,
	} {
		root := ParseRaw("<math><mrow>" + inside + "</mrow></math>")
		heardWhole(root)
		if got := strings.Count(root.String(), "intent='dot'"); got != want {
			t.Errorf("%s: %d dots, want %d", root.String(), got, want)
		}
	}
}
