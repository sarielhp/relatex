package mathexport

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathml"
)

func struckMath(notation, inner string) string {
	return `<menclose notation="` + notation + `"><mrow>` + inner + `</mrow></menclose>`
}

const sumXY = `<mi>x</mi><mo>+</mo><mi>y</mi>`

func TestSpokenStrike(t *testing.T) {
	for inner, want := range map[string]string{
		struckMath(mathml.StrikeUp, `<mi>x</mi>`) + `<mo>=</mo><mn>1</mn>`:     "crossed out x equals 1",
		struckMath(mathml.StrikeDown, sumXY) + `<mo>=</mo><mn>1</mn>`:          "crossed out x plus y, end crossed out equals 1",
		struckMath(mathml.StrikeUp, struckMath(mathml.StrikeUp, `<mi>x</mi>`)): "crossed out crossed out x",
	} {
		if got := Spoken(ParsePaper(mathOf(inner))); got != want {
			t.Errorf("%s: %q, want %q", inner, got, want)
		}
	}
}

func TestStrikeIntents(t *testing.T) {
	root := ParsePaper(mathOf(struckMath(mathml.StrikeUp, struckMath(mathml.StrikeDown, `<mi>x</mi>`)+`<mi>y</mi>`)))
	nameStrikes(root, &strikeNames{})
	written := strings.ReplaceAll(root.String(), "'", `"`)
	for _, want := range []string{
		`intent="_crossed-out:prefix($speech-s1)"`, `intent="_end-crossed-out:postfix(_crossed-out:prefix($speech-s2))"`,
		`arg="speech-s1"`, `arg="speech-s2"`,
	} {
		if !strings.Contains(written, want) {
			t.Errorf("no %s in %s", want, written)
		}
	}
}

func TestStrikeCommands(t *testing.T) {
	for notation, want := range map[string]string{mathml.StrikeUp: "cancel", mathml.StrikeDown: "bcancel", mathml.StrikeUp + " " + mathml.StrikeDown: "xcancel"} {
		node := ParsePaper(mathOf(struckMath(notation, `<mi>x</mi>`))).Elements()[0]
		if got := strikeCommand(node); got != want {
			t.Errorf("%s: %q", notation, got)
		}
	}
}
