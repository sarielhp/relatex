package html

import (
	"strings"
	"testing"
)

func TestAFormulaWiderThanTheTextHasItsOwnBox(t *testing.T) {
	letters := func(count int) string {
		return strings.Repeat("<mi>𝑥</mi><mo lspace='0.222em' rspace='0.222em'>+</mo>", count)
	}
	for name, test := range map[string]struct{ formula, want string }{
		"a line and a half": {"<math id='a'><mrow>" + letters(40) + "</mrow></math>", " data-wide"},
		"half a line":       {"<math id='a'><mrow>" + letters(14) + "</mrow></math>", ""},
		"one letter":        {"<math id='a'><mi>𝑥</mi></math>", ""},
		"a display":         {"<math display='block' id='a'><mrow>" + letters(40) + "</mrow></math>", ""},
	} {
		if got := wideMark(test.formula); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}
