package mathexport

import (
	"strings"
	"testing"
)

func TestSubscriptsOfDeepLetters(t *testing.T) {
	const deep = " style='margin-bottom:-0.25em'"
	for source, want := range map[string]string{
		"<math><msub><mi>𝑓</mi><mi>k</mi></msub></math>":                          "<math><msub><mi" + deep + ">𝑓</mi><mi>k</mi></msub></math>",
		"<math><msubsup><mi>𝛽</mi><mi>k</mi><mn>2</mn></msubsup></math>":          "<math><msubsup><mi" + deep + ">𝛽</mi><mi>k</mi><mn>2</mn></msubsup></math>",
		"<math><msub><mover><mi>𝜇</mi><mi>v</mi></mover><mi>k</mi></msub></math>": "<math><msub><mover><mi" + deep + ">𝜇</mi><mi>v</mi></mover><mi>k</mi></msub></math>",
		"<math><msub><mover><mi>𝑥</mi><mi>v</mi></mover><mi>k</mi></msub></math>": "",
		"<math><msub><mi>𝑥</mi><mi>k</mi></msub></math>":                          "",
		"<math><msup><mi>𝑓</mi><mi>k</mi></msup></math>":                          "",
		"<math><msub><mrow><mi>𝑓</mi><mi>g</mi></mrow><mi>k</mi></msub></math>":   "",
		"<math><msub><mi>pf</mi><mi>k</mi></msub></math>":                         "",
	} {
		if want == "" {
			want = ParseRaw(source).String()
		}
		root := ParseRaw(source)
		applyVariant(root, "", false)
		if got := root.String(); got != want {
			t.Errorf("%s gives %s", source, got)
		}
	}
}

func TestSubscriptsOfFrakturAndAfterAnExponent(t *testing.T) {
	for content, want := range map[string]int{
		"<msub><mi>𝔥</mi><mi>n</mi></msub>":                        1,
		"<msub><mi>𝔞</mi><mi>n</mi></msub>":                        0,
		"<msub><msup><mi>𝑗</mi><mi>𝛼</mi></msup><mi>𝛽</mi></msub>": 1,
	} {
		page := Project(ParsePaper("<math xmlns='http://www.w3.org/1998/Math/MathML'>" + content + "</math>"))
		if got := strings.Count(page, letterDepth); got != want {
			t.Errorf("%s: %d letters, want %d: %s", content, got, want, page)
		}
	}
}

// The W of Q_{\widetilde{W}} is no lower than TeX sets it (papers6/0788).
func TestAWideAccentInASubscriptHasNoRoomOverIt(t *testing.T) {
	const wide = "<mover><mi>𝑊</mi><mo stretchy='true'>~</mo></mover>"
	for content, want := range map[string]int{"<msub><mi>𝑄</mi>" + wide + "</msub>": 1, "<msup><mi>𝑄</mi>" + wide + "</msup>": 0, wide: 0,
		"<msub><mi>𝑄</mi><msub>" + wide + "<mi>i</mi></msub></msub>": 1} {
		page := Project(ParsePaper("<math xmlns='http://www.w3.org/1998/Math/MathML'>" + content + "</math>"))
		if got := strings.Count(page, "margin-top:-0.44em"); got != want {
			t.Errorf("%s: %d accents, want %d: %s", content, got, want, page)
		}
	}
}

// The subscript of j^\alpha{}_\beta is recorded beside an empty box and joined to the letter on the page (papers6/1110).
func TestASubscriptJoinedToItsLetter(t *testing.T) {
	const source = "<math xmlns='http://www.w3.org/1998/Math/MathML'><mrow><msup><mi>𝑗</mi><mi>𝛼</mi></msup><msub><mrow/><mi>𝛽</mi></msub></mrow></math>"
	if page := ProjectPage(ParsePaper(source), map[string]any{}, nil); strings.Count(page, letterDepth) != 1 || strings.Count(page, "<msub>") != 1 {
		t.Errorf("page: %s", page)
	}
}

