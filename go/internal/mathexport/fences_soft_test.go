package mathexport

import (
	"strings"
	"testing"
)

const leftRight = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>G</mi><mrow>` +
	`<mo fence="true" lspace="0" rspace="0" symmetric="true">(</mo>%s` +
	`<mo fence="true" lspace="0" rspace="0" symmetric="true">)</mo></mrow></math>`

func TestOrdinaryFencesAreNotStretchy(t *testing.T) {
	html := ProjectPage(ParsePaper(strings.Replace(leftRight, "%s", "<mi>m</mi><msup><mi>x</mi><mn>2</mn></msup>", 1)), map[string]any{}, nil)
	if got := strings.Count(html, "stretchy='false'"); got != 2 {
		t.Errorf("want both fences not stretchy, got %d in %s", got, html)
	}
}

// A browser stretches a bar at the ends of a row only; \middle sets it between two parts.
func TestTheBarOfMiddleStretchesInATallRow(t *testing.T) {
	const bar = `<mo fence="true" lspace="0" rspace="0" symmetric="true">|</mo>`
	const fraction = "<mfrac><mi>m</mi><mi>n</mi></mfrac>"
	for content, want := range map[string]int{fraction + bar + "<mi>x</mi>": 1, "<mi>m</mi>" + bar + "<mi>x</mi>": 0, fraction + `<mo stretchy="false">|</mo><mi>x</mi>`: 0} {
		html := ProjectPage(ParsePaper(strings.Replace(leftRight, "%s", content, 1)), map[string]any{}, nil)
		if got := strings.Count(html, "stretchy='true'"); got != want {
			t.Errorf("%s: %d stretched, want %d: %s", content, got, want, html)
		}
	}
}

func TestTallFencesStayStretchy(t *testing.T) {
	for _, content := range []string{"<mfrac><mi>m</mi><mi>n</mi></mfrac>", "<mo>∑</mo><mi>m</mi>",
		`<mpadded width="30pt" height="16pt" depth="11pt"><mi>m</mi></mpadded>`,
		`<mspace depth="0.2em" height="26.566667pt" width="0pt"/>`} {
		html := ProjectPage(ParsePaper(strings.Replace(leftRight, "%s", content, 1)), map[string]any{}, nil)
		if strings.Contains(html, "stretchy") {
			t.Errorf("tall content %s lost its stretchy fences: %s", content, html)
		}
	}
}

func TestFencesAroundAHighExponentStayStretchy(t *testing.T) {
	pair := func(content string) string {
		return `<mrow><mo fence="true" lspace="0" rspace="0" symmetric="true">(</mo>` + content + `<mo fence="true" lspace="0" rspace="0" symmetric="true">)</mo></mrow>`
	}
	for name, test := range map[string]struct {
		content string
		soft    int
	}{
		"(V_T^2)":                   {"<msubsup><mi>𝑉</mi><mi>𝑇</mi><mn>2</mn></msubsup>", 2},
		"(V_{(d,1^{i-1})})":         {`<msub><mi>𝑉</mi><mrow><mo stretchy="false">(</mo><mi>𝑑</mi><mo>,</mo><msup><mn>1</mn><mrow><mi>𝑖</mi><mo>−</mo><mn>1</mn></mrow></msup><mo stretchy="false">)</mo></mrow></msub>`, 4},
		"nested pairs with scripts": {pair("<mi>𝑤</mi><mo>−</mo><msub>" + pair("<msubsup><mi>𝑋</mi><mi>𝑇</mi><mo>−</mo></msubsup>") + "<mo>+</mo></msub>"), 2},
		"(φ_{i_1})":                 {"<msub><mi>𝜑</mi><msub><mi>𝑖</mi><mn>1</mn></msub></msub>", 2},
		"(e^{α(x−V^{Φ_0})})":        {"<msup><mi>𝑒</mi><mrow><mi>𝛼</mi>" + pair("<mi>𝑥</mi><mo>−</mo><msup><mi>𝑉</mi><msub><mi>Φ</mi><mn>0</mn></msub></msup>") + "</mrow></msup>", 2},
	} {
		html := ProjectPage(ParsePaper(strings.Replace(leftRight, "%s", test.content, 1)), map[string]any{}, nil)
		if got := strings.Count(html, "stretchy='false'"); got != test.soft {
			t.Errorf("%s: %d fences not stretchy, want %d", name, got, test.soft)
		}
		if name[0:3] == "(e^" && strings.Contains(html[:strings.Index(html, "𝑒")], "stretchy") {
			t.Errorf("%s: the outer pair is not stretchy: %s", name, html)
		}
	}
}

// blkarray draws one bracket of a block beside a strut as high as the block (papers6/0004).
func TestABracketBesideATallStrutStretches(t *testing.T) {
	const row = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>G</mi><mrow><mo fence="true" lspace="0" rspace="0" stretchy="false" symmetric="true">(</mo>` +
		`<mspace depth="0.2em" height="%spt" width="0pt"/>+<mspace width="0pt"/></mrow></math>`
	for _, test := range []struct {
		height, more string
		fixed        int
	}{{"26.567", "", 0}, {"8", "", 1}, {"26.567", "<mi>x</mi>", 1}} {
		source := strings.Replace(strings.Replace(row, "%s", test.height, 1), "+", test.more, 1)
		if got := strings.Count(ProjectPage(ParsePaper(source), map[string]any{}, nil), "stretchy='false'"); got != test.fixed {
			t.Errorf("strut of %s pt and %q: %d fixed brackets, want %d", test.height, test.more, got, test.fixed)
		}
	}
}
