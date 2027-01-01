package mathexport

import (
	"strings"
	"testing"
)

// TeX set these at a given size (decision 273): in ems of the page, with a sign the table of sizes lacks and beside a matrix too.
func TestAGivenSizeIsInEms(t *testing.T) {
	for sign, want := range map[string]string{"(": "2.382em 2.382em true", "↑": "2.400em 2.400em true", "[": "2.390em 2.390em true"} {
		row := ParseRaw(`<mrow><mo data-relatex-height="2.4" minsize="23pt" maxsize="23pt">` + sign + `</mo><mtable/></mrow>`)
		node := row.Elements()[0]
		fenceRoom(node)
		if got := node.Get("minsize") + " " + node.Get("maxsize") + " " + node.Get("stretchy"); got != want {
			t.Errorf("%s: %s", sign, got)
		}
	}
}

func TestScriptedFenceStandsInARow(t *testing.T) {
	for source, want := range map[string]string{
		`<math><msup><mo fence="true" minsize="28pt" maxsize="28pt">)</mo><mn>2</mn></msup></math>`: `<msup><mrow><mo `,
		`<math><msub><mo stretchy="false">)</mo><mn>2</mn></msub></math>`:                           `<msub><mo `,
		`<math><msup><mi>x</mi><mn>2</mn></msup></math>`:                                            `<msup><mi`,
	} {
		if got := strings.ReplaceAll(Project(ParseRaw(source)), "'", `"`); !strings.Contains(got, want) {
			t.Errorf("%s: %s", source, got)
		}
	}
}
