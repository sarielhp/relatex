package mathexport

// suite: unit

import (
	"strings"
	"testing"
)

func TestWordsEndWhereTheirLettersDo(t *testing.T) {
	words := func(style string) *Node { return ParseRaw(`<mtext` + style + `>enemies</mtext>`) }
	for _, own := range []struct {
		name, style string
		distance    float64
		closed      bool
	}{
		{"letters of the page's width", "", 38, false},
		{"wider letters", "", 48, true},
		{"wider letters and a space", ` style="padding-inline-end:0.300em"`, 52, true},
		{"a box of its own width", "", 90, false},
		{"small capitals", ` class="smallcaps"`, 52, true},
		{"narrower letters of a face", ` class="words-serif"`, 38, true},
		{"a face in a box of its own width", ` class="words-serif"`, 90, false},
	} {
		if printedWider(words(own.style), own.distance) != own.closed {
			t.Errorf("%s: closed %v", own.name, !own.closed)
		}
	}
	if rule := ParseRaw(`<mtext>_</mtext>`); !printedWider(rule, 8.97) || printedWider(rule, 20) {
		t.Error("the space behind an underscore stays, or that of a box of its own width goes")
	}
}

func TestWordsOfAScriptEndWhereTheirLettersDo(t *testing.T) {
	const box = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>E</mi><mpadded width="17.9pt" height="3.7pt" depth="0.0pt">` +
		`<mpadded width="0.0pt" height="0.0pt" depth="0.0pt" lspace="0.0pt" voffset="0.0pt"><mtext>max</mtext></mpadded></mpadded></msub></math>`
	page := colouredPage(box, nil)
	if strings.Count(page, noWider) != 2 || !strings.Contains(page, `width='17.9`) {
		t.Errorf("the text keeps the room of TeX's wider letters, or its box lost TeX's width: %s", page)
	}
}
