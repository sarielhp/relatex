package pagesetup

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// Page totals (W13): a running line "Article number, page 3 of 4" (fancyhdr with
// lastpage's \pageref{LastPage}) holds two numbers, the folio and the document's page
// total. The total is recognised only from the record: the output routine's decoration
// rows (furnrecord.go) end at LaTeX's last page, so the total is the number that, on every
// page, is the folio the last recorded page carries (the last page number plus the folio
// offset). A word i and a later word j of one segment are folio and total on page p when
// their difference is the last page's distance from p: value(j) - value(i) == lastPage -
// p. Nothing else reads as a total: a document without decoration rows, a total LaTeX
// printed stale (another number than its last page), or any other number beside the
// folio keeps the earlier reading (the folio alone).
//
// The total prints as Typst's own final page count (author decision 2026-12-13, case t69):
// Typst's pagination can differ from LaTeX's, and "page 5 of 4" would be wrong.

// furnTotalPlaceholder stands for the page-total token in a segment's line key.
const furnTotalPlaceholder = "\x01"

// furnTotals is what the number after a page's own is compared with: the last page, a deck's total, and whether the pages count through
// words such as "2/6" whose total is neither (a stale one): on two pages at least, as a fraction in a head does not.
type furnTotals struct {
	lastPage, deck int
	counting       bool
}

func furnTotalsOf(refs []furnSegRef, offset, lastPage, deckTotal int) furnTotals {
	counted := map[int]bool{}
	for _, ref := range refs {
		for _, at := range furnFolioCandidates(ref.segment, ref.page, lastPage) {
			if _, _, _, value, _, ok := furnCompoundParts(ref.segment.words[at]); ok && value-(ref.page+1) == offset {
				counted[ref.page] = true
			}
		}
	}
	return furnTotals{lastPage: lastPage, deck: deckTotal, counting: len(counted) > 1}
}

// furnCompoundParts splits a compound folio/total word ("2/6") into its outer
// punctuation, "/" separator, suffix and numbers. Each side must be a bare digit run:
// inner punctuation ("2,/6", "2/(6)") is not accepted.
func furnCompoundParts(word string) (prefix, sep, suffix string, folio, total int, ok bool) {
	trimmed := strings.Trim(word, folioPunctuationChars)
	if trimmed == "" {
		return "", "", "", 0, 0, false
	}
	start := strings.Index(word, trimmed)
	slash := strings.Index(trimmed, "/")
	if start < 0 || slash <= 0 || slash != strings.LastIndex(trimmed, "/") || slash == len(trimmed)-1 {
		return "", "", "", 0, 0, false
	}
	first, second := trimmed[:slash], trimmed[slash+1:]
	if !bareDigitRun(first) || !bareDigitRun(second) {
		return "", "", "", 0, 0, false
	}
	folio, firstErr := strconv.Atoi(first)
	total, secondErr := strconv.Atoi(second)
	if firstErr != nil || secondErr != nil {
		return "", "", "", 0, 0, false
	}
	return word[:start], "/", word[start+len(trimmed):], folio, total, true
}

