package mathml

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// ns puts a formula into the MathML namespace.
func ns(source string) string {
	return strings.Replace(source, "<math", `<math xmlns="http://www.w3.org/1998/Math/MathML"`, 1)
}

func inksOf(source string) []Ink {
	inks := []Ink{}
	for _, token := range InkTokens(ParsePaper(ns(source))) {
		inks = append(inks, token.Ink)
	}
	return inks
}

func TestHoistInksNamesTheOutermostElementOfOneColour(t *testing.T) {
	for name, test := range map[string]struct {
		source string
		want   []Ink
	}{
		"black": {`<math><mi>x</mi></math>`, []Ink{}},
		"whole": {`<math mathcolor="#ff0000"><mi>x</mi><mo>+</mo><mi>y</mi></math>`, []Ink{{"/math", "#ff0000"}}},
		"term":  {`<math><mi>x</mi><mi mathcolor="#ff0000">y</mi></math>`, []Ink{{"/math/mi[2]", "#ff0000"}}},
		"row": {`<math><mi>x</mi><mrow><mi mathcolor="#ff0000">y</mi><mo mathcolor="#ff0000">+</mo></mrow></math>`,
			[]Ink{{"/math/mrow[1]", "#ff0000"}}},
		"line apart from its parts": {`<math><mfrac mathcolor="#ff0000"><mi mathcolor="#000000">a</mi><mi>b</mi></mfrac></math>`,
			[]Ink{{"/math/mfrac[1]", "#ff0000"}, {"/math/mfrac[1]/mi[1]", InkBlack}}},
		"blank inside": {`<math mathcolor="#0000ff"><mi>x</mi><mspace width="1em"/><mtext> </mtext></math>`, []Ink{{"/math", "#0000ff"}}},
	} {
		if got := HoistInks(inksOf(test.source)); !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

func TestCarryInksFollowsWhatTheBuilderChanged(t *testing.T) {
	from := InkTokens(ParsePaper(ns(`<math><mi mathcolor="#ff0000">a</mi><mo>|</mo><mo>=</mo><mi mathcolor="#0000ff">b</mi><mtext>(1)</mtext></math>`)))
	inks, complete := CarryInks(from, InkTokens(ParsePaper(ns(`<math><mi>a</mi><mo>⊨</mo><mi>b</mi><mtext>(1)</mtext></math>`))))
	want := []Ink{{"/math/mi[1]", "#ff0000"}, {"/math/mo[1]", InkBlack}, {"/math/mi[2]", "#0000ff"}, {"/math/mtext[1]", InkBlack}}
	if !complete || !slices.Equal(inks, want) {
		t.Errorf("%v %v, want %v", inks, complete, want)
	}
	for name, colored := range map[string]string{
		"root, relation and more": `<mrow mathcolor="#ff0000">` + cubeRoot + `</mrow><mo>+</mo><mrow mathcolor="#0000ff"><mi>𝑎</mi>` + struckIn + `<mi>𝐵</mi></mrow><mo>+</mo><mi>𝑐</mi>`,
		"under the root":          strings.Replace(cubeRoot, `<mi>𝑥</mi>`, `<mi mathcolor="#ff0000">𝑥</mi>`, 1) + `<mi mathcolor="#0000ff">𝑧</mi>`,
		"the index":               strings.Replace(cubeRoot, `<mn>3</mn>`, `<mn mathcolor="#ff0000">3</mn>`, 1) + `<mi mathcolor="#0000ff">𝑧</mi>`,
	} {
		plain := regexp.MustCompile(` mathcolor="[^"]*"`).ReplaceAllString(colored, "")
		to := InkTokens(ParsePaper(ns(`<math>` + Rewrite(plain) + `</math>`)))
		carried, whole := CarryInks(InkTokens(ParsePaper(ns(`<math>`+colored+`</math>`))), to)
		shown := ""
		for index, ink := range carried {
			shown += to[index].Key + map[string]string{"#ff0000": " red ", "#0000ff": " blue ", InkBlack: " "}[ink.Color]
		}
		want := map[string]string{
			"root, relation and more": "<mroot red 𝑥 red 3 red + 𝑎 blue ∉ blue 𝐵 blue + 𝑐 ",
			"under the root":          "<mroot 𝑥 red 3 𝑧 blue ", "the index": "<mroot 𝑥 3 red 𝑧 blue ",
		}[name]
		if !whole || shown != want {
			t.Errorf("%s: %s %v, want %s", name, shown, whole, want)
		}
	}
	mixed := InkTokens(ParsePaper(ns(`<math><mo mathcolor="#ff0000">|</mo><mo>=</mo></math>`)))
	inks, complete = CarryInks(mixed, InkTokens(ParsePaper(ns(`<math><mo>⊨</mo></math>`))))
	if complete || inks[0].Color != InkBlack {
		t.Errorf("a character made of two colours: %v %v", inks, complete)
	}
}
