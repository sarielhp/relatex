package mathexport

import (
	"strings"
	"testing"
)

func TestAnHUnderAShortStrokeIsOneLetter(t *testing.T) {
	const source = "<math xmlns='http://www.w3.org/1998/Math/MathML'><msup><mover><mi>ℎ</mi><mo stretchy='true'>\u0335</mo></mover><mn>2</mn></msup></math>"
	if page := ProjectPage(ParsePaper(source), map[string]any{}, nil); !strings.Contains(page, "ℏ</mi>") || strings.Contains(page, "<mover") {
		t.Errorf("page: %s", page)
	}
	if text := AltText(ParsePaper(source)); text != "ℏ^2" {
		t.Errorf("alternative text: %q", text)
	}
	if page := Project(ParsePaper(strings.Replace(source, "ℎ", "𝑘", 1))); !strings.Contains(page, "<mover") {
		t.Errorf("another letter: %s", page)
	}
}

// mathptmx sets a macron lower than its place, without room, and an h behind it.
func TestAnHBehindALoweredMacronIsOneLetter(t *testing.T) {
	const source = "<math xmlns='http://www.w3.org/1998/Math/MathML'><mi>a</mi><mrow><mpadded width='0.000000pt'><mrow><mpadded voffset='-0.36pt' width='0pt'><mtext>¯</mtext></mpadded></mrow></mpadded><mi>h</mi></mrow></math>"
	if text := AltText(ParsePaper(source)); text != "aℏ" {
		t.Errorf("alternative text: %q", text)
	}
	if page := ProjectPage(ParsePaper(source), map[string]any{}, nil); !strings.Contains(page, "ℏ</mi>") || strings.Contains(page, "¯") {
		t.Errorf("page: %s", page)
	}
	for _, change := range [][2]string{{"-0.36pt", "0pt"}, {"'0.000000pt'", "'2pt'"}, {"<mi>h", "<mi>k"}, {"¯", "−"}} {
		if page := ProjectPage(ParsePaper(strings.Replace(source, change[0], change[1], 1)), map[string]any{}, nil); strings.Contains(page, "ℏ") {
			t.Errorf("%s for %s: %s", change[1], change[0], page)
		}
	}
}
