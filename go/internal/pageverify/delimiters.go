package pageverify

import "fmt"

// The tall delimiters and roots of a formula, and its long arrows (delimiters.rb): what is printed as high as
// its contents is not as low as a letter on the page, and an arrow printed as long as its label is not as
// short as any.

const (
	// tallDelimiter is two rows, in em; the page's rows may be closer, but not half as high.
	tallDelimiter = 2.2
	lowDelimiter  = 0.5
	// longArrow: an arrow longer than those of the fonts, in em.
	longArrow = 1.9
)

var longArrows = set("→", "←", "⇒", "⇐", "↔", "⇔")

func delimiterFindings(pairs []pair) []fault {
	var found []fault
	for _, own := range pairs {
		wrong, ok := low(own[0], own[1])
		if !ok {
			wrong, ok = short(own[0], own[1])
		}
		if ok {
			found = append(found, wrong)
		}
	}
	return distinct(found)
}

func low(inPrint, page *Sign) (fault, bool) {
	if (!inPrint.delimiter() && inPrint.Char != "√") || inPrint.height() <= tallDelimiter || page.height() >= lowDelimiter*inPrint.height() {
		return fault{}, false
	}
	return fault{kind: "delimiter", text: fmt.Sprintf("«%s» is printed %s em high, on the page %s em",
		inPrint.Char, number(round(inPrint.height(), 1)), number(round(page.height(), 1)))}, true
}

func short(inPrint, page *Sign) (fault, bool) {
	if !longArrows[inPrint.Char] || inPrint.width() <= longArrow*inPrint.Size || page.width()/page.Size >= 0.7*inPrint.width()/inPrint.Size {
		return fault{}, false
	}
	return fault{kind: "arrow", text: fmt.Sprintf("«%s» is printed %s em long, on the page %s em",
		inPrint.Char, number(round(inPrint.width()/inPrint.Size, 1)), number(round(page.width()/page.Size, 1)))}, true
}
