package reading

import (
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// lastSpoken is the last of the accented letters that speech programs know as one character (Latin-1 and Latin Extended).
const lastSpoken = 0x24F

// composedLetter is a letter and its accent, which TeX set as two glyphs (\'e in the old encodings), as the one character
// Unicode has for them. Written as two, a screen reader's voice says "kayf" for "Café" and "kech" for "Čech". The letters
// with rarer marks (ṭ, ẽ, ệ) stay two characters: as one, the voice spells their code.
func composedLetter(text string) string {
	letter, size := utf8.DecodeRuneInString(text)
	mark, rest := utf8.DecodeRuneInString(text[size:])
	if !unicode.IsLetter(letter) || !unicode.Is(unicode.Mn, mark) || size+rest != len(text) {
		return text
	}
	composed := norm.NFC.String(text)
	if one, length := utf8.DecodeRuneInString(composed); length == len(composed) && one <= lastSpoken {
		return composed
	}
	return text
}

// withMark is a text and what follows it; an accent alone (a mark under a letter) is of the text's last letter.
func withMark(text, next string) string {
	mark, size := utf8.DecodeRuneInString(next)
	if size != len(next) || !unicode.Is(unicode.Mn, mark) {
		return text + next
	}
	_, last := utf8.DecodeLastRuneInString(text)
	return text[:len(text)-last] + composedLetter(text[len(text)-last:]+next)
}
