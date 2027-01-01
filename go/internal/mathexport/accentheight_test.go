package mathexport

import (
	"strings"
	"testing"
)

func TestSuperscriptsOfAccentedLetters(t *testing.T) {
	const leveled, roomy = "level", "level with room"
	const accented = "<mover accent='true'><mi>𝑊</mi><mo stretchy='false'>˙</mo></mover>"
	const overBox = "<mrow><mover accent='true'><mspace height='5pt' width='6pt'/><mo stretchy='false'>˜</mo></mover><mspace width='-6pt'/></mrow>"
	for source, want := range map[string]string{
		"<msup>" + accented + "<mi>s</mi></msup>":                                                                                               leveled,
		"<msubsup>" + accented + "<mi>k</mi><mi>s</mi></msubsup>":                                                                               leveled,
		"<mfrac><msup>" + accented + "<mi>s</mi></msup><mi>a</mi></mfrac>":                                                                      leveled,
		"<mfrac><mi>a</mi><mrow><msup>" + accented + "<mi>s</mi></msup></mrow></mfrac>":                                                         roomy,
		"<msqrt><msup>" + accented + "<mi>s</mi></msup></msqrt>":                                                                                roomy,
		"<msup><msub>" + accented + "<mn>1</mn></msub><mn>2</mn></msup>":                                                                        leveled,
		"<msubsup><mrow>" + overBox + "<mi>𝑣</mi></mrow><mi>r</mi><mn>2</mn></msubsup>":                                                         leveled,
		"<msup><mover accent='true'><mpadded width='7pt'><mrow><mi>𝐐</mi></mrow></mpadded><mo stretchy='false'>˜</mo></mover><mi>T</mi></msup>": "",
		"<msup><mover accent='true'><mpadded width='7pt'><mspace height='5pt' width='0pt'/><mrow><mi>𝐠</mi></mrow></mpadded><mo stretchy='false'>^</mo></mover><mi>T</mi></msup>": leveled,
		"<msup><mover accent='true'><msub><mi>𝑤</mi><mi>𝑖</mi></msub><mo stretchy='false'>˜</mo></mover><mn>2</mn></msup>":                                                        leveled,
		"<msup><mover accent='true'><msub><mi>𝑊</mi><mi>𝑖</mi></msub><mo stretchy='false'>˜</mo></mover><mn>2</mn></msup>":                                                        "",
		"<msup><mrow>" + overBox + "<mi>𝑣</mi><mi>𝑤</mi></mrow><mn>2</mn></msup>":                                                                                                 "",
		"<msup><mrow><mo>(</mo>" + accented + "<mo>)</mo></mrow><mn>2</mn></msup>":                                                                                                "",
		"<msub>" + accented + "<mi>s</mi></msub>":                                "",
		"<msup><mi>x</mi>" + accented + "</msup>":                                "",
		"<msup>" + strings.Replace(accented, "𝑊", "AB", 1) + "<mi>s</mi></msup>": "",
	} {
		root := ParseRaw("<math>" + source + "</math>")
		applyVariant(root, "", false)
		levelSuperscripts(root)
		got, height, room := "", "margin-top:-0.42em", "padding-top:0.27em"
		switch page := root.String(); {
		case strings.Contains(page, height) && strings.Contains(page, room):
			got = roomy
		case strings.Contains(page, height):
			got = leveled
		}
		if got != want {
			t.Errorf("%s gives %s", source, root.String())
		}
	}
}

// A wide accent has a gap under it, which the exponent leaves out too.
func TestSuperscriptsUnderWideAccents(t *testing.T) {
	for sign, want := range map[string]string{"~": "-0.55em", "^": "-0.55em", "→": "", "‾": ""} {
		root := ParseRaw("<math><msup><mover accent='true'><mi>ℙ</mi><mo stretchy='true'>" + sign + "</mo></mover><mn>4</mn></msup></math>")
		applyVariant(root, "", false)
		levelSuperscripts(root)
		if got := root.String(); strings.Contains(got, "margin-top:") != (want != "") || !strings.Contains(got, want) {
			t.Errorf("%s: %s", sign, got)
		}
	}
}

// Reading a formula aloud groups an accent over an empty box with its letter, and an exponent on an empty box with the letter before it.
func TestSuperscriptsOfLettersRegrouped(t *testing.T) {
	for _, body := range []string{
		"<mrow><mover accent='true'><mspace height='5pt' width='6pt'/><mo stretchy='false'>˜</mo></mover><mspace width='-6pt'/></mrow><msubsup><mi>𝑣</mi><mi>r</mi><mn>2</mn></msubsup>",
		"<msub><mover accent='true'><mi>𝜈</mi><mo stretchy='false'>˜</mo></mover><mn>1</mn></msub><msup><mrow/><mn>2</mn></msup>",
	} {
		if got := Project(ParseRaw("<math><mrow>" + body + "</mrow></math>")); strings.Count(got, "margin-top:-0.42em") != 1 {
			t.Errorf("%s gives %s", body, got)
		}
	}
}

// The lower of two accents gives room to the upper one, and an exponent leaves out both where TeX sets them over an empty box.
func TestAccentsOverAccents(t *testing.T) {
	double := func(base string) string {
		return "<mover accent='true'><mstyle><mover accent='true'>" + base + "<mo stretchy='false'>¯</mo></mover></mstyle><mo stretchy='false'>˙</mo></mover>"
	}
	overBox := "<mrow>" + double("<mrow><mspace height='8pt' width='7pt'/><mspace width='2pt'/></mrow>") + "<mspace width='-9pt'/><mi>𝑇</mi></mrow>"
	for source, want := range map[string][3]int{
		"<msup>" + overBox + "<mn>2</mn></msup>":                                   {1, 1, 0},
		"<mfrac><mi>a</mi><msup>" + overBox + "<mn>2</mn></msup></mfrac>":          {1, 1, 1},
		"<msub>" + overBox + "<mn>2</mn></msub>":                                   {1, 0, 0},
		"<msup>" + double("<mi>𝑇</mi>") + "<mn>2</mn></msup>":                      {1, 0, 0},
		"<msup><mover accent='true'><mi>𝑇</mi><mo>¯</mo></mover><mn>2</mn></msup>": {0, 0, 0},
	} {
		root := ParseRaw("<math>" + source + "</math>")
		applyVariant(root, "", false)
		levelSuperscripts(root)
		page := root.String()
		if got := [3]int{strings.Count(page, innerAccentHeight), strings.Count(page, doubleAccentHeight), strings.Count(page, doubleAccentRoom)}; got != want {
			t.Errorf("%v, want %v: %s", got, want, page)
		}
	}
}
