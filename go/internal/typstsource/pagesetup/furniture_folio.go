package pagesetup

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// Folio detection, per-class running-furniture patterns and Typst header/footer expressions.

// folioToken is a word's digit value when the word is a bare folio (digits with
// punctuation at its ends only), and false otherwise.
const folioPunctuationChars = " .,;:()[]{}-–—"

func folioToken(word string) (int, bool) {
	trimmed := strings.Trim(word, folioPunctuationChars)
	if trimmed == "" || len(trimmed) > 6 {
		return 0, false
	}
	for _, char := range trimmed {
		if char < '0' || char > '9' {
			return 0, false
		}
	}
	value, err := strconv.Atoi(trimmed)
	return value, err == nil
}

// markFolios marks each page's folio token: a digit token among a segment's folio
// candidates whose value less its 1-based page index is the document's folio offset (the
// folio sequence; a volume starting at page 215 has offset 214). A digit inside a long
// head text (a year) is no folio; see furnFolioCandidates for the words a folio may be.
// It returns the offset, 0 when no folio sequence is read (nothing is marked then).
func markFolios(perPage []map[string][]furnLine, lastPage, deckTotal int) int {
	refs := furnSegmentRefs(perPage)
	offset, ok := furnFolioOffset(refs, len(perPage), lastPage)
	if !ok {
		return 0
	}
	totals := furnTotalsOf(refs, offset, lastPage, deckTotal)
	for _, ref := range refs {
		furnMarkSegment(ref.segment, ref.page, offset, totals)
	}
	return offset
}

// furnSegRef is one sampled segment with its 0-based page index.
type furnSegRef struct {
	page    int
	segment *furnSegment
}

// furnSegmentRefs lists every segment of every sampled page (a nil entry is unsampled).
func furnSegmentRefs(perPage []map[string][]furnLine) []furnSegRef {
	refs := []furnSegRef{}
	for index, bands := range perPage {
		for _, lines := range bands {
			for li := range lines {
				for si := range lines[li].segments {
					refs = append(refs, furnSegRef{page: index, segment: &lines[li].segments[si]})
				}
			}
		}
	}
	return refs
}

// furnFolioOffset is the folio offset most pages vote for: at least two pages and a
// third of the pages read, and no other offset as many (a tie, or a year's digits on
// one page, reads no sequence).
func furnFolioOffset(refs []furnSegRef, pageCount, lastPage int) (int, bool) {
	votes := map[int]map[int]bool{}
	for _, ref := range refs {
		furnVote(ref, votes, lastPage)
	}
	best, offset, tied := 0, 0, false
	for candidate, pages := range votes {
		switch {
		case len(pages) > best:
			offset, best, tied = candidate, len(pages), false
		case len(pages) == best:
			tied = true
		}
	}
	if tied || best < 2 || best*3 < pageCount {
		return 0, false
	}
	return offset, true
}

// furnFolioCandidates are a segment's folio candidates as word indexes: every word of a
// segment of at most three words, or the first and last word of a longer one (acmart's
// journal head "2 • Authors", "Title • 3") and a word a later page total pairs with
// on the 0-based page (furntotal.go: "Article number, page 3 of 4"), in word order; the
// sequence offset keeps a year or a number inside a head text from counting.
func furnFolioCandidates(segment *furnSegment, page, lastPage int) []int {
	count := len(segment.words)
	if count <= 3 {
		out := make([]int, count)
		for index := range out {
			out[index] = index
		}
		return out
	}
	out := []int{0}
	paired := furnPairedCandidates(segment, page, lastPage)
	if at := segment.counted - 1; at > 0 && !slices.Contains(paired, at) {
		paired = append(paired, at)
		slices.Sort(paired)
	}
	for _, index := range paired {
		if index > 0 && index < count-1 {
			out = append(out, index)
		}
	}
	return append(out, count-1)
}

