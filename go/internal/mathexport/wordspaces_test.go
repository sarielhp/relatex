package mathexport

import (
	"strings"
	"testing"
)

// The words of a justified line fill the distance to the formula after them; words that need no more room, one word alone, and words before
// another line keep the page's spaces.
func TestWordsOfAJustifiedLineHaveItsSpaces(t *testing.T) {
	formula := func(words, start, offset string) string {
		return `<math><mpadded width="394pt" height="20pt" depth="10pt"><mrow><mpadded width="0pt" height="0pt" depth="0pt" lspace="0pt" voffset="14pt">` +
			`<mtext>` + words + `</mtext></mpadded><mpadded width="0pt" height="0pt" depth="0pt" lspace="` + start + `" voffset="` + offset + `"><mi>x</mi></mpadded></mrow></mpadded></math>`
	}
	for name, test := range map[string]struct {
		words, start, offset string
		spreads              int
	}{
		"a stretched line": {"for every simple root", "125pt", "14pt", 1},
		"its own room":     {"for every simple root", "105pt", "14pt", 0},
		"a far piece":      {"for every simple root", "200pt", "14pt", 0},
		"one word":         {"for", "19pt", "14pt", 0},
		"the next line":    {"for every simple root", "125pt", "0pt", 0},
	} {
		root := ParseRaw(formula(test.words, test.start, test.offset))
		spreadWords(root, nil)
		if got := strings.Count(root.String(), spreadStyle); got != test.spreads {
			t.Errorf("%s: %s", name, root.String())
		}
	}
}
