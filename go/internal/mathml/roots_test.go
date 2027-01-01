package mathml

import (
	"strings"
	"testing"
)

// The markup LuaMML and the collector write for \sqrt[3]{x} without unicode-math (article, 10 pt).
const (
	indexBox = `<mspace width="0.278em"/><mpadded depth="0.000000pt" height="6.560922pt" voffset="3.350746pt" width="3.390119pt">` +
		`<mpadded depth="0.000000pt" height="3.210176pt" width="3.390119pt">` +
		`<mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt">` +
		`<mrow><mstyle displaystyle="false" scriptlevel="2"><mn>3</mn></mstyle></mrow></mpadded></mpadded></mpadded><mspace width="-0.556em"/>`
	radicalOpen = `<mpadded depth="2.388291pt" height="7.972818pt" width="13.996144pt">` +
		`<mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mrow>`
	radicalClose = `</mrow></mpadded></mpadded>`
	cubeRoot     = indexBox + radicalOpen + `<msqrt><mi>𝑥</mi></msqrt>` + radicalClose
)

func TestCollapseRoots(t *testing.T) {
	for name, test := range map[string]struct{ source, want string }{
		"cube root": {cubeRoot, `<mroot><mi>𝑥</mi><mn>3</mn></mroot>`},
		"after a factor": {
			`<mn>2</mn><mrow>` + cubeRoot + `</mrow>`,
			`<mn>2</mn><mrow><mroot><mi>𝑥</mi><mn>3</mn></mroot></mrow>`,
		},
		"a sum under it": {
			strings.Replace(cubeRoot, `<mi>𝑥</mi>`, `<mi>𝑥</mi><mo>+</mo><mi>𝑦</mi>`, 1),
			`<mroot><mrow><mi>𝑥</mi><mo>+</mo><mi>𝑦</mi></mrow><mn>3</mn></mroot>`,
		},
		"its own style": {
			indexBox + radicalOpen + `<mstyle displaystyle="true" scriptlevel="0"><msqrt><mi>𝑥</mi></msqrt></mstyle>` + radicalClose,
			`<mstyle displaystyle="true" scriptlevel="0"><mroot><mi>𝑥</mi><mn>3</mn></mroot></mstyle>`,
		},
		"txfonts": {
			`<mspace width="0.333em"/><mpadded depth="0.000000pt" height="9.981642pt" voffset="5.901955pt" width="2.988792pt"><mpadded depth="0.080691pt" height="4.079687pt" width="2.988792pt"><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mrow><mstyle displaystyle="false" scriptlevel="2"><mn>5</mn></mstyle></mrow></mpadded></mpadded></mpadded><mspace width="-0.500em"/>` +
				`<mpadded depth="1.972598pt" height="10.652056pt" width="11.943189pt"><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mrow><msqrt><mi>𝑡</mi></msqrt></mrow></mpadded></mpadded>`,
			`<mroot><mi>𝑡</mi><mn>5</mn></mroot>`,
		},
		"a root in a root": {
			strings.Replace(cubeRoot, `<mi>𝑥</mi>`, `<mn>1</mn>`+cubeRoot, 1),
			`<mroot><mrow><mn>1</mn><mroot><mi>𝑥</mi><mn>3</mn></mroot></mrow><mn>3</mn></mroot>`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := CollapseRoots(`<math>` + test.source + `</math>`); got != `<math>`+test.want+`</math>` {
				t.Fatalf("got %s\nwant <math>%s</math>", got, test.want)
			}
		})
	}
}

func TestCollapseRootsKeepsWhatIsNotProvenARoot(t *testing.T) {
	for name, source := range map[string]string{
		"raised by another length": strings.Replace(cubeRoot, "3.350746", "3.360746", 1),
		"another space":            strings.Replace(cubeRoot, "-0.556em", "-0.278em", 1),
		"another size":             strings.Replace(cubeRoot, `scriptlevel="2"`, `scriptlevel="1"`, 1),
		"more beside the radical":  strings.Replace(cubeRoot, `</msqrt>`, `</msqrt><mi>𝑦</mi>`, 1),
		"no radical":               strings.NewReplacer("<msqrt>", "<mrow>", "</msqrt>", "</mrow>").Replace(cubeRoot),
		"cut short":                strings.TrimSuffix(cubeRoot, radicalClose),
	} {
		if got := CollapseRoots(source); got != source {
			t.Errorf("%s: changed to %s", name, got)
		}
	}
}