func furnVote(ref furnSegRef, votes map[int]map[int]bool, lastPage int) {
	for _, index := range furnFolioCandidates(ref.segment, ref.page, lastPage) {
		value, ok := folioToken(ref.segment.words[index])
		if !ok {
			_, _, _, value, _, ok = furnCompoundParts(ref.segment.words[index])
		}
		if !ok {
			continue
		}
		offset := value - (ref.page + 1)
		if votes[offset] == nil {
			votes[offset] = map[int]bool{}
		}
		votes[offset][ref.page] = true
	}
}

// furnMarkSegment marks the segment's folio token for the modal offset, if it has one,
// and the page total after it (or in the same "N/M" word).
func furnMarkSegment(segment *furnSegment, page, offset int, totals furnTotals) {
	for _, wi := range furnFolioCandidates(segment, page, totals.lastPage) {
		word := segment.words[wi]
		if value, ok := folioToken(word); ok && value-(page+1) == offset {
			segment.folio = wi
			furnMarkTotal(segment, offset, totals.lastPage, totals.deck)
			return
		}
		if prefix, _, suffix, value, total, ok := furnCompoundParts(word); ok && value-(page+1) == offset {
			switch {
			case totals.lastPage > 0 && total == totals.lastPage+offset:
				segment.total = wi + 1
			case totals.deck > 0 && total == totals.deck:
				segment.total, segment.fixed = wi+1, true
			case totals.counting:
				segment.words[wi] = prefix + strconv.Itoa(value) + suffix
			default:
				continue // a fraction: Spin 1/2 on page 1
			}
			segment.folio = wi
			return
		}
	}
}

// furnClassOf is a 0-based page index's class: "first", then parity from page 3 on.
func furnClassOf(index int) string {
	switch {
	case index == 0:
		return "first"
	case (index+1)%2 == 0:
		return "even"
	default:
		return "odd"
	}
}

// furnPageClass is a sampled page's class: that of the pages on which a chapter opens (furnheads.go), else furnClassOf.
func furnPageClass(bands map[string][]furnLine, index int) string {
	if bands[furnOpens] != nil {
		return furnOpens
	}
	return furnClassOf(index)
}

// furnBodyClasses is the classes of the pages after the first, that of the opening pages only when there are any.
func furnBodyClasses(perPage []map[string][]furnLine) []string {
	classes := []string{"odd", "even"}
	if slices.ContainsFunc(perPage, func(bands map[string][]furnLine) bool { return bands[furnOpens] != nil }) {
		classes = append(classes, furnOpens)
	}
	return classes
}

// furnLineKey is a band's recorded lines as one comparable key: segment classes and
// words, the folio and page-total tokens normalized to their placeholders.
func furnLineKey(lines []furnLine) string {
	var builder strings.Builder
	for _, line := range lines {
		builder.WriteString("/")
		for _, segment := range line.segments {
			builder.WriteString(segment.class)
			builder.WriteString("[")
			for index := range segment.words {
				if index > 0 {
					builder.WriteString(" ")
				}
				builder.WriteString(segment.keyWord(index))
			}
			builder.WriteString("]")
		}
	}
	return builder.String()
}

// keyWord is the segment's word at index as furnLineKey writes it.
func (s furnSegment) keyWord(index int) string {
	switch {
	case index == s.folio && s.furnTotalIndex() == s.folio:
		prefix, sep, suffix, _, _, _ := furnCompoundParts(s.words[index])
		return prefix + furnFolioPlaceholder + sep + furnTotalPlaceholder + suffix
	case index == s.folio:
		if s.counted == index+1 {
			return s.lead + furnFolioPlaceholder
		}
		return furnFolioPlaceholder
	case index == s.furnTotalIndex():
		return furnTotalPlaceholder
	default:
		return s.wordText(index)
	}
}

