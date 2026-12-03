package pdftag

import (
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// modelSpacingAccents are the spacing forms of accents TeX may leave beside their letter in the model's text (a
// cedilla set apart: "Hazırbas¸", papers6/1147), with the combining mark each stands for.
var modelSpacingAccents = map[rune]rune{'¸': '̧', '˛': '̨', 'ˇ': '̌', '˘': '̆'}

// composeSpacingAccents puts a letter and a spacing accent right after it together, as the page shows them
// (ş): the model's text only, so the expected text and the alignment read the letter the glyph paints;
// the comparison's normalization is untouched. A spacing accent after no letter stays as it is.
func composeSpacingAccents(text string) string {
	runes := []rune(text)
	changed := false
	out := make([]rune, 0, len(runes))
	for _, r := range runes {
		if mark, ok := modelSpacingAccents[r]; ok && len(out) > 0 && unicode.IsLetter(out[len(out)-1]) {
			composed := []rune(norm.NFC.String(string([]rune{out[len(out)-1], mark})))
			if len(composed) == 1 {
				out[len(out)-1] = composed[0]
				changed = true
				continue
			}
		}
		out = append(out, r)
	}
	if !changed {
		return text
	}
	return string(out)
}
