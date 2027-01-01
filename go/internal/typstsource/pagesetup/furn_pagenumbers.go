package pagesetup

import (
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// documentPageNumbers returns the document's exported per-page printed numbers
// (paperdoc.Document.PageNumbers), or nil when absent.
func documentPageNumbers(document *paperdoc.Document) map[int64]string {
	if document == nil || len(document.PageNumbers) == 0 {
		return nil
	}
	return document.PageNumbers
}

// bareArabicPage parses a trimmed positive arabic page number (1..6 ASCII digits).
func bareArabicPage(label string) (int, bool) {
	if !bareDigitRun(label) {
		return 0, false
	}
	value, err := strconv.Atoi(label)
	return value, err == nil && value >= 1
}

// normalizedPageLabel returns the page's whitespace-collapsed printed label for a
// 0-based page index, and false when absent or empty.
func normalizedPageLabel(pageNumbers map[int64]string, index int) (string, bool) {
	raw, ok := pageNumbers[int64(index+1)]
	if !ok {
		return "", false
	}
	label := strings.Join(strings.Fields(raw), " ")
	return label, label != ""
}

// arabicFolioOffset returns the unique majority offset (printed - physical) over the
// arabic pages of pageNumbers.
func arabicFolioOffset(pageNumbers map[int64]string) (offset int, ok bool) {
	if len(pageNumbers) == 0 {
		return 0, false
	}
	votes := map[int]int{}
	arabicTotal := 0
	for phys, raw := range pageNumbers {
		if phys < 1 {
			continue
		}
		label := strings.Join(strings.Fields(raw), " ")
		value, isArabic := bareArabicPage(label)
		if !isArabic {
			continue
		}
		arabicTotal++
		votes[value-int(phys)]++
	}
	if arabicTotal == 0 {
		return 0, false
	}
	best, bestOffset, tied := 0, 0, false
	for candidate, n := range votes {
		switch {
		case n > best:
			bestOffset, best, tied = candidate, n, false
		case n == best:
			tied = true
		}
	}
	if tied || best < 1 || best*2 <= arabicTotal {
		return 0, false
	}
	return bestOffset, true
}

// mainMatterStartWithNumbers uses exported page_numbers to find where arabic folio 1
// begins when front matter precedes it (e.g. roman i..xvi then arabic 1), falling back
// to decoration-row voting when page_numbers is absent or has no negative offset.
func mainMatterStartWithNumbers(record furnRecord, pageNumbers map[int64]string) int {
	offset, ok := arabicFolioOffset(pageNumbers)
	if !ok || offset >= 0 {
		return mainMatterStart(record)
	}
	start := 1 - offset
	first, hasFirst := pageNumbers[int64(start)]
	if !hasFirst {
		return mainMatterStart(record)
	}
	if value, isArabic := bareArabicPage(strings.Join(strings.Fields(first), " ")); !isArabic || value != 1 {
		return mainMatterStart(record)
	}
	return start
}

// furnLastPageWithNumbers extends lastPage with the exported page_numbers count when
// the map contiguously covers physical pages 1..N.
func furnLastPageWithNumbers(lastPage int, pageNumbers map[int64]string) int {
	if len(pageNumbers) == 0 {
		return lastPage
	}
	var maxPhys int64
	for phys := range pageNumbers {
		if phys < 1 {
			return lastPage
		}
		maxPhys = max(maxPhys, phys)
	}
	if int64(len(pageNumbers)) == maxPhys {
		return max(lastPage, int(maxPhys))
	}
	return lastPage
}

// markFoliosWithNumbers marks sampled pages' folios using exported per-page printed
// numbers when they match the printed furniture tokens, avoiding heuristic offset
// guesses on short docs and roman-to-arabic resets. Falls back to markFolios when
// pageNumbers is absent or disagrees with the printed tokens (e.g. Beamer frame numbers).
func markFoliosWithNumbers(perPage []map[string][]furnLine, lastPage, deckTotal int, pageNumbers map[int64]string) int {
	if len(pageNumbers) == 0 {
		return markFolios(perPage, lastPage, deckTotal)
	}
	offset, ok := arabicFolioOffset(pageNumbers)
	if !ok {
		return markFolios(perPage, lastPage, deckTotal)
	}
	effLast := furnLastPageWithNumbers(lastPage, pageNumbers)
	refs := furnSegmentRefs(perPage)
	matched, arabicSampled := countLabelMatches(refs, offset, effLast, pageNumbers)
	if matched == 0 || (matched < 2 && arabicSampled > 1) || otherOffsetExceeds(refs, offset, matched, effLast) {
		return markFolios(perPage, effLast, deckTotal)
	}
	totals := furnTotalsOf(refs, offset, effLast, deckTotal)
	for _, ref := range refs {
		if pageHasArabicLabel(pageNumbers, ref.page, ref.page+1+offset) {
			furnMarkSegment(ref.segment, ref.page, offset, totals)
		}
	}
	return offset
}

func pageHasArabicLabel(pageNumbers map[int64]string, index, want int) bool {
	label, ok := normalizedPageLabel(pageNumbers, index)
	if !ok {
		return false
	}
	value, isArabic := bareArabicPage(label)
	return isArabic && value == want
}

func countLabelMatches(refs []furnSegRef, offset, lastPage int, pageNumbers map[int64]string) (matched, arabicSampled int) {
	seenSampled := map[int]bool{}
	seenMatched := map[int]bool{}
	for _, ref := range refs {
		want := ref.page + 1 + offset
		if !pageHasArabicLabel(pageNumbers, ref.page, want) {
			continue
		}
		seenSampled[ref.page] = true
		if seenMatched[ref.page] {
			continue
		}
		if segmentMatchesFolio(ref.segment, ref.page, offset, lastPage) {
			seenMatched[ref.page] = true
		}
	}
	return len(seenMatched), len(seenSampled)
}

func segmentMatchesFolio(segment *furnSegment, page, offset, lastPage int) bool {
	for _, wi := range furnFolioCandidates(segment, page, lastPage) {
		word := segment.words[wi]
		if value, ok := folioToken(word); ok && value-(page+1) == offset {
			return true
		}
		if _, _, _, value, _, ok := furnCompoundParts(word); ok && value-(page+1) == offset {
			return true
		}
	}
	return false
}

func otherOffsetExceeds(refs []furnSegRef, offset, matched, lastPage int) bool {
	votes := map[int]map[int]bool{}
	for _, ref := range refs {
		furnVote(ref, votes, lastPage)
	}
	for candidate, pages := range votes {
		if candidate != offset && len(pages) > matched {
			return true
		}
	}
	return false
}
