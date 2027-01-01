package paperdoc

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Text written from right to left (Hebrew, Arabic) is recorded with the bracket TeX paints: babel's bidi=basic exchanges
// the two of a pair there, so "(123)" is read as ")123(". The exports write it so, and nothing says that the text runs from
// right to left. That is declared, never repaired here.

var mirroredBrackets = strings.NewReplacer("(", ")", ")", "(", "[", "]", "]", "[", "{", "}", "}", "{")

// declareReversedBrackets declares the texts of the document whose brackets stand in the order they are painted in.
func (b *builder) declareReversedBrackets() {
	count := int64(0)
	for _, node := range b.nodes {
		for _, text := range separateTexts(node.Content, nil) {
			if reversedBrackets(text) {
				count++
			}
		}
	}
	if count > 0 {
		b.diagnostics.Add("text.brackets_reversed", fmt.Sprintf("the brackets of %d texts written from right to left are exported "+
			"the wrong way round, closing before opening, and the texts are not marked with their direction", count), count)
	}
}

// separateTexts are the text of the content and that of each table cell in it: a bracket in one closes none in another.
func separateTexts(content []*Span, texts []string) []string {
	own := strings.Builder{}
	for _, span := range content {
		if span.Type == "text" && span.Text != nil {
			own.WriteString(*span.Text)
		}
		if span.Type == "table_grid" && span.Grid != nil {
			for _, cell := range span.Grid.Cells {
				texts = separateTexts(cell.Content, texts)
			}
		}
	}
	return append(texts, own.String())
}

// reversedBrackets tells a text with a bracket that closes before its counterpart opens, one of the two beside letters
// written from right to left. Brackets that pair as they stand are left out first, as those of a sentence around the
// words are; the single bracket of an enumeration ("א)") has no counterpart.
func reversedBrackets(text string) bool {
	letters := []rune(text)
	closed := []int{}
	for _, at := range unpairedBrackets(letters) {
		if strings.ContainsRune(")]}", letters[at]) {
			closed = append(closed, at)
			continue
		}
		last := len(closed) - 1
		if last < 0 || mirroredBrackets.Replace(string(letters[at])) != string(letters[closed[last]]) {
			continue
		}
		if besideRightToLeft(letters, at) || besideRightToLeft(letters, closed[last]) {
			return true
		}
		closed = closed[:last]
	}
	return false
}

// unpairedBrackets are the places of the brackets of a text that close or open nothing.
func unpairedBrackets(letters []rune) []int {
	open, unpaired := []int{}, []int{}
	for at, r := range letters {
		switch r {
		case '(', '[', '{':
			open = append(open, at)
		case ')', ']', '}':
			if last := len(open) - 1; last >= 0 && mirroredBrackets.Replace(string(r)) == string(letters[open[last]]) {
				open = open[:last]
			} else {
				unpaired = append(unpaired, at)
			}
		}
	}
	return slices.Sorted(slices.Values(append(unpaired, open...)))
}

// besideRightToLeft says whether the nearest letter before or after the place is written from right to left.
func besideRightToLeft(letters []rune, at int) bool {
	before := letters[:at]
	if last := lastLetter(before); last >= 0 && rightToLeft(before[last]) {
		return true
	}
	next := slices.IndexFunc(letters[at:], unicode.IsLetter)
	return next >= 0 && rightToLeft(letters[at+next])
}

func lastLetter(letters []rune) int {
	for at, letter := range slices.Backward(letters) {
		if unicode.IsLetter(letter) {
			return at
		}
	}
	return -1
}

func rightToLeft(r rune) bool {
	return unicode.In(r, unicode.Hebrew, unicode.Arabic, unicode.Syriac, unicode.Thaana, unicode.Nko)
}