// Exponents, narrow accents, and nested subscript bases keep subscripts on TeX's line (papers3/0853, papers3/0790).
func TestNestedSubscriptDepthAndHeight(t *testing.T) {
	const check = "<mover accent='true'><mi mathvariant='normal'>Θ</mi><mo stretchy='false'>ˇ</mo></mover>"
	const phantom = "<mrow><mover accent='true'><mspace width='6pt' height='4pt' depth='0pt'/><mo stretchy='false'>ˇ</mo></mover><mi mathvariant='normal'>Θ</mi></mrow>"
	for content, want := range map[string][3]int{
		"<msubsup><mover accent='true'><mrow><mi>Gr</mi></mrow><mo stretchy='true'>‾</mo></mover><mrow><mi>G</mi><mo>,</mo><msup><mi>C</mi>" + check + "</msup></mrow>" + check + "</msubsup>": {0, 1, 1},
		"<msub><mi>Y</mi><msup><mi>C</mi>" + phantom + "</msup></msub>":                                                   {0, 1, 1},
		"<msub><mi>Y</mi><msup><mi>C</mi><mi mathvariant='normal'>Θ</mi></msup></msub>":                                   {0, 1, 0},
		"<msub><mi>x</mi><msup><mi>A</mi><msup><mi>B</mi><mi>C</mi></msup></msup></msub>":                                 {0, 2, 0},
		"<msup><mi>C</mi>" + check + "</msup>":                                                                            {0, 0, 0},
		"<msub><mi>x</mi><mover accent='true'><msup><mi>A</mi><mn>2</mn></msup><mo stretchy='true'>‾</mo></mover></msub>": {0, 0, 0},
		"<msub><mi>x</mi><msqrt><msup><mi>A</mi><mn>2</mn></msup></msqrt></msub>":                                         {0, 0, 0},
		"<msub><mi>x</mi><mfrac><mn>1</mn><msup><mi>A</mi><mn>2</mn></msup></mfrac></msub>":                               {0, 0, 0},
		"<msub><msub><mi mathvariant='bold'>v</mi><mn>1</mn></msub><mi>i</mi></msub>":                                     {1, 0, 0},
		"<msub><msubsup><mi mathvariant='bold'>v</mi><mn>1</mn><mo>ʹ</mo></msubsup><mi>l</mi></msub>":                     {1, 0, 0},
		"<msub><msub><msub><mi>x</mi><mi>a</mi></msub><mi>b</mi></msub><mi>c</mi></msub>":                                 {2, 0, 0},
		"<msub><mover accent='true'><msub><mi>x</mi><mi>a</mi></msub><mo stretchy='true'>‾</mo></mover><mi>b</mi></msub>": {1, 0, 0},
		"<msub><msup><msub><mi>x</mi><mi>a</mi></msub><mn>2</mn></msup><mi>b</mi></msub>":                                 {1, 0, 0},
		"<msub><mrow><mo>(</mo><msub><mi>x</mi><mi>a</mi></msub><mo>)</mo></mrow><mi>b</mi></msub>":                       {0, 0, 0},
	} {
		page := ProjectPage(ParsePaper("<math xmlns='http://www.w3.org/1998/Math/MathML'>"+content+"</math>"), map[string]any{}, nil)
		if got := [3]int{strings.Count(page, baseScriptDepth), strings.Count(page, subExponentRoom), strings.Count(page, narrowAccentRoom)}; got != want {
			t.Errorf("%s: got %v, want %v: %s", content, got, want, page)
		}
	}
}

// Under a superscript an accented letter with an exponent of its own keeps room for its accent: the dot touched the p (papers2/0338).
func TestAnAccentInASubscriptStaysBelowTheSuperscript(t *testing.T) {
	const dotted = "<mover accent='true'><mi>B</mi><mo stretchy='false'>˙</mo></mover>"
	for content, want := range map[string][2]int{
		"<msubsup><mi>v</mi><msubsup>" + dotted + "<mi>q</mi><mi>s</mi></msubsup><mi>p</mi></msubsup>": {0, 1},
		"<msubsup><mi>v</mi><msup>" + dotted + "<mn>1</mn></msup><mn>2</mn></msubsup>":                 {0, 0},
		"<msubsup><mi>v</mi><msup><mi>H</mi><mn>1</mn></msup><mn>2</mn></msubsup>":                     {1, 0},
		"<msub><mi>v</mi><msubsup>" + dotted + "<mi>q</mi><mi>s</mi></msubsup></msub>":                 {1, 0},
	} {
		page := ProjectPage(ParsePaper("<math xmlns='http://www.w3.org/1998/Math/MathML'>"+content+"</math>"), map[string]any{}, nil)
		if got := [2]int{strings.Count(page, subExponentRoom), strings.Count(page, accentedSubRoom)}; got != want {
			t.Errorf("%s: got %v, want %v: %s", content, got, want, page)
		}
	}
}