// furnClassPattern is one class's band pattern: the longest run of lines (a prefix of
// the head runs, a suffix of the foot runs) a strict majority of the class's pages, and
// at least two, agree on. A page whose leading run continues into a figure fragment
// below the head (a wide float at the page top) therefore shares the head line and
// nothing more. Failing that, a folio whose band and position class such a majority
// agrees on prints alone (a folio segment with a page total whole, furnFolioFallback). A
// class of fewer than two pages (a short document) prints the folio all the later pages
// agree on, if they do; with a decoration record, whose rows are authoritative, the
// class keeps its one page's recorded lines. A class with no majority (changing heads)
// yields nothing: no text is guessed.
func furnClassPattern(perPage []map[string][]furnLine, class, band string, offset int, recorded bool) ([]furnLine, bool) {
	collected := furnCollectClass(perPage, class, band, offset)
	if collected.inClass < 2 {
		if recorded && len(collected.withBand) == 1 {
			return collected.withBand[0], true
		}
		if class == furnOpens {
			return nil, false
		}
		return furnFolioFallback(furnCollectClass(perPage, "later", band, offset))
	}
	if lines, ok := furnCommonRun(collected.withBand, band, collected.inClass); ok {
		return lines, true
	}
	return furnFolioFallback(collected)
}

// furnClassData is one class's sampled band lines and folio signatures.
type furnClassData struct {
	withBand    [][]furnLine
	inClass     int
	unplaced    int // its pages whose folio is recorded and not found in the layout (furnUnplaced)
	folioCounts map[string]int
}

// furnCollectClass gathers a class's band runs (pages carrying the band) and its folio
// position-class counts; class "later" is every page but the first. Pages before the
// folio sequence starts (an unnumbered front matter: page index plus offset under 1)
// are not the class's pages.
func furnCollectClass(perPage []map[string][]furnLine, class, band string, offset int) furnClassData {
	collected := furnClassData{folioCounts: map[string]int{}}
	for index, bands := range perPage {
		if bands == nil || index == 0 || bands[furnNameless] != nil || (index+1+offset < 1 && class != furnOpens) || (class != "later" && furnPageClass(bands, index) != class) {
			continue
		}
		collected.inClass++
		collected.unplaced += furnUnplacedFolios(bands)
		lines := bands[band]
		if len(lines) == 0 {
			continue
		}
		collected.withBand = append(collected.withBand, lines)
		countFolios(lines, collected.folioCounts)
	}
	return collected
}

func countFolios(lines []furnLine, counts map[string]int) {
	for _, line := range lines {
		for _, segment := range line.segments {
			if segment.folio >= 0 {
				counts[furnFolioSig(segment)]++
			}
		}
	}
}

// furnCommonRun is the longest run (a prefix for the head, a suffix for the foot) a
// strict majority of the class's pages agree on, with a representative.
func furnCommonRun(withBand [][]furnLine, band string, inClass int) ([]furnLine, bool) {
	maxLen := 0
	for _, lines := range withBand {
		maxLen = max(maxLen, len(lines))
	}
	for length := maxLen; length >= 1; length-- {
		if lines, ok := furnRunOfLength(withBand, band, length, inClass); ok {
			return lines, true
		}
	}
	return nil, false
}

func furnBandPart(lines []furnLine, band string, length int) []furnLine {
	if band == "foot" {
		return lines[len(lines)-length:]
	}
	return lines[:length]
}

// furnRunOfLength is the majority run of one length, if a strict majority agrees on it.
func furnRunOfLength(withBand [][]furnLine, band string, length, inClass int) ([]furnLine, bool) {
	counts := map[string]int{}
	carrying := map[string][][]furnLine{}
	for _, lines := range withBand {
		if len(lines) < length {
			continue
		}
		part := furnBandPart(lines, band, length)
		key := furnLineKey(part)
		counts[key]++
		carrying[key] = append(carrying[key], part)
	}
	bestKey, bestCount := "", 0
	for key, count := range counts {
		if count > bestCount {
			bestKey, bestCount = key, count
		}
	}
	if bestKey != "" && bestCount >= 2 && bestCount*2 > inClass {
		furnJoinFolios(carrying[bestKey])
		return carrying[bestKey][0], true
	}
	return nil, false
}

