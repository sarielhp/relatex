package pagesetup

import (
	"strings"
)

// Counted words: a running line often holds its folio inside other text ("J. Astrophys. Astr.
// (0000) 000: #### Page 3 of 1", papers/0069) or joined to a prefix ("CSCW346:3", papers5/1224;
// "L3", papers6/0470; "p-3", papers6/0689). The folio's place is read from the record itself: a
// word whose number rises with the pages while every other word of its segment stays the same is
// the folio, whatever stands around it; the other numbers of that segment are the same on
// each page and print as recorded.

// furnPageTotalWords are the words LaTeX documents set between a folio and the page total.
var furnPageTotalWords = map[string]bool{"of": true, "/": true, "von": true, "de": true, "sur": true, "di": true}

// furnCountedRef is a segment's word read as a counted number.
type furnCountedRef struct {
	segment             *furnSegment
	index, page, offset int
	lead, number        string
}

// furnMarkCounted marks each segment's counted word: the segment's words, that one's number aside,
// are the words of a segment of another page, and the two numbers differ as the pages do. The text
// before the number moves to the segment's lead, so the word itself reads as a bare folio.
func furnMarkCounted(perPage []map[string][]furnLine) {
	byKey := map[string][]furnCountedRef{}
	for _, ref := range furnSegmentRefs(perPage) {
		for index, word := range ref.segment.words {
			lead, number, ok := furnTrailingNumber(word)
			if !ok {
				continue
			}
			value, _ := folioToken(number)
			key := furnCountedKey(ref.segment.words, index, lead, number)
			byKey[key] = append(byKey[key], furnCountedRef{segment: ref.segment, index: index, page: ref.page,
				offset: value - (ref.page + 1), lead: lead, number: number})
		}
	}
	for _, refs := range byKey {
		pages := map[int]map[int]bool{}
		for _, ref := range refs {
			if pages[ref.offset] == nil {
				pages[ref.offset] = map[int]bool{}
			}
			pages[ref.offset][ref.page] = true
		}
		for _, ref := range refs {
			if len(pages[ref.offset]) >= 2 && ref.segment.counted == 0 {
				ref.segment.counted = ref.index + 1
				ref.segment.lead = ref.lead
				ref.segment.words[ref.index] = ref.number
			}
		}
	}
}

// furnTrailingNumber splits a word into the text before its last number and that number with the
// punctuation around it: "CSCW346:2" is "CSCW346:" and "2", "(3)" is "" and "(3)". False for a word
// that ends in no number.
func furnTrailingNumber(word string) (lead, number string, ok bool) {
	if _, bare := folioToken(word); bare {
		return "", word, true
	}
	end := strings.TrimRight(word, folioPunctuationChars)
	start := len(end)
	for start > 0 && end[start-1] >= '0' && end[start-1] <= '9' {
		start--
	}
	number = word[start:]
	_, ok = folioToken(number)
	return word[:start], number, ok
}

// furnCountedKey is a segment's words with the number of the word at index left out.
func furnCountedKey(words []string, index int, lead, number string) string {
	prefix, suffix := folioPunctuation(number)
	parts := make([]string, len(words))
	copy(parts, words)
	parts[index] = lead + prefix + furnFolioPlaceholder + suffix
	return strings.Join(parts, " ")
}

// furnCountedTotal is the index of a counted segment's page total: the number set after its folio
// with one of furnPageTotalWords between them, -1 when there is none. It is LaTeX's page count of
// its run before the last ("Page 3 of 1", papers/0069; "of 21" on 22 pages, papers2/0414), so it is
// no number of the last page (furntotal.go) and prints as Typst's page count all the same.
func furnCountedTotal(segment *furnSegment) int {
	if segment.counted == 0 || segment.folio != segment.counted-1 || segment.folio+2 >= len(segment.words) {
		return -1
	}
	between, total := segment.words[segment.folio+1], segment.words[segment.folio+2]
	if _, ok := folioToken(total); !ok || !furnPageTotalWords[strings.ToLower(between)] {
		return -1
	}
	return segment.folio + 2
}

// wordText is the word at index as it is printed, the counted word with its lead.
func (s furnSegment) wordText(index int) string {
	if s.counted == index+1 {
		return s.lead + s.words[index]
	}
	return s.words[index]
}

// folioAlone is the segment's folio as a segment of its own, with the text joined before it.
func (s furnSegment) folioAlone() furnSegment {
	alone := furnSegment{words: []string{s.words[s.folio]}, class: s.class, frames: s.frames}
	if s.counted == s.folio+1 {
		alone.counted, alone.lead = 1, s.lead
	}
	return alone
}
