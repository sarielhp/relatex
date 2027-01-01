package mathexport

import (
	"strings"
	"testing"
)

const mathOpen = `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block">`

func placedAt(offset, inner string) string {
	return `<mpadded width="0pt" height="0pt" depth="0pt" lspace="0.000000pt" voffset="` + offset + `">` + inner + `</mpadded>`
}

// The rows of a centred array stand where TeX centred its box (papers3/0747: the first row of equation (3) stood above
// the box of the display and was cut off).
func TestCentredArrayStandsInItsBox(t *testing.T) {
	array := `<mpadded width="50pt" height="38pt" depth="4pt"><mrow>` + placedAt("28.000000pt", "<mi>a</mi>") + placedAt("0.000000pt", "<mi>b</mi>") + `</mrow></mpadded>`
	box := func(width, height, depth string) *Node {
		root := ParsePaper(mathOpen + `<mpadded width="` + width + `" height="` + height + `" depth="` + depth + `">` +
			placedAt("0.000000pt", "<mrow><mstyle>"+array+"</mstyle></mrow>") + `</mpadded></math>`)
		FitToPage(root, 0)
		return root
	}
	centred := box("50pt", "24pt", "18pt").String()
	for _, want := range []string{"voffset='14.000000pt'", "voffset='-14.000000pt'"} {
		if !strings.Contains(centred, want) {
			t.Errorf("centred array: no %s in %s", want, centred)
		}
	}
	for name, other := range map[string]*Node{"another width": box("60pt", "24pt", "18pt"), "another height": box("50pt", "24pt", "20pt"),
		"the same baseline": box("50pt", "38pt", "4pt")} {
		if !strings.Contains(other.String(), "voffset='28.000000pt'") {
			t.Errorf("%s: the rows moved: %s", name, other)
		}
	}
}

// An array its author raised (books/0007: the inference rules above the last line were cut off) keeps its place, and the
// rows carry the lift: an offset of the box moves the ink out of what the browser lays out.
func TestRaisedArrayStandsInItsBox(t *testing.T) {
	for lift, want := range map[string]string{"-14pt": "voffset='14.000000pt'", "-13pt": "voffset='28pt'"} {
		root := ParsePaper(mathOpen + `<mpadded width="50pt" height="24pt" depth="18pt" voffset="` + lift + `">` +
			`<mpadded width="50pt" height="38pt" depth="4pt"><mrow>` + placedAt("28pt", "<mi>a</mi>") + `</mrow></mpadded></mpadded></math>`)
		FitToPage(root, 0)
		if got := root.String(); !strings.Contains(got, want) || strings.Contains(got, "voffset='"+lift+"'") != (lift == "-13pt") {
			t.Errorf("lift %s: %s", lift, got)
		}
	}
}

// A box keeps TeX's size as a strut and grows; that of a sized delimiter keeps its size.
func TestBoxesGrow(t *testing.T) {
	root := ParsePaper(mathOpen + `<mpadded width="50pt" height="38pt" depth="4pt"><mrow>` + placedAt("28pt", "<mi>a</mi>") + placedAt("-3pt", "<mi>b</mi>") +
		placedAt("9pt", `<mspace width="3pt"/>`) +
		placedAt("0pt", `<mpadded width="9pt" height="7pt" depth="1pt"><mtext>c</mtext></mpadded>`) +
		placedAt("0pt", `<mpadded width="4pt" height="9pt" depth="3pt"><mrow><mo minsize="12pt">(</mo></mrow></mpadded>`) + `</mrow></mpadded></math>`)
	growBoxes(root)
	got := root.String()
	for _, want := range []string{
		`<mpadded width='50pt'><mspace depth='4pt' height='38pt' width='0pt'/>`,
		`<mpadded lspace='0.000000pt' style='padding-top:28pt;margin-bottom:-28pt' voffset='28pt' width='0pt'>`,
		`<mpadded lspace='0.000000pt' style='padding-top:9pt;margin-bottom:-9pt;transform:translateX(-3pt) translateY(-9pt)' voffset='9pt' width='0pt'><mspace `,
		`<mpadded lspace='0.000000pt' style='padding-bottom:3pt' voffset='-3pt' width='0pt'>`,
		`<mpadded width='9pt'><mspace depth='1pt' height='7pt' width='0pt'/><mtext>`,
		`<mpadded depth='3pt' height='9pt' width='4pt'><mrow><mo `,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	for _, width := range []string{"9pt", "0pt"} {
		size := `width="` + width + `" height="0pt" depth="0pt"`
		author := ParsePaper(mathOpen + `<mpadded ` + size + `>` + placedAt("4pt", "<mi>a</mi>") + `</mpadded></math>`)
		growBoxes(author)
		if got := author.String(); !strings.Contains(got, "<mpadded depth='0pt' height='0pt' width='"+width+"'>") {
			t.Errorf("a box its author gave no height grew: %s", got)
		}
	}
}

// A raised rule with its name beside it moves as a whole, as one alone does; a raised word keeps the room above it (books/0007).
func TestARaisedRuleMovesWithItsName(t *testing.T) {
	word := `<mpadded width="30pt" height="7pt" depth="2pt"><mtext>Form</mtext></mpadded>`
	for depth, want := range map[string]string{"15pt": "position:relative;bottom:10pt", "3pt": "padding-top:10pt"} {
		rule := `<mpadded width="90pt" height="20pt" depth="` + depth + `"><mi>a</mi></mpadded>`
		root := ParsePaper(mathOpen + `<mpadded width="120pt" height="30pt" depth="5pt">` + placedAt("10pt", `<mrow>`+rule+word+`</mrow>`) + `</mpadded></math>`)
		growBoxes(root)
		if got := root.String(); !strings.Contains(got, want) {
			t.Errorf("depth %s: %s", depth, got)
		}
		above := ParsePaper(mathOpen + `<mfrac>` + placedAt("10pt", rule) + `<mi>b</mi></mfrac></math>`)
		growBoxes(above)
		if got := above.String(); !strings.Contains(got, "padding-top:10pt") {
			t.Errorf("over a line, depth %s: %s", depth, got)
		}
	}
}