// bareDigitRun reports a non-empty run of digits (at most six, as folioToken).
func bareDigitRun(word string) bool {
	if word == "" || len(word) > 6 {
		return false
	}
	for _, char := range word {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

// furnRecordLastPage is the last page the output routine's rows record, 0 when none.
func furnRecordLastPage(record furnRecord) int {
	last := 0
	for page := range record {
		last = max(last, page)
	}
	return last
}

// furnTotalIndex is the segment's page-total token index, -1 when it has none.
func (s furnSegment) furnTotalIndex() int {
	return s.total - 1
}

// furnPairedCandidates are the segment's words a later word pairs with as folio and page
// total on the 0-based page, given LaTeX's last page (none when lastPage is 0).
func furnPairedCandidates(segment *furnSegment, page, lastPage int) []int {
	if lastPage <= 0 {
		return nil
	}
	out := []int{}
	for index, word := range segment.words {
		value, ok := folioToken(word)
		if ok && furnTotalAfter(segment, index, value-(page+1)+lastPage) >= 0 {
			out = append(out, index)
		}
	}
	return out
}

// totalJoin is a word between a page number and the total: "3 of 12", "3 / 12". Another one names another number: "Page 3 Revision 12".
var totalJoin = regexp.MustCompile(`^(?i:of|out|von|de|du|sur|di|do|da|av|af|van|od|z|из|pages|\pP+|[|/]+)$`)

// furnTotalAfter is the index of the first word after index whose bare number is total, joined to it by words like "of" only,
// -1 when there is none.
func furnTotalAfter(segment *furnSegment, index, total int) int {
	for at := index + 1; at < len(segment.words) && (at == index+1 || totalJoin.MatchString(segment.words[at-1])); at++ {
		if value, ok := folioToken(segment.words[at]); ok && value == total {
			return at
		}
	}
	return -1
}

// furnMarkTotal marks the segment's page total: the first bare number after its folio
// that is the last recorded page's folio (lastPage plus the offset), else one that is the
// deck total (furnframes.go; 0: none), printed as recorded.
func furnMarkTotal(segment *furnSegment, offset, lastPage, deckTotal int) {
	if segment.folio < 0 {
		return
	}
	if lastPage > 0 {
		segment.total = furnTotalAfter(segment, segment.folio, lastPage+offset) + 1
	}
	if segment.total == 0 && deckTotal == 0 {
		segment.total = furnCountedTotal(segment) + 1
	}
	if segment.total == 0 && deckTotal > 0 {
		segment.total = furnTotalAfter(segment, segment.folio, deckTotal) + 1
		segment.fixed = segment.total > 0
	}
}

// furnTotalText is the page-total token as Typst markup: the final page counter, plus
// the folio offset when the folio prints as the physical page plus the offset (the
// segment then stands in a context already), its end punctuation kept.
func furnTotalText(word string, offset int) string {
	prefix, suffix := folioPunctuation(word)
	return text.Escape(prefix) + furnFinalPageExpr(offset) + text.Escape(suffix)
}

// furnFinalPageExpr is the page total as Typst markup.
func furnFinalPageExpr(offset int) string {
	if offset != 0 {
		return "#{str(counter(page).final().first() + " + fixedShift(offset) + ")}"
	}
	return "#context counter(page).final().first()"
}

// furnFolioTotalText is a compound "N/M" word as Typst markup.
func furnFolioTotalText(word string, offset int) string {
	prefix, sep, suffix, _, _, ok := furnCompoundParts(word)
	if !ok {
		return text.Escape(word)
	}
	folio := "#context counter(page).display()"
	if offset != 0 {
		folio = "#{str(n)}"
	}
	return text.Escape(prefix) + folio + text.Escape(sep) + furnFinalPageExpr(offset) + text.Escape(suffix)
}

// furnFolioFallback is a class's folio-alone pattern (furnFolioOnly), save that a folio
// segment carrying a page total prints whole when every page of the class carries that
// same segment (its words, position class and tokens alike) and there are at least two:
// the line is then the same text on each page, only its numbers counted. A short
// document's one-page classes fall back to all the later pages, whose sides may differ
// (fancyhdr's RO,LE): any page that differs keeps the bare folio.
func furnFolioFallback(collected furnClassData) ([]furnLine, bool) {
	if line, ok := furnTotalLine(collected); ok {
		return []furnLine{line}, true
	}
	return furnFolioOnly(collected)
}

// furnTotalLine is the class's common page-total segment as a line of its own, at the
// first page's size.
func furnTotalLine(collected furnClassData) (furnLine, bool) {
	if collected.inClass < 2 || len(collected.withBand) != collected.inClass {
		return furnLine{}, false
	}
	var common furnLine
	key := ""
	for _, lines := range collected.withBand {
		line, ok := furnTotalSegment(lines)
		if !ok {
			return furnLine{}, false
		}
		lineKey := furnLineKey([]furnLine{line})
		if key == "" {
			common, key = line, lineKey
		} else if lineKey != key {
			return furnLine{}, false
		}
	}
	return common, true
}

// furnTotalSegment is the page's one folio segment with a page total, as a line of its
// own at its line's size; false when the page has none or more than one.
func furnTotalSegment(lines []furnLine) (furnLine, bool) {
	found := furnLine{}
	count := 0
	for _, line := range lines {
		for _, segment := range line.segments {
			if segment.folio >= 0 && segment.total > 0 {
				found = furnLine{segments: []furnSegment{segment}, size: line.size, style: line.style}
				count++
			}
		}
	}
	return found, count == 1
}
