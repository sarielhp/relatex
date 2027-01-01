package mathexport

import (
	"strings"
	"testing"
)

func TestScriptsBeyondTheSecondSizeOfTeX(t *testing.T) {
	const styled = ` style='math-depth:2'>`
	for source, want := range map[string][]string{
		"<msub><mi>E</mi><msub><mi>i</mi><mi>e</mi></msub></msub>":                                                               nil,
		"<msub><mi>E</mi><msub><mi>i</mi><msub><mi>e</mi><mi>j</mi></msub></msub></msub>":                                        {"<mi" + styled + "j<"},
		"<msub><mi>E</mi><msub><mi>i</mi><msub><mi>e</mi><msub><mi>a</mi><mi>k</mi></msub></msub></msub></msub>":                 {"<msub" + styled + "<mi>a<", "<mi" + styled + "k<"},
		"<msup><mi>e</mi><mfrac><msub><mi>t</mi><mn>1</mn></msub><mi>m</mi></mfrac></msup>":                                      {"<mn" + styled + "1<"},
		"<msup><mi>e</mi><mroot><mi>x</mi><mn>3</mn></mroot></msup>":                                                             {"<mn" + styled + "3<"},
		"<mstyle displaystyle='true'><mfrac><msub><mi>t</mi><msub><mi>i</mi><mi>j</mi></msub></msub><mi>m</mi></mfrac></mstyle>": nil,
		"<msub><mi>E</mi><msub><mi>i</mi><mover accent='true'><mi>e</mi><mo>^</mo></mover></msub></msub>":                        nil,
		"<msub><mi>E</mi><msub><mi>i</mi><mstyle scriptlevel='0'><msub><mi>e</mi><mi>j</mi></msub></mstyle></msub></msub>":       nil,
		// A fraction in a cell is one of the text's style (papers6/0604).
		"<mstyle displaystyle='true'><mtable><mtr><mtd><mfrac><msup><mn>2</mn><msub><mi>b</mi><mi>k</mi></msub></msup><mi>m</mi></mfrac></mtd></mtr></mtable></mstyle>": {"<mi" + styled + "k<"},
		"<mtable displaystyle='true'><mtr><mtd><mfrac><msup><mn>2</mn><msub><mi>b</mi><mi>k</mi></msub></msup><mi>m</mi></mfrac></mtd></mtr></mtable>":                  nil,
	} {
		page := ProjectPageTyped(ParseRaw("<math>"+source+"</math>"), "", "", nil)
		if got := strings.Count(page, scriptSize); got != len(want) {
			t.Errorf("%s: %d elements have the size: %s", source, got, page)
		}
		for _, part := range want {
			if !strings.Contains(page, part) {
				t.Errorf("%s: no %q in %s", source, part, page)
			}
		}
	}
}