// furnFolioOnly is the folio-alone pattern (a folio recorded and not located counts for the place
// of the others): the position class a strict majority of
// the class's pages agree on (the class's words vary, its folio does not).
func furnFolioOnly(collected furnClassData) ([]furnLine, bool) {
	bestSig, bestFolio := "", 0
	for sig, count := range collected.folioCounts {
		if count > bestFolio {
			bestSig, bestFolio = sig, count
		}
	}
	bestFolio += collected.unplaced
	if bestSig != "" && bestFolio >= 2 && bestFolio*2 > collected.inClass {
		return []furnLine{{segments: []furnSegment{furnSegmentOfSig(bestSig)}}}, true
	}
	return nil, false
}

// bandExpr is the Typst expression for a band's header or footer content: plain content
// when every class prints the same, else a context on the physical page (here().page(),
// the page index the classes were read by, whatever number the folio prints) branching by
// the first page and the parity. "" when nothing prints in the band.
func (p furnPattern) bandExpr(band string) string {
	if len(p.byClass) == 0 {
		return ""
	}
	first := p.linesExpr(band, p.byClass["first"][band])
	odd := p.linesExpr(band, p.byClass["odd"][band])
	even := p.linesExpr(band, p.byClass["even"][band])
	opening, opens := "", odd
	if bands, ok := p.byClass[furnOpens]; ok {
		if opens = p.linesExpr(band, bands[band]); opens != odd || opens != even {
			opening = " } else if ltd-opens() { " + opens
		}
	}
	switch {
	case first == "none" && odd == "none" && even == "none" && opens == "none":
		return ""
	case first == odd && odd == even && opening == "":
		return first
	}
	first += opening
	return "context if here().page() == 1 { " + first + " } else if calc.odd(here().page()) { " + odd + " } else { " + even + " }"
}

// furnLineExpr is one line as a Typst content expression, its segments placed in the
// slot of their position class (segments sharing a class with furnGap between them): one class alone aligned, a left and a
// right text sharing the line with fill between them, and any centre text centred on
// the line between a left and a right column of equal width (a grid of two halves set
// a centred head left of the centre and wrapped it, papers6/0739).
func furnLineExpr(line furnLine, offset int) string {
	slots, gap := map[string]string{}, 0.0
	for _, segment := range line.segments {
		if slots[segment.class] != "" {
			slots[segment.class] += furnGap(gap)
		}
		slots[segment.class] += furnSegmentText(segment, offset)
		gap = segment.joined
	}
	text := func(class string) string { return slots[class] }
	switch {
	case len(line.segments) == 0:
		return "none"
	case len(slots) == 1:
		class := line.segments[0].class
		return "align(" + furnAlign(class) + ")[" + text(class) + "]"
	case slots["centre"] == "":
		return "[" + text("left") + " #h(1fr) " + text("right") + "]"
	default:
		return "grid(columns: (1fr, auto, 1fr), align(left)[" + text("left") + "], align(center)[" +
			text("centre") + "], align(right)[" + text("right") + "])"
	}
}

// furnAlign is a position class as Typst's align argument.
func furnAlign(class string) string {
	if class == "centre" {
		return "center"
	}
	return class
}

