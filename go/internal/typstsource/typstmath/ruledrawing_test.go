package typstmath

import (
	"strings"
	"testing"
)

func placedRule(x, y, width, height, ink string) string {
	return `<mpadded depth="0pt" height="0pt" lspace="` + x + `pt" voffset="` + y + `pt" width="0pt"><mspace depth="0.000000pt" height="` + height + `pt" ` + ink + `width="` + width + `pt"/></mpadded>`
}

// The boxes of a Young diagram are rules (papers/0187, eq. (22)): a drawing. \vcenter lowered it by 5pt, which only its box records.
func TestRulesOfABoxAreADrawing(t *testing.T) {
	const ink = `mathbackground="#000000" `
	sides := placedRule("0.4", "2", "9", "6", "") + placedRule("0", "0", "0.4", "10", ink) + placedRule("9.6", "0", "0.4", "10", ink) + placedRule("0", "9.6", "10", "0.4", ink)
	box := func(content string) string {
		return `<math><mi>a</mi><mpadded depth="5pt" height="5pt" width="10pt"><mpadded depth="0pt" height="0pt" lspace="0pt" voffset="0pt" width="0pt"><mrow><mpadded depth="0pt" height="10pt" width="10pt"><mrow>` +
			content + `</mrow></mpadded></mrow></mpadded></mpadded></math>`
	}
	want := `a #box(width: 9.96pt, height: 9.96pt, baseline: 4.98pt)[` +
		`#place(top + left, dx: 0pt, dy: 0pt, rect(width: 0.4pt, height: 9.96pt, fill: black))` +
		`#place(top + left, dx: 9.56pt, dy: 0pt, rect(width: 0.4pt, height: 9.96pt, fill: black))` +
		`#place(top + left, dx: 0pt, dy: 0pt, rect(width: 9.96pt, height: 0.4pt, fill: black))` +
		`#place(top + left, dx: 0pt, dy: 9.56pt, rect(width: 9.96pt, height: 0.4pt, fill: rgb("#ff0000")))]`
	if got := (&MathWriter{}).Convert(box(sides + placedRule("0", "0", "10", "0.4", `mathbackground="#ff0000" `))); got != want {
		t.Errorf("drawing = %q\nwant %q", got, want)
	}
	// A tableau's entry stands in its box, 3pt above the box's foot.
	const entry = `<mpadded depth="0pt" height="0pt" lspace="2pt" voffset="3pt" width="0pt"><mrow><mn>7</mn></mrow></mpadded>`
	bottomRule := placedRule("0", "0", "10", "0.4", ink)
	if got := (&MathWriter{}).Convert(box(entry + sides + bottomRule)); !strings.Contains(got, "#place(bottom + left, dx: 1.99pt, dy: -2.99pt, $7$)]") {
		t.Errorf("tableau = %q, want the entry in its box", got)
	}
	// A tabloid has rules above and below its entries alone.
	tabloid := entry + strings.Replace(entry, `lspace="2pt"`, `lspace="6pt"`, 1) + bottomRule + bottomRule + placedRule("0", "9.6", "10", "0.4", ink) + placedRule("5", "9.6", "5", "0.4", ink)
	if got := (&MathWriter{}).Convert(box(tabloid)); strings.Count(got, "$7$") != 2 || strings.Count(got, "rect(") != 4 {
		t.Errorf("tabloid = %q", got)
	}
	// Two entries in one box are no tableau; three rules are no box, and a character among the rules is set as before.
	for _, content := range []string{entry + entry + entry + sides + bottomRule, sides, sides + placedRule("0", "0", "10", "0.4", ink) + "<mi>x</mi>"} {
		if got := (&MathWriter{}).Convert(box(content)); strings.Contains(got, "#place(") {
			t.Errorf("%s is no drawing: %q", content, got)
		}
	}
}

// Two uprights on a line are a sign (independence, papers/0059); a line with uprights at its ends is a box that lost
// a side, and a line alone no drawing.
func TestUprightsOnALineAreASign(t *testing.T) {
	const ink = `mathbackground="#000000" `
	sign := func(rules string) string {
		return (&MathWriter{}).Convert(`<math><mi>Z</mi><mpadded depth="0pt" height="8pt" width="9pt"><mrow>` + rules + `</mrow></mpadded><mi>Y</mi></math>`)
	}
	line := placedRule("0", "0", "9", "0.4", ink)
	if got := sign(line + placedRule("2.8", "0", "0.4", "8", ink) + placedRule("5.8", "0", "0.4", "8", ink)); strings.Count(got, "rect(") != 3 {
		t.Errorf("sign = %q, want its three rules", got)
	}
	for _, rules := range []string{line, line + placedRule("0", "0", "0.4", "8", ink) + placedRule("8.6", "0", "0.4", "8", ink)} {
		if got := sign(rules); got != "Z Y" {
			t.Errorf("%s = %q, want no drawing", rules, got)
		}
	}
}
