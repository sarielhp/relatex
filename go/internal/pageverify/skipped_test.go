package pageverify

import (
	"strings"
	"testing"
)

// A formula that cannot be compared is named with its reason: silence would read as a formula without faults.
func TestAFormulaThatCannotBeComparedIsSaid(t *testing.T) {
	page := drawn(at{text: "a", left: 0, line: 1})
	other, third := page, page
	other.ID, third.ID = "m2", "m3"
	own := Compare(map[int]*PrintedFormula{2: {}}, []DrawnFormula{other, third}, map[string]int{"m2": 2}, nil)
	found, skipped := own.Findings, own.Skipped
	if len(found) != 0 || len(skipped) != 2 || skipped[0] != (Skipped{"m2", noGlyphs}) || skipped[1] != (Skipped{"m3", noNumber}) {
		t.Fatalf("found %+v, skipped %+v", found, skipped)
	}
	text := Summary(found, skipped, 2, false)
	if !strings.Contains(text, "2 of 2 formulas could not be compared: 1 because "+noGlyphs) {
		t.Errorf("summary %q", text)
	}
}

func TestAPanicInOneFormulaIsItsReason(t *testing.T) {
	own := guarded(func() outcome { panic("broken") })
	found, reason := own.found, own.reason
	if found != nil || reason != "internal error: broken" {
		t.Errorf("found %+v, reason %q", found, reason)
	}
}