// furnSegmentText is one segment's words as escaped Typst markup, its folio token (or a
// recorded placeholder word) as the page's folio with its end punctuation kept: the page
// counter when the sequence starts at 1, else the physical page number plus the offset,
// the whole segment printed only where that is positive (LaTeX printed no folio, nor its
// dashes, before its folio 1: papers4/0971's "– 1 –" on its sixth page).
func furnSegmentText(segment furnSegment, offset int) string {
	if segment.frames > 0 {
		return furnFrameText(segment)
	}
	parts := make([]string, len(segment.words))
	folio := false
	for index, word := range segment.words {
		if index == segment.folio && segment.furnTotalIndex() == index {
			parts[index] = furnFolioTotalText(word, offset)
			if segment.fixed {
				parts[index] = furnFixedTotalText(word, offset)
			}
			folio = true
			continue
		}
		if index == segment.furnTotalIndex() {
			parts[index] = furnTotalText(word, offset)
			if segment.fixed {
				parts[index] = text.Escape(word)
			}
			continue
		}
		if index != segment.folio && word != furnFolioPlaceholder {
			parts[index] = strings.NewReplacer(segment.calls...).Replace(furnScriptMarkup.Replace(text.Escape(segment.wordText(index))))
			continue
		}
		folio = true
		prefix, suffix := folioPunctuation(word)
		if index == segment.counted-1 {
			prefix = segment.lead + prefix
		}
		number := "#context counter(page).display()"
		if offset != 0 {
			number = "#{str(n)}"
		}
		parts[index] = text.Escape(prefix) + number + text.Escape(suffix)
	}
	text := segment.join(parts)
	if !folio || offset == 0 {
		return text
	}
	return "#context { let n = here().page() + " + fixedShift(offset) + "; if n > 0 [" + text + "] }"
}

// folioPunctuation is a folio token's leading and trailing punctuation (kept when the
// token becomes the counter).
func folioPunctuation(word string) (string, string) {
	if word == furnFolioPlaceholder {
		return "", ""
	}
	start := 0
	for start < len(word) && (word[start] < '0' || word[start] > '9') {
		start++
	}
	end := len(word)
	for end > start && (word[end-1] < '0' || word[end-1] > '9') {
		end--
	}
	return word[:start], word[end:]
}

// firstPageLines is what the first page of a document without a record prints, from its own read lines: its folio
// segments, and lines a body class (odd or even pages) prints as well. Other first-page
// text is read from a single page with no majority to tell a running head from the
// title, an affiliation or a body line set apart by a heading skip (the title of
// papers4/1089 was printed twice on page 1 as a head), so it is not printed.
func (p furnPattern) firstPageLines(first map[string][]furnLine) map[string][]furnLine {
	out := map[string][]furnLine{}
	for _, band := range []string{"head", "foot"} {
		body := map[string]bool{}
		for _, class := range []string{"odd", "even"} {
			for _, line := range p.byClass[class][band] {
				body[furnLineKey([]furnLine{line})] = true
			}
		}
		for _, line := range first[band] {
			if body[furnLineKey([]furnLine{line})] {
				out[band] = append(out[band], line)
			} else if folios := furnFolioSegments(line); len(folios.segments) > 0 {
				out[band] = append(out[band], folios)
			}
		}
	}
	return out
}

// furnFolioSegments is the line's folio segments alone, each reduced to its folio token.
func furnFolioSegments(line furnLine) furnLine {
	out := furnLine{size: line.size, style: line.style, base: line.base}
	for _, segment := range line.segments {
		if segment.folio >= 0 && segment.folio < len(segment.words) {
			out.segments = append(out.segments, segment.folioAlone())
		}
	}
	return out
}

// furnLineSize is the median recorded font size of a line's words, 0 when none is recorded.
func furnLineSize(line []furnWord) float64 {
	sizes := []float64{}
	for _, word := range line {
		if word.size > 0 {
			sizes = append(sizes, word.size)
		}
	}
	if len(sizes) == 0 {
		return 0
	}
	return percentile(sizes, 0.5)
}

// furnScripted reports a line holding a script glyph: one set under furnScriptShare of
// the line's median size (the superscript of a formula in papers6/0499's head, which
// the writer would print flat). A word whose glyphs all stand on the
// line's baseline (furnLineBaseline) is no script however small (small capitals,
// furnsmallcaps.go): any head mixing sizes on one baseline (a \footnotesize part beside
// the title) now prints whole, where it printed its folio only.
func furnScripted(line []furnWord) bool {
	median := furnLineSize(line)
	if median <= 0 {
		return false
	}
	baseline, based := furnLineBaseline(line)
	for _, word := range line {
		if word.minSize > 0 && word.minSize < furnScriptShare*median && (!based || !furnOnBaseline(word, baseline)) {
			return true
		}
	}
	return false
}
