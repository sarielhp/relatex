package reading

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// closingPunctuation are the marks that may close a word.
const closingPunctuation = ".,;:!?)]}"

// dropCancelledPunctuationSpaces removes a text item's word space before a closing
// punctuation mark when the collector's candidate text for the same box set none
// there. A theorem head like \newtheorem{notation}{Notation\!\!} packs the empty
// number's glue before the punctuation and pulls it back with the negative spaces:
// the flow records the glue as a word space, the candidate text ignores a finite
// \hskip and reads "Notation.", and the printed PDF is solid ("Notation.").
func dropCancelledPunctuationSpaces(in *StreamInput) {
	type readBox struct {
		entity any
		items  []*FlowItem
		drops  map[int64]bool
	}
	var boxes []readBox
	for _, candidate := range in.FlowCandidates {
		if !candidate.hasCandidate {
			continue
		}
		drops := map[int64]bool{}
		for _, slot := range cancelledPunctuationSpaces(candidate.Items, candidate.candidate) {
			drops[slot] = true
			dropSpace(candidate.Items[slot-1])
		}
		if len(drops) > 0 {
			boxes = append(boxes, readBox{entity: candidate.Entity, items: candidate.Items, drops: drops})
		}
	}
	// TeX repacks a theorem head's box at the paragraph that reads it: the paragraph's
	// leading items are the same glyphs, so the space the head box cancelled is the
	// paragraph's to drop too.
	for _, candidate := range in.FlowCandidates {
		for _, box := range boxes {
			if box.items == nil || len(box.items) > len(candidate.Items) ||
				!equalValues(candidate.Entity, box.entity) || !sameItemPrefix(candidate.Items, box.items) {
				continue
			}
			for slot := range box.drops {
				dropSpace(candidate.Items[slot-1])
			}
		}
	}
}

func dropSpace(item *FlowItem) {
	item.Space, item.HasSpace = "", true
}

// sameItemPrefix: items opens with prefix, its glyphs and styles apart from a word space.
func sameItemPrefix(items, prefix []*FlowItem) bool {
	for index, item := range prefix {
		other := items[index]
		if item.Text != other.Text || item.Type != other.Type || item.HasText != other.HasText ||
			!equalValues(item.Style, other.Style) || item.Font != other.Font {
			return false
		}
	}
	return true
}

// cancelledPunctuationSpaces returns the 1-based slots whose recorded word space the
// candidate text lacks. It returns none when the flow and candidate text differ
// outside spaces: another capture read part of the box already (a theorem head read
// as its paragraph's leading label), so the texts no longer line up.
func cancelledPunctuationSpaces(items []*FlowItem, candidate string) []int64 {
	flow, first := flowCharacters(items)
	candidateChars, candidateSpace := textWithoutSpaces(candidate)
	if string(flow) != string(candidateChars) {
		return nil
	}
	var slots []int64
	// The first item's space may belong to the box before it (\eqref{a},\eqref{b}: the comma's
	// owner starts a new box, but the paragraph's glue before it stays in the flow). The candidate
	// text is this box's own, so it holds the space only when the box set one itself.
	if len(items) > 0 {
		item := items[0]
		start, seen := first[0]
		if item.Space != "" && closingPunctuationMark(item.Text) && seen &&
			start < len(candidateSpace) && !candidateSpace[start] {
			slots = append(slots, 1)
		}
	}
	for index := 1; index < len(items); index++ {
		item := items[index]
		if item.Space == "" || !closingPunctuationMark(item.Text) || !endsInWord(items[index-1].Text) {
			continue
		}
		start, seen := first[index]
		if !seen || start >= len(candidateSpace) || candidateSpace[start] {
			continue
		}
		slots = append(slots, int64(index+1))
	}
	return slots
}

// flowCharacters is the items' text without spaces, and where each item's text starts.
func flowCharacters(items []*FlowItem) ([]rune, map[int]int) {
	chars := make([]rune, 0, len(items))
	first := make(map[int]int, len(items))
	for index, item := range items {
		if item.Text == "" {
			continue
		}
		first[index] = len(chars)
		chars = append(chars, []rune(item.Text)...)
	}
	return chars, first
}

// withoutSpaces is text without white space, with whether a space stood before each character.
func textWithoutSpaces(text string) ([]rune, []bool) {
	chars := make([]rune, 0, len(text))
	spaces := make([]bool, 0, len(text))
	pending := false
	for _, char := range text {
		if unicode.IsSpace(char) {
			pending = true
			continue
		}
		chars = append(chars, char)
		spaces = append(spaces, pending)
		pending = false
	}
	return chars, spaces
}

// closingPunctuationMark: text is exactly one closing punctuation mark (all ASCII).
func closingPunctuationMark(text string) bool {
	return len(text) == 1 && strings.ContainsRune(closingPunctuation, rune(text[0]))
}

// endsInWord: the text's last character is a letter or digit.
func endsInWord(text string) bool {
	char, _ := utf8.DecodeLastRuneInString(text)
	return unicode.IsLetter(char) || unicode.IsDigit(char)
}

// countTextItems is the number of text items the candidate's glyph count covers.
func countTextItems(items []*FlowItem) int64 {
	count := int64(0)
	for _, item := range items {
		if item.Text != "" {
			count++
		}
	}
	return count
}
