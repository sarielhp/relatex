package pdftag

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// How far below its letter's baseline, in ems of the letter's font, a mark set under it may stand; one of less than leastDrop
// stands on the line, as a full stop does. A macron hangs lower: its glyph is drawn above its own baseline.
const (
	leastDrop    = 0.05
	lowestMark   = 0.5
	lowestMacron = 1.0 // under a descender: 0.93
	usualSize    = 10  // of a letter whose size the layout does not give
)

// commaLetters are the letters Unicode names with a cedilla though the sign under them is a comma (Latvian).
const commaLetters = "GKkLlNnRr"

// markUnder is the combining mark of a full stop, a macron or a comma painted under the letter before it, as \d, \b and
// \textcommabelow set them, lower than the line and under the letter's box, or of a cedilla or an ogonek there. 0 for any other sign.
func markUnder(base, sign paintedGlyph) rune {
	drop := sign.baseline[1] - base.baseline[1] // the page is measured from its top
	centre := sign.baseline[0] + float64(sign.advance/2)
	under := centre >= base.baseline[0] && centre <= base.baseline[0]+base.advance
	if mark := accentMark(sign.text); (mark == '\u0327' || mark == '\u0328') && under && sameBaseline(base, sign) {
		return mark // it hangs by its own shape, and under a narrow letter it reaches the next one
	}
	text := string(normalized(sign.text))
	macron := text == "¯" || text == "\u0304"
	em := base.size
	if em <= 0 {
		em = usualSize
	}
	if drop < leastDrop*em || drop > lowestMacron*em || drop > lowestMark*em && !macron || !under {
		return 0
	}
	switch {
	case text == ".":
		return '\u0323'
	case text == ",":
		if strings.Contains(commaLetters, base.text) {
			return '\u0327'
		}
		return '\u0326'
	case macron:
		return '\u0331'
	}
	return 0
}

// underAccented is the letter that an accented letter, painted in two glyphs, and the sign painted next are together, as
// Vi\d{\^e}t sets it: "ệ" of the circumflex, the e and the full stop. "" for any other sign.
func underAccented(painted map[int][]paintedGlyph, read []readRune, at int, accented string) string {
	if accented == "" || at+2 >= len(read) || !read[at+2].single {
		return ""
	}
	first, sign := read[at].ref, read[at+2].ref
	glyphs := painted[first.page]
	if sign != (glyphRef{first.page, first.index + 2}) || sign.index >= len(glyphs) {
		return ""
	}
	base := glyphs[first.index+1]
	if accentOver(glyphs, first.index) == 0 {
		base = glyphs[first.index]
	}
	mark := markUnder(base, glyphs[sign.index])
	if mark == 0 {
		return ""
	}
	return norm.NFC.String(accented + string(mark))
}
