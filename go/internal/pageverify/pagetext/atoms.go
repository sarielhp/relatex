package pagetext

import (
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// The pieces both sides are compared by (atoms.rb): a run of letters, a digit, or one other sign. A space is none
// of them, so a word that a line or an element parts from its brackets reads the same on both sides, while two
// words that run together do not: they are one run of letters.

var (
	// A mark with no letter under it is a piece of an arrow or another sign drawn over its neighbour, left out.
	piece = regexp.MustCompile(`\p{L}[\p{L}\p{M}]*|[^\p{L}\p{M}\t\n\v\f\r ]`)
	// TeX's older fonts print an accented letter as the accent and the letter, one over the other.
	accented = regexp.MustCompile("([´\x60ˆ˜¨¯˘˙˚˝ˇ¸˛])(\\p{L})")
	// What is no printed sign of its own: the pieces of tall brackets, the variation selectors, the soft hyphen, the
	// marks over a letter but for the circle around one (\textcircled), which the page shows as a sign,
	// and the slash of \not, which stands over the sign it strikes.
	nothing = regexp.MustCompile(`[\x{ad}\x{338}\x{20d0}-\x{20dc}\x{20de}-\x{20ff}\x{239b}-\x{23b3}\x{fe00}-\x{fe0f}]`)
	alike   = strings.NewReplacer("’", "'", "‘", "'", "−", "-", "‐", "-", "\u2011", "-",
		// Two double lines, one sign: the mark of a sixth note.
		"∥", "‖",
		// The signs that end a proof: one lozenge in fonts of several names.
		"♢", "◊", "◇", "◊", "⋄", "◊", "\u20dd", "◯")
	dotless = strings.NewReplacer("ı", "i", "ȷ", "j")
)

var accents = map[string]string{
	"´": "\u0301", "\x60": "\u0300", "ˆ": "\u0302", "˜": "\u0303", "¨": "\u0308", "¯": "\u0304", "˘": "\u0306",
	"˙": "\u0307", "˚": "\u030a", "˝": "\u030b", "ˇ": "\u030c", "¸": "\u0327", "˛": "\u0328",
}

// atom is one compared piece: key is its text without case, word the index of the word it is a piece of.
type atom struct {
	key  string
	word int
}

// atomsOf gives the atoms of the words of one side.
func atomsOf(texts []string) []atom {
	var found []atom
	for word, text := range texts {
		for _, part := range piece.FindAllString(normal(text), -1) {
			found = append(found, atom{strings.ToLower(part), word})
		}
	}
	return found
}

func normal(text string) string {
	composed := accented.ReplaceAllStringFunc(text, func(both string) string {
		parts := accented.FindStringSubmatch(both)
		return dotless.Replace(parts[2]) + accents[parts[1]]
	})
	// mutool drops the letter i after the ligature fi as a second print of the same one (Rafii).
	return strings.ReplaceAll(alike.Replace(norm.NFKC.String(nothing.ReplaceAllString(composed, ""))), "fii", "fi")
}
