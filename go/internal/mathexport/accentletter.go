package mathexport

import "unicode"

// combiningOf are the marks of the accents that stand on one letter, by the names of the words for them.
var combiningOf = map[string]string{"grave": "\u0300", "acute": "\u0301", "hat": "\u0302", "tilde": "\u0303", "bar": "\u0304", "breve": "\u0306",
	"dot": "\u0307", "double-dot": "\u0308", "ring": "\u030A", "check": "\u030C", "vector": "\u20D7"}

// accented is a base under a named accent: the letter with its mark where the text is shown (a contents entry shows ẽ, as the
// heading does), else, and over more than one letter, the words.
func (m altMode) accented(name, base string) string {
	mark, known := combiningOf[name]
	if m.html && known && singleLetter(base) {
		return base + mark
	}
	return name + "(" + base + ")"
}

// singleLetter is whether a text is a single letter or digit, with the marks it already has.
func singleLetter(text string) bool {
	letters := []rune(text)
	if len(letters) == 0 || !unicode.IsLetter(letters[0]) && !unicode.IsDigit(letters[0]) {
		return false
	}
	for _, mark := range letters[1:] {
		if !unicode.Is(unicode.Mn, mark) {
			return false
		}
	}
	return true
}
