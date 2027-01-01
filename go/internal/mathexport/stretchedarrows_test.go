package mathexport

import (
	"strings"
	"testing"
)

const (
	arrowShaft = "<mpadded width='7.748744pt'><mrow><mpadded width='0pt'><mrow><mo>−</mo></mrow></mpadded></mrow></mpadded>"
	arrowBack  = "<mspace width='-0.389em'/><mspace width='-0.389em'/>"
	arrowHead  = "<mo lspace='0' rspace='0' stretchy='false'>→</mo>"
	arrowPart  = "<mtr><mtd columnalign='center'><mrow><mi>O</mi><mi>S</mi></mrow></mtd></mtr>"
)

func arrowTable(cell string) string {
	return "<math xmlns='http://www.w3.org/1998/Math/MathML'><mtable columnalign='left'><mtr><mtd><mrow>" + cell + "</mrow></mtd></mtr>" + arrowPart + "</mtable></math>"
}

func TestStretchedArrows(t *testing.T) {
	for _, test := range []struct{ source, element, sign, text string }{
		{arrowTable(arrowShaft + arrowBack + arrowHead), "<mover accent='true'>", ">→</mo></mover>", "vector(OS)"},
		{arrowTable("<mo>←</mo>" + arrowBack + arrowShaft), "<mover accent='true'>", ">←</mo></mover>", "left-arrow-over(OS)"},
		{arrowTable("<mo>←−→</mo>"), "<mover accent='true'>", ">↔</mo></mover>", "left-right-arrow-over(OS)"},
	} {
		page := Project(ParsePaper(test.source))
		if !strings.Contains(page, test.element) || !strings.Contains(page, test.sign) || strings.Contains(page, "<mtable") {
			t.Errorf("page has no %s with %s: %s", test.element, test.sign, page)
		}
		if text := AltText(ParsePaper(test.source)); text != test.text {
			t.Errorf("alternative text %q, want %q", text, test.text)
		}
	}
}

// The arrows of \varinjlim and \varprojlim are of one size on the page (books/0001); one of the size of an index stays so.
func TestArrowsUnderAWordAreOfOneSize(t *testing.T) {
	for _, test := range []struct {
		sign, stretchy string
		marked         bool
	}{{"→", "true", true}, {"←", "true", true}, {"↔", "true", true}, {"←", "false", false}, {"⇐", "true", false}} {
		source := "<math xmlns='http://www.w3.org/1998/Math/MathML'><munder><mi>lim</mi><mo stretchy='" + test.stretchy + "'>" + test.sign + "</mo></munder></math>"
		if page := Project(ParsePaper(source)); strings.Contains(page, "<munder accentunder='true'>") != test.marked {
			t.Errorf("%s, stretchy %s: marked is not %v: %s", test.sign, test.stretchy, test.marked, page)
		}
	}
}

func TestOtherTablesStay(t *testing.T) {
	good := arrowTable(arrowShaft + arrowBack + arrowHead)
	for _, source := range []string{
		arrowTable(arrowShaft + arrowHead),
		arrowTable(arrowShaft + "<mspace width='-0.167em'/>" + arrowHead),
		arrowTable(arrowHead),
		strings.Replace(good, "columnalign='center'", "columnalign='left'", 1),
		strings.Replace(good, "</mtable>", arrowPart+"</mtable>", 1),
	} {
		if page := Project(ParsePaper(source)); !strings.Contains(page, "<mtable") {
			t.Errorf("no table any more: %s", page)
		}
	}
}

// A writer of the document's own formulas gets the arrows as marks and every other formula as it is.
func TestStretchedArrowsAlone(t *testing.T) {
	made := StretchedArrows(arrowTable("<mo>←−→</mo>"))
	if !strings.Contains(made, ">↔</mo></mover>") || strings.Contains(made, "mtable") {
		t.Errorf("the arrow is no mark: %s", made)
	}
	for _, other := range []string{arrowTable("<mo>=</mo>"), "<math><mo>←</mo><mo>−</mo></math>"} {
		if made := StretchedArrows(other); made != other {
			t.Errorf("changed %s to %s", other, made)
		}
	}
}
