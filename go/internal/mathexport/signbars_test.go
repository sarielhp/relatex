package mathexport

import (
	"strings"
	"testing"
)

// \underline{\int_a^b} and \overline{\int}: the bar is near the sign; one at a letter or a relation keeps its room.
func TestBarsAtLargeSignsStandNear(t *testing.T) {
	limits := `<msubsup><mo>∫</mo><mi>a</mi><mi>b</mi></msubsup>`
	for _, one := range []struct{ formula, margin string }{
		{`<munder>` + limits + `<mo>_</mo></munder>`, "margin-top:-0.45em"},
		{`<mover><mrow><mo>∫</mo></mrow><mo>‾</mo></mover>`, "margin-bottom:-0.45em"},
		{`<munder><mi>x</mi><mo>_</mo></munder>`, ""},
		{`<munder><mo>=</mo><mo>_</mo></munder>`, ""},
		{`<munder><mrow>` + limits + `<mi>f</mi></mrow><mo>_</mo></munder>`, ""},
		{`<mover>` + limits + `<mo>→</mo></mover>`, ""},
	} {
		page := Project(ParsePaper(mathOpen + one.formula + `</math>`))
		if near := strings.Contains(page, barAtSignGap); near != (one.margin != "") || !strings.Contains(page, one.margin) {
			t.Errorf("%s: %s", one.formula, page)
		}
	}
}
