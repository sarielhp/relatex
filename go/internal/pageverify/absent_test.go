package pageverify

import (
	"strings"
	"testing"
)

// Planted faults: a formula taken off the page, one that shows nothing, and one the document holds twice.
func TestAFormulaThatIsNotOnThePage(t *testing.T) {
	inPrint := map[int]*PrintedFormula{1: printed(at{text: "a", left: 0, line: 1}), 2: printed(at{text: "b", left: 0, line: 3}), 3: {}}
	numbers := map[string]int{"m1": 1, "m2": 2, "m3": 3}
	page := drawn(at{text: "a", left: 0, line: 1})
	found := Compare(inPrint, []DrawnFormula{page}, numbers, nil).Findings
	if len(found) != 1 || found[0].Kind != formulaGone || found[0].ID != "m2" || found[0].Text != "«b» is printed, on the page the formula is missing" {
		t.Errorf("a removed formula: %+v", found)
	}
	// display:none and an empty element both leave a formula without a sign.
	empty := DrawnFormula{ID: "m2"}
	found = Compare(inPrint, []DrawnFormula{page, empty}, numbers, nil).Findings
	if len(found) != 1 || found[0].Kind != formulaGone || found[0].OnPage != "the formula shows nothing" {
		t.Errorf("an empty formula: %+v", found)
	}
	numbers["m4"] = 2
	other := drawn(at{text: "b", left: 0, line: 3})
	other.ID = "m4"
	if found = Compare(inPrint, []DrawnFormula{page, other}, numbers, nil).Findings; len(found) != 0 {
		t.Errorf("a formula that is there once: %+v", found)
	}
}

func TestAFormulaShownOtherwiseAndSignsOfNoFormula(t *testing.T) {
	inPrint := map[int]*PrintedFormula{1: printed(at{text: "a", left: 0, line: 1}), 2: printed(at{text: "b", left: 0, line: 3}),
		3: printed(at{text: "c", left: 0, line: 5})}
	numbers := map[string]int{"m1": 1, "m2": 2}
	own := Compare(inPrint, []DrawnFormula{drawn(at{text: "a", left: 0, line: 1})}, numbers, map[string]bool{"m2": true})
	if len(own.Findings) != 0 || len(own.Skipped) != 1 || own.Skipped[0] != (Skipped{"m2", otherwise}) {
		t.Errorf("shown otherwise: %+v %+v", own.Findings, own.Skipped)
	}
	if len(own.Unplaced) != 1 || own.Unplaced[0].Formula != 3 || own.Unplaced[0].Signs != "c" {
		t.Errorf("unplaced: %+v", own.Unplaced)
	}
}

func TestADocumentWithoutFormulasIsAsked(t *testing.T) {
	script, err := PresentExpression(nil)
	if err != nil || !strings.HasSuffix(script, "([]))") {
		t.Errorf("%s, %v", script, err)
	}
}
