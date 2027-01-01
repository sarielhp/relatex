package mathexport

import (
	"strings"
	"testing"
)

// The inner bracket of (1 + (b)²c) was paired with the outer closing one, and the norm around it was heard in pieces (papers6/1388).
func TestABracketEndsAtItsPartnerWithAScript(t *testing.T) {
	const (
		open   = `<mo lspace="0" rspace="0" stretchy="false">(</mo>`
		shut   = `<mo lspace="0" rspace="0" stretchy="false">)</mo>`
		square = `<msup><mpadded depth="0" height="0.5em">` + shut + `</mpadded><mn>2</mn></msup>`
	)
	inner := open + `<mi>b</mi>` + square
	for body, rows := range map[string]string{
		open + `<mn>1</mn><mo>+</mo>` + inner + `<mi>c</mi>` + shut + `<mi>Y</mi>`: "<mrow>" + open + "<mn>1</mn>",
		inner + `<mi>c</mi>` + shut: "",
		inner + `<mi>c</mi>`:        "",
	} {
		root := ParseRaw(`<math>` + body + `</math>`)
		groupFences(root)
		got := strings.ReplaceAll(root.String(), "'", `"`)
		if want := strings.Count(rows, "<mrow>"); strings.Count(got, "<mrow>") != want || !strings.Contains(got, rows) {
			t.Errorf("%s: %s", body, got)
		}
	}
}
