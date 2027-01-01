package mathexport

import (
	"strings"
	"testing"
)

// A tall box that its author smashed gets the height of its content in a display, where the browser would cut it off; one as low as a line, one
// in a fraction or in a running line, and a piece TeX placed keep theirs.
func TestSmashedBoxesOfADisplayAreOpened(t *testing.T) {
	smashed := func(height, depth string) string {
		return `<mpadded width="50pt" height="0pt" depth="0pt"><mrow>` + placedAt("0.000000pt", `<mpadded width="50pt" height="`+height+`" depth="`+depth+`"><mi>a</mi></mpadded>`) + `</mrow></mpadded>`
	}
	const kept = `<mpadded depth='0pt' height='0pt' width='50pt'>`
	for name, test := range map[string]struct {
		formula string
		opened  bool
	}{
		"deep":             {mathOpen + `<mrow><mo>|</mo>` + smashed("9pt", "18pt") + `</mrow></math>`, true},
		"tall in a row":    {mathOpen + `<mtable><mtr><mtd><mrow>` + smashed("24pt", "3pt") + `</mrow></mtd></mtr></mtable></math>`, true},
		"as low as a line": {mathOpen + smashed("9pt", "4pt") + `</math>`, false},
		"in a fraction":    {mathOpen + `<mfrac>` + smashed("9pt", "18pt") + `<mi>b</mi></mfrac></math>`, false},
		"in a line":        {strings.Replace(mathOpen, ` display="block"`, "", 1) + smashed("9pt", "18pt") + `</math>`, false},
	} {
		root := ParsePaper(test.formula)
		openSmashed(root)
		if got := root.String(); strings.Contains(got, kept) == test.opened {
			t.Errorf("%s: %s", name, got)
		}
	}
}
