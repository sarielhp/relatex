package mathml

import (
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/mathtokens"
)

// ItalicLetters makes the letters of a formula italic that came as upright ones and that TeX printed in an italic font: LuaMML knows
// Computer Modern's math italic and gives the letters of a font it does not know (fouriernc's fncmii, papers5/1370) as upright. An
// italic letter is an mi without a variant. printed are the characters of the formula in the order TeX shipped them; where they are
// not the formula's own letters, one for one, a letter is italic when all its prints are. A name of several letters (\mathit{best}) gets the
// italic letters of the mathematical alphabet, as LuaMML writes it where it knows the font (papers4/0999).
func ItalicLetters(root *Node, printed []PrintedLetter) (changed bool) {
	shipped, written := matchedLetters(root, printed)
	if shipped == nil {
		shipped, written = nil, writtenLetters(root, true)
		for _, letter := range printed {
			shipped = append(shipped, readLetters(letter.Text, letter.Style)...)
		}
	}
	matched := sameSequence(shipped, written)
	for index, letter := range written {
		if !uprightLetter(letter.token) || matched && !plainItalic(shipped[index]) || !matched && !allItalic(letter.base, shipped, written) {
			continue
		}
		letter.token.dropAttr("mathvariant")
		letter.token.dropAttr("data-relatex-plain")
		changed = true
	}
	for start := 0; start < len(written); {
		end := start + 1
		for end < len(written) && written[end].token == written[start].token {
			end++
		}
		if name := written[start:end]; uprightName(name) && (matched && allPlainItalic(shipped[start:end]) || !matched && italicName(name, shipped)) {
			name[0].token.setText(italicText(name))
			name[0].token.dropAttr("mathvariant")
			changed = true
		}
		start = end
	}
	return changed
}

// uprightName is whether these are all the letters of one token, a name of several Latin letters set upright.
func uprightName(name []styledLetter) bool {
	token := name[0].token
	return token.Name == "mi" && token.Attr("mathvariant") == "normal" && len(name) > 1 && len(name) == len([]rune(token.string())) &&
		!slices.ContainsFunc(name, func(letter styledLetter) bool { return italicText([]styledLetter{letter}) == "" })
}

func allPlainItalic(letters []styledLetter) bool {
	return !slices.ContainsFunc(letters, func(letter styledLetter) bool { return !plainItalic(letter) })
}

// italicName is whether a name stands among the printed letters, in italics everywhere.
func italicName(name, shipped []styledLetter) bool {
	found := false
	for start := range max(0, len(shipped)-len(name)+1) {
		if own := shipped[start : start+len(name)]; sameSequence(own, name) {
			if !allPlainItalic(own) {
				return false
			}
			found = true
		}
	}
	return found
}

// italicText are Latin letters in the italic of the mathematical alphabet, "" when one is no such letter.
func italicText(letters []styledLetter) string {
	var text strings.Builder
	for _, letter := range letters {
		italic, ok := mathtokens.EncodeAlphabet(letter.own, "italic")
		if !ok || len(letter.own) != 1 {
			return ""
		}
		text.WriteString(italic)
	}
	return text.String()
}

// uprightLetter is whether a token is one Latin or Greek letter set upright.
func uprightLetter(token *Node) bool {
	text := []rune(token.string())
	return token.Name == "mi" && token.Attr("mathvariant") == "normal" && len(text) == 1 && text[0] != 'ı' && text[0] != 'ȷ' &&
		(unicode.In(text[0], unicode.Latin) && text[0] < 0x250 || unicode.In(text[0], unicode.Greek))
}

func plainItalic(letter styledLetter) bool { return letter.style.Plain() && letter.style.Italic }

// allItalic is whether a letter was printed at least as often as it is written, and in italics alone.
func allItalic(base string, shipped, written []styledLetter) bool {
	same := func(letter styledLetter) bool { return letter.base == base }
	prints, places := 0, 0
	for _, letter := range shipped {
		if same(letter) {
			if !plainItalic(letter) {
				return false
			}
			prints++
		}
	}
	for _, letter := range written {
		if same(letter) {
			places++
		}
	}
	return prints > 0 && places <= prints
}
