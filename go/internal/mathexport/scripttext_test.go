package mathexport

import (
	"fmt"
	"strings"
	"testing"
)

// \mbox{F} of a subscript is printed in the size of the text, \text{F} of amsmath in that of a script (papers4/0996).
func TestATextOfAScriptKeepsItsPrintedSize(t *testing.T) {
	const box = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>S</mi><mpadded width="%[1]s"><mspace depth="0pt" height="8pt" width="0pt"/><mrow><mpadded lspace="0pt" voffset="0pt" width="0pt">%[2]s</mpadded></mrow></mpadded></msub></math>`
	for _, test := range []struct {
		width, text string
		full        bool
	}{
		{"7.806724pt", "<mtext>F</mtext>", true}, {"5.49pt", "<mtext>F</mtext>", false}, {"6.24pt", "<mtext>F</mtext>", false}, {"21.930571pt", "<mtext>F,res</mtext>", false}, {"10.953452pt", "<mtext>eff</mtext>", false},
		{"27.06pt", "<mtext>Shell</mtext>", true}, {"9.298pt", "<mtext>ℚ</mtext>", true}, {"6.51pt", "<mtext>ℚ</mtext>", false}, {"7.8pt", "<mtext>𝐅</mtext>", false}, {"7.8pt", `<mtext class="bold">F</mtext>`, false},
		{"7.8pt", `<mtext data-relatex-face="serif m n">F</mtext>`, true}, {"7.8pt", `<mtext data-relatex-face="serif m it">F</mtext>`, false},
	} {
		page := ProjectPage(ParsePaper(fmt.Sprintf(box, test.width, test.text)), map[string]any{}, nil)
		if got := strings.Contains(page, "<mstyle class='printed-size' scriptlevel='0'><mtext"); got != test.full {
			t.Errorf("%s in a box of %s: full size %v, want %v: %s", test.text, test.width, got, test.full, page)
		}
	}
	// A box as wide as the letters of the text and no higher than those of a script (papers6/0689).
	low := `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>u</mi><mpadded width="26pt" height="%s" depth="0pt"><mrow><mpadded depth="0pt" height="0pt" lspace="0pt" voffset="0pt" width="0pt"><mtext>leads</mtext></mpadded></mrow></mpadded></msub></math>`
	for height, full := range map[string]bool{"6.8pt": false, "8.1pt": true} {
		if page := ProjectPage(ParsePaper(fmt.Sprintf(low, height)), map[string]any{}, nil); strings.Contains(page, "printed-size") != full {
			t.Errorf("a box %s high: want full size %v: %s", height, full, page)
		}
	}
	// The space of \text{ NLO} is no part of its letters (papers6/0965); \mbox{ NLO} is as large as the text.
	for width, full := range map[string]bool{"21.51pt": false, "27.4pt": true} {
		spaced := strings.Replace(fmt.Sprintf(box, width, "<mtext>NLO</mtext>"), `lspace="0pt"`, `lspace="1.55pt"`, 1)
		if page := ProjectPage(ParsePaper(spaced), map[string]any{}, nil); strings.Contains(page, "printed-size") != full {
			t.Errorf("after a space in a box of %s: want full size %v: %s", width, full, page)
		}
	}
	// The comma between two marks of an author, a thin space behind it (papers6/0702).
	for width, full := range map[string]bool{"3.686pt": false, "5.34pt": true} {
		comma := strings.Replace(fmt.Sprintf(box, width, "<mtext>,</mtext>"), `<mpadded lspace`, `<mpadded data-relatex-space="0.167em" lspace`, 1)
		if page := ProjectPage(ParsePaper(comma), map[string]any{}, nil); strings.Contains(page, "printed-size") != full {
			t.Errorf("before a space in a box of %s: want full size %v: %s", width, full, page)
		}
	}
	// A script of a script is that small by itself (papers6/0721).
	deep := strings.Replace(fmt.Sprintf(box, "4pt", "<mtext>t</mtext>"), "<mpadded width", `<mpadded height="3.4pt" width`, 1)
	deep = strings.Replace(strings.Replace(deep, "<msub>", "<msub><mi>J</mi><msub>", 1), "</msub>", "</msub></msub>", 1)
	if page := ProjectPage(ParsePaper(deep), map[string]any{}, nil); strings.Contains(page, printedSize) {
		t.Errorf("a script of a script has a size of its own: %s", page)
	}
	// \mbox{\tiny TT} of a script is printed as small as a script of a script (papers6/1110).
	for height, tiny := range map[string]bool{"4.03pt": true, "5.6pt": false} {
		small := strings.Replace(fmt.Sprintf(box, "11.45pt", "<mtext>TT</mtext>"), `height="8pt"`, `height="`+height+`"`, 1)
		small = strings.Replace(small, `<mpadded width`, `<mpadded height="`+height+`" width`, 1)
		if page := ProjectPage(ParsePaper(small), map[string]any{}, nil); strings.Contains(page, "scriptlevel='2'") != tiny {
			t.Errorf("in a box %s high: want tiny %v: %s", height, tiny, page)
		}
	}
}
