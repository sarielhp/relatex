package mathexport

import (
	"strings"
	"testing"
)

func labelled(element, box, labels string) string {
	return "<math xmlns='http://www.w3.org/1998/Math/MathML'><mi>X</mi><" + element + "><mpadded width='66pt'><mrow>" + box + "</mrow></mpadded>" + labels +
		"</" + element + "><mi>Y</mi></math>"
}

func TestLabelledArrows(t *testing.T) {
	const label = "<mrow><mi>f</mi><mspace width='0.167em'/></mrow>"
	unused := "<mpadded lspace='12pt' width='0pt'><mspace width='9.298493pt'/></mpadded>"
	for _, test := range []struct{ source, sign, text string }{
		{labelled("mover", arrowShaft+arrowBack+arrowHead, label), "→", "X→^fY"},
		{labelled("munderover", "<mo>←</mo>"+arrowBack+arrowShaft+unused, "<mi>g</mi>"+label), "←", "X←_g^fY"},
		{labelled("munder", arrowShaft+arrowBack+arrowHead, label), "→", "X→_fY"},
		{labelled("mover", "<mo>←−→</mo>", label), "↔", "X↔^fY"},
		{labelled("munderover", "<mo>⟺</mo><mspace width='-0.111em'/><mo>=</mo>", label+label), "⇔", "X⇔_f^fY"},
		{labelled("mover", "<mo>,</mo><mspace width='-0.167em'/>"+arrowShaft+arrowBack+arrowHead, label), "↪", "X↪^fY"},
	} {
		page := Project(ParsePaper(test.source))
		if strings.Count(page, "<mo ") != 1 || !strings.Contains(page, ">"+test.sign+"</mo>") || !strings.Contains(page, "stretchy='true'") ||
			!strings.Contains(page, shortLabelSides[1]) {
			t.Errorf("no one arrow: %s", page)
		}
		if text := AltText(ParsePaper(test.source)); text != test.text {
			t.Errorf("alternative text %q, want %q", text, test.text)
		}
	}
}

func TestOtherLabelledSignsStay(t *testing.T) {
	for _, box := range []string{
		arrowShaft + arrowHead,
		arrowShaft + arrowBack + arrowHead + "<mi>x</mi>",
		arrowShaft + arrowBack + "<mspace width='1em'/>" + arrowHead,
		arrowShaft + arrowBack + "<mo>+</mo>",
	} {
		if page := Project(ParsePaper(labelled("mover", box, "<mi>f</mi>"))); strings.Contains(page, shortLabelSides[1]) {
			t.Errorf("an arrow: %s", page)
		}
	}
}

// Over a short label the browser's arrow was longer than its box and touched the signs beside it (books/0007).
func TestAShortLabelMakesRoomForTheArrow(t *testing.T) {
	for label, side := range map[string]string{
		"<mrow></mrow>": "1em", "<mi>f</mi>": "0.7em", "<msub><mi>f</mi><mn>1</mn></msub>": "0.5em", "<mrow><mi>f</mi><mo>+</mo><mi>g</mi></mrow>": labelSide,
	} {
		page := Project(ParsePaper(labelled("mover", arrowShaft+arrowBack+arrowHead, label)))
		if strings.Count(page, "<mspace width='"+side+"'/>") != 2 {
			t.Errorf("%s: want %s on both sides: %s", label, side, page)
		}
	}
}

func TestTwoHeadsAreOneArrow(t *testing.T) {
	source := "<math xmlns='http://www.w3.org/1998/Math/MathML'><mi>X</mi><mpadded width='14pt'><mo>←→</mo></mpadded><mi>Y</mi></math>"
	if text := AltText(ParsePaper(source)); text != "X ↔ Y" {
		t.Errorf("alternative text %q", text)
	}
}

// The label over an arrow comes down to it, the one under it stays (papers5/1255).
func TestTheLabelOverAnArrowStandsNearIt(t *testing.T) {
	for element, want := range map[string]int{"mover": 1, "munder": 0, "munderover": 1} {
		labels := "<mi>f</mi>"
		if element == "munderover" {
			labels += "<mi>g</mi>"
		}
		page := Project(ParsePaper(labelled(element, arrowShaft+arrowBack+arrowHead, labels)))
		if got := strings.Count(page, labelDrop); got != want || element == "munderover" && strings.Index(page, labelDrop) < strings.Index(page, "𝑓") {
			t.Errorf("%s: %d labels come down, want %d: %s", element, got, want, page)
		}
	}
}

// The label over an arrow of a fixed length, as \overset sets it, comes down too (papers6/0764).
func TestTheLabelOverAPlainArrowStandsNearIt(t *testing.T) {
	for content, want := range map[string]int{
		"<mover><mrow><mo>→</mo></mrow><mi>f</mi></mover>":                  1,
		"<munderover><mo>⟶</mo><mi>g</mi><mi>f</mi></munderover>":           1,
		"<munder><mo>→</mo><mi>f</mi></munder>":                             0,
		"<mover><mo>=</mo><mi>f</mi></mover>":                               0,
		"<mover accent='true'><mi>v</mi><mo stretchy='true'>→</mo></mover>": 0,
	} {
		page := Project(ParsePaper("<math xmlns='http://www.w3.org/1998/Math/MathML'><mi>X</mi>" + content + "</math>"))
		if got := strings.Count(page, plainLabelDrop); got != want {
			t.Errorf("%s: %d labels come down, want %d: %s", content, got, want, page)
		}
	}
}
