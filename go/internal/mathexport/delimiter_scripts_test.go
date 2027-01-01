package mathexport

import (
	"strings"
	"testing"
)

func TestScriptsOnDelimitersStandAsOnLetters(t *testing.T) {
	for name, test := range map[string]struct{ source, want string }{
		"a norm":           {"<msubsup><mi>‖</mi><mi>H</mi><mn>2</mn></msubsup>", "<msubsup><mpadded depth='0' height='0.5em'><mi>‖</mi></mpadded><mi>H</mi><mn>2</mn></msubsup>"},
		"a parenthesis":    {"<msup><mo stretchy='false'>)</mo><mn>2</mn></msup>", "<mpadded depth='0' height='0.5em'><mo stretchy='false'>)</mo></mpadded><mn>2</mn>"},
		"a letter":         {"<msup><mi>x</mi><mn>2</mn></msup>", "<msup><mi>x</mi>"},
		"a sized one":      {"<msup><mo minsize='1.2em' maxsize='1.2em' stretchy='false'>)</mo><mn>2</mn></msup>", "<msup><mo maxsize"},
		"one that grows":   {"<msup><mo>)</mo><mn>2</mn></msup>", "<msup><mo>)"},
		"a pair in a base": {"<msup><mrow><mo stretchy='false'>(</mo><mfrac><mi>a</mi><mi>b</mi></mfrac><mo stretchy='false'>)</mo></mrow><mn>2</mn></msup>", "<msup><mrow><mo stretchy='false'>("},
	} {
		root := ParsePaper("<math xmlns=\"http://www.w3.org/1998/Math/MathML\">" + test.source + "</math>")
		delimiterScripts(root)
		if page := strings.ReplaceAll(root.String(), "\"", "'"); !strings.Contains(page, test.want) {
			t.Errorf("%s: no %s in %s", name, test.want, page)
		}
	}
}
