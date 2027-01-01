package typstmath

import (
	"strings"
	"testing"
)

const line = `<mspace depth="0pt" height="0.4pt" mathbackground="#000000" width="72.27pt"/>`

// A line to write on is drawn as long as printed, alone, beside words, and under a blank.
func TestALineToWriteOnIsDrawn(t *testing.T) {
	placedAt := func(x, what string) string {
		return `<mpadded depth="0pt" height="0pt" lspace="` + x + `" voffset="0pt" width="0pt">` + what + `</mpadded>`
	}
	box := func(content string) string {
		return `<mpadded depth="0pt" height="6.8pt" width="100pt"><mrow>` + content + `</mrow></mpadded>`
	}
	for name, form := range map[string]struct{ mathml, want string }{
		"in the row":       {line, "width: 72pt"},
		"alone in a box":   {box(placedAt("0pt", line)), "width: 72pt"},
		"behind a word":    {box(placedAt("0pt", "<mtext>Name</mtext>") + placedAt("27pt", line)), `"Name" #box(width: 72pt`},
		"under a blank":    {`<munder><mspace width="72.27pt"/><mo>_</mo></munder>`, "underline(#h(72pt))"},
		"over blank parts": {`<mover><mrow><mspace width="36.135pt"/><mspace width="36.135pt"/></mrow><mo>‾</mo></mover>`, "overline(#h(72pt))"},
	} {
		if got := (&MathWriter{}).Convert("<math>" + form.mathml + "</math>"); !strings.Contains(got, form.want) {
			t.Errorf("a line %s = %s, want %s in it", name, got, form.want)
		}
	}
	for name, mathml := range map[string]string{
		"through a word":       box(placedAt("0pt", "<mtext>Name</mtext>") + placedAt("0pt", line)),
		"over other signs":     "<mi>x</mi>" + placedAt("0pt", line) + "<mi>y</mi>",
		"of a sign":            strings.Replace(line, "72.27pt", "6pt", 1),
		"that is only room":    box(placedAt("0pt", "<mtext>Name</mtext>") + placedAt("27pt", strings.Replace(line, ` mathbackground="#000000"`, "", 1))),
		"under a narrow blank": `<munder><mspace width="5pt"/><mo>_</mo></munder>`,
	} {
		if got := (&MathWriter{}).Convert("<math>" + mathml + "</math>"); strings.Contains(got, "#box") || strings.Contains(got, "#h(") || strings.Contains(got, "quad") {
			t.Errorf("a stroke %s is drawn as a line to write on: %s", name, got)
		}
	}
}
