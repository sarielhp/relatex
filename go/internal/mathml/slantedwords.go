package mathml

import (
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/mathtokens"
)

// ItalicClass is the class of an mtext whose words TeX set in the italic font of the text around the formula: \text in a theorem.
const ItalicClass = "italic"

// SlantWords marks the words of a formula that TeX printed in an italic text font. printed are the characters of the formula in the
// order TeX shipped them; where they are not the formula's own letters, one for one, a word is found by itself.
func SlantWords(root *Node, printed []PrintedLetter) (changed bool) {
	shipped, written := matchedLetters(root, printed)
	if shipped == nil {
		return slantFoundWords(root, printed)
	}
	for start := 0; start < len(written); {
		end := start + 1
		for end < len(written) && written[end].token == written[start].token {
			end++
		}
		if token := written[start].token; token.Name == "mtext" && slantedWord(token, shipped[start:end]) {
			token.addClass(ItalicClass)
			changed = true
		}
		start = end
	}
	return changed
}

// slantFoundWords marks the words that stand among the printed letters in italics, everywhere they stand (papers6/0598).
func slantFoundWords(root *Node, printed []PrintedLetter) (changed bool) {
	shipped := []styledLetter{}
	for _, letter := range printed {
		shipped = append(shipped, readLetters(letter.Text, letter.Style)...)
	}
	for _, token := range rowTokens(root, true) {
		word := readLetters(token.string(), tokenStyle(token))
		if token.Name != "mtext" || len(word) < 2 {
			continue
		}
		found, slanted := false, true
		for start := range max(0, len(shipped)-len(word)+1) {
			if own := shipped[start : start+len(word)]; sameSequence(own, word) {
				found, slanted = true, slanted && slantedWord(token, own)
			}
		}
		if found && slanted {
			token.addClass(ItalicClass)
			changed = true
		}
	}
	return changed
}

// matchedLetters are the printed letters of a formula and its own, one for one; nil where they differ. The number of the equation
// may be printed before or after the formula and be no part of it (papers4/0935).
func matchedLetters(root *Node, printed []PrintedLetter) (shipped, written []styledLetter) {
	first, last := bracketed(printed)
	for _, letters := range [][]PrintedLetter{printed, printed[first:], printed[:last]} {
		shipped = nil
		for _, letter := range letters {
			shipped = append(shipped, readLetters(letter.Text, letter.Style)...)
		}
		for _, labelsLast := range []bool{true, false} {
			if written = writtenLetters(root, labelsLast); len(written) > 0 && sameSequence(shipped, written) {
				return shipped, written
			}
		}
	}
	return nil, nil
}

// bracketed is where the printed letters go on after a number in brackets at their start, and where one at their end begins.
func bracketed(printed []PrintedLetter) (first, last int) {
	last = len(printed)
	var text strings.Builder
	for index, letter := range printed {
		text.WriteString(letter.Text)
		if tagText.MatchString(text.String()) {
			first = index + 1
			break
		}
	}
	after := ""
	for index, letter := range slices.Backward(printed) {
		if after = letter.Text + after; tagText.MatchString(after) {
			return first, index
		}
	}
	return first, last
}

// slantedWord is whether a token with these printed letters is a word in an italic text font, or in a slanted sans-serif one that its class
// names (papers5/1185), and not marked so. A letter of an italic alphabet (𝒗) is slanted by itself.
func slantedWord(token *Node, printed []styledLetter) bool {
	classes := strings.Fields(token.Attr("class"))
	return !slices.Contains(classes, ItalicClass) && strings.ContainsFunc(token.string(), unicode.IsLetter) && !italicAlphabet(token) &&
		!slices.ContainsFunc(printed, func(letter styledLetter) bool {
			known := letter.style.Alphabet == "" || letter.style.Alphabet == "sans-serif" && slices.Contains(classes, SansClass)
			return !letter.style.Italic || !known
		})
}

// italicAlphabet is whether a token has letters of an italic alphabet.
func italicAlphabet(token *Node) bool {
	return strings.ContainsFunc(token.string(), func(character rune) bool {
		_, variant, _ := mathtokens.DecodeAlphabet(character)
		return strings.Contains(variant, "italic")
	})
}
