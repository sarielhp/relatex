package typstsource

import (
	"sort"
	"strconv"
	"strings"
)

// Page furniture (task T27; audit3 defect 1): LaTeX prints a folio and often a running
// head on every page, and the writer printed neither, on any paper. What LaTeX printed
// is recorded, not guessed from the class: the layout part's word lines outside the text
// block are the head and foot lines of each sampled page (pagesetup.go derives the block
// itself from the same words). From them this file derives, per page class (first page,
// odd pages from the third on, even pages), each band's lines with their segments'
// horizontal position class and the folio token's place in its segment, then writes
// `#set page(header: ..., footer: ...)` with the folio as counter(page) and the head text
// as recorded. A class whose recorded lines differ from page to page (a book's chapter
// heads, a head naming the current section) has no single text to print: its words are
// omitted rather than guessed; its folio still prints when the folio's band and position
// are stable across the class. First-page furniture is its own pattern, as LaTeX's title
// page is often plain where later pages are not (or the reverse).
//
// Head and foot lines are separated from the block by gap (the acceptance check reads
// the printed PDFs its own way, lib/relatex/typst_furniture.rb): the page's lines in y order, the median
// line pitch of the page, and a leading (trailing) run of lines each separated from the
// next by more than 1.35 pitches. A chapter or section title at the block's top is
// separated from the text below by a heading skip and can be read as a head line on its
// page; the per-class majority below absorbs that (such a line is on one page, the head
// is on most). A head set tight against the block (a gap under 1.35 pitches) is missed
// here: a recorded limit.

const (
	// furnGapFactor is the line gap, in median pitches, that separates a head or foot
	// line from the block (and furniture lines from each other).
	furnGapFactor = 1.35
	// furnSegmentGapPt is the x gap that splits one furniture line into segments.
	furnSegmentGapPt = 15.0
	// furnFolioPlaceholder stands for the folio token in a segment's recorded words.
	furnFolioPlaceholder = "\x00"
	// furnSampleLimit bounds the pages read: the layout part's first pages, ample for a
	// class majority and cheap on a long part.
	furnSampleLimit = 40
	// furnScriptShare is the size share under which a glyph of a head line is a script
	// (a sub- or superscript of a formula the line holds).
	furnScriptShare = 0.85
)

// furnSegment is one run of a furniture line: its recorded words, the index of its folio
// token (-1 when it has none) and its horizontal position class.
type furnSegment struct {
	words []string
	folio int
	class string // "left", "centre" or "right"
}

// furnLine is one recorded head or foot line.
type furnLine struct {
	segments []furnSegment
	size     float64 // the line's median recorded font size in points, 0 when not recorded
	scripted bool    // a glyph is set as a script (a formula): the line's text is not printed
}

// furnPattern is the derived furniture: per page class ("first", "odd", "even"), per
// band ("head", "foot"), the recorded lines to print. A missing entry prints nothing.
// present records which classes had a sampled page at all: a present class with no
// pattern prints nothing in the band (a plain page), while an absent class falls back
// (furnEffective).
type furnPattern struct {
	byClass map[string]map[string][]furnLine
	offset  int     // the folio sequence's offset from the page index (a volume starting at page 215: 214)
	body    float64 // the document's body size in points (a line set apart from it prints at its own size)
}

// furnWord is one layout word as furniture sees it: text and its first box.
type furnWord struct {
	text           string
	x0, y0, x1, y1 float64
	size, minSize  float64
}

// furnitureFromPages derives the page furniture from the layout pages and the derived
// setup (whose margins give the text block's sides). Slides are exempt: a slide's
// footline stands inside its block and its frames are not pages of this writer's flow.
// Every page of the part is read (up to furnSampleLimit). A class prints a band only
// when at least two of its pages agree on it (a strict majority of the class): one
// page cannot tell a running head from a title or a body line set apart. The first
// page prints only its folio and the lines a body class prints. Fewer than three pages
// in the part read no pattern. When unsure nothing prints: missing furniture is a
// lesser defect than wrong furniture.
func furnitureFromPages(pages []layoutPage, setup pageSetup) furnPattern {
	if len(pages) < 3 || slideSized(setup.width, setup.height) {
		return furnPattern{}
	}
	left, right := setup.left, setup.width-setup.right
	if right-left <= 0 {
		return furnPattern{}
	}
	sampled := pages[:min(len(pages), furnSampleLimit)]
	// The block's edges are the derived setup's margins: the top margin's lower edge is
	// where the block starts, so a head line's top stands above it and a foot line's
	// bottom below the bottom margin's upper edge. A second gate from the pages' own word
	// extents (the 3rd percentile of word bottoms, the 97th of word tops: near the
	// block's first and last lines' edges) keeps the block's own last lines out of the
	// foot when a folio stands a footskip below them at a gap the pitch arithmetic
	// cannot separate, and a title page's title lines out of the head.
	headGate, footGate := setup.top+2, setup.height-setup.bottom-2
	headPct, footPct := furniturePctGates(sampled)
	perPage := make([]map[string][]furnLine, len(sampled))
	for index, page := range sampled {
		perPage[index] = map[string][]furnLine{
			"head": furnitureLines(page, "head", left, right, headGate, headPct),
			"foot": furnitureLines(page, "foot", left, right, footGate, footPct),
		}
	}
	offset := markFolios(perPage)
	furnReduceUnsure(perPage)
	pattern := furnPattern{byClass: map[string]map[string][]furnLine{}, offset: offset, body: setup.textSize}
	for _, class := range []string{"odd", "even"} {
		pattern.byClass[class] = map[string][]furnLine{}
		for _, band := range []string{"head", "foot"} {
			if lines, ok := furnClassPattern(perPage, class, band, offset); ok {
				pattern.byClass[class][band] = lines
			}
		}
	}
	pattern.byClass["first"] = pattern.firstPageLines(perPage[0])
	for _, bands := range pattern.byClass {
		for _, lines := range bands {
			if len(lines) > 0 {
				return pattern
			}
		}
	}
	return furnPattern{}
}

// furnReduceUnsure strips what cannot print as recorded text: a line holding a formula
// (a script glyph) keeps only its folio, and a segment holding the folio beside another
// number ("page 3 of 4": the second number changes with the document) keeps the folio
// alone. A line left with nothing is dropped.
func furnReduceUnsure(perPage []map[string][]furnLine) {
	for _, bands := range perPage {
		for band, lines := range bands {
			kept := lines[:0]
			for _, line := range lines {
				if line.scripted {
					line = furnFolioSegments(line)
				} else {
					line = furnFolioAloneBesideNumbers(line)
				}
				if len(line.segments) > 0 {
					kept = append(kept, line)
				}
			}
			bands[band] = kept
		}
	}
}

// furnFolioAloneBesideNumbers reduces each folio segment that holds another number to
// its folio token.
func furnFolioAloneBesideNumbers(line furnLine) furnLine {
	out := furnLine{size: line.size}
	for _, segment := range line.segments {
		if segment.folio >= 0 && furnOtherNumber(segment) {
			segment = furnSegment{words: []string{segment.words[segment.folio]}, folio: 0, class: segment.class}
		}
		out.segments = append(out.segments, segment)
	}
	return out
}

// furnOtherNumber reports a digit in any word of the segment but its folio.
func furnOtherNumber(segment furnSegment) bool {
	for index, word := range segment.words {
		if index != segment.folio && strings.ContainsAny(word, "0123456789") {
			return true
		}
	}
	return false
}

// furniturePctGates is the percentile gate pair: a head line's bottom below the first
// (3rd percentile of word bottoms, plus slack), a foot line's top above the last
// (97th percentile of word tops, less slack). Zero when no word boxes are recorded.
func furniturePctGates(pages []layoutPage) (headPct, footPct float64) {
	tops := []float64{}
	bottoms := []float64{}
	for _, page := range pages {
		for _, word := range page.Words {
			if len(word.Boxes) > 0 && len(word.Boxes[0]) == 4 {
				tops = append(tops, word.Boxes[0][1])
				bottoms = append(bottoms, word.Boxes[0][3])
			}
		}
	}
	if len(tops) == 0 {
		return 0, 0
	}
	return percentile(bottoms, 0.03) + 4, percentile(tops, 0.97) - 2
}

// furnitureLines is one page's head lines (band "head": the leading run above the block)
// or foot lines, as recorded segments. Lines are read in y order (the layout's line
// numbers run down one column then the next), and only lines standing outside both
// gate edges count: a head line's top above the margin gate and its bottom above the
// percentile gate, a foot line's bottom below the margin gate and its top below the
// percentile gate. A zero gate (no words) admits nothing.
func furnitureLines(page layoutPage, band string, left, right, gate, pctGate float64) []furnLine {
	lines := layoutLines(page)
	if len(lines) < 2 || gate == 0 || pctGate == 0 {
		return nil
	}
	lines, centres := furnSortedLines(lines)
	pitch := furnPitch(centres)
	if pitch <= 0 {
		return nil
	}
	picked := furnTrimRun(furnRun(lines, centres, pitch, band), band, gate, pctGate, furnBodyHeight(lines))
	out := make([]furnLine, 0, len(picked))
	for _, line := range picked {
		if segments := furnSegments(line, left, right); len(segments) > 0 {
			out = append(out, furnLine{segments: segments, size: furnLineSize(line), scripted: furnScripted(line)})
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// furnSortedLines is the page's lines in centre-y order with their centres (the
// clustering already sorts, but a caller may hand lines in any order).
func furnSortedLines(lines [][]furnWord) ([][]furnWord, []float64) {
	centres := make([]float64, len(lines))
	for index, line := range lines {
		sum := 0.0
		for _, word := range line {
			sum += (word.y0 + word.y1) / 2
		}
		centres[index] = sum / float64(len(line))
	}
	order := make([]int, len(lines))
	for index := range order {
		order[index] = index
	}
	sort.SliceStable(order, func(a, b int) bool { return centres[order[a]] < centres[order[b]] })
	sortedLines := make([][]furnWord, len(lines))
	sortedCentres := make([]float64, len(lines))
	for index, at := range order {
		sortedLines[index], sortedCentres[index] = lines[at], centres[at]
	}
	return sortedLines, sortedCentres
}

// furnPitch is the median positive gap between successive line centres.
func furnPitch(centres []float64) float64 {
	gaps := make([]float64, 0, len(centres)-1)
	for index := 1; index < len(centres); index++ {
		if gap := centres[index] - centres[index-1]; gap > 0 {
			gaps = append(gaps, gap)
		}
	}
	return median(gaps)
}

// furnBodyHeight is the median line height over the page's lines (a line, not a word: a
// table of contents' dot leaders are many tiny words, and their median kept papers6/1048's
// page-1 folio out of the foot as "large").
func furnBodyHeight(lines [][]furnWord) float64 {
	heights := make([]float64, 0, len(lines))
	for _, line := range lines {
		heights = append(heights, lineBottom(line)-lineTop(line))
	}
	return median(heights)
}

// furnRun is the furniture run at one page edge: the lines before the first gap over
// the pitch factor from the top (head), or after the last such gap from the bottom
// (foot), scanning within ten lines of the edge. A head may itself run to two lines
// at the body pitch; what stands between that gap and the block is not furniture.
func furnRun(lines [][]furnWord, centres []float64, pitch float64, band string) [][]furnWord {
	if band == "head" {
		for index := 0; index+1 < len(lines) && index < 10; index++ {
			if centres[index+1]-centres[index] > furnGapFactor*pitch {
				return lines[:index+1]
			}
		}
		return nil
	}
	for index := len(lines) - 1; index > 0 && len(lines)-index <= 10; index-- {
		if centres[index]-centres[index-1] > furnGapFactor*pitch {
			return lines[index:]
		}
	}
	return nil
}

// furnHeadSized reports whether a line is set at (or below) the body size: a title or
// section line at the block's top is set larger and is no furniture line.
func furnHeadSized(line []furnWord, bodyHeight float64) bool {
	if bodyHeight <= 0 {
		return true
	}
	sizes := make([]float64, len(line))
	for index, word := range line {
		sizes[index] = word.y1 - word.y0
	}
	return median(sizes) <= 1.5*bodyHeight
}

// furnTrimRun keeps only the run's lines standing outside both gates (and body-sized):
// a prefix for the head, a suffix for the foot.
func furnTrimRun(picked [][]furnWord, band string, gate, pctGate, bodyHeight float64) [][]furnWord {
	if band == "head" {
		kept := 0
		for kept < len(picked) && furnOutsideHead(picked[kept], gate, pctGate, bodyHeight) {
			kept++
		}
		return picked[:kept]
	}
	kept := 0
	for kept < len(picked) && furnOutsideFoot(picked[len(picked)-1-kept], gate, pctGate, bodyHeight) {
		kept++
	}
	return picked[len(picked)-kept:]
}

func furnOutsideHead(line []furnWord, gate, pctGate, bodyHeight float64) bool {
	return lineTop(line) < gate && lineBottom(line) < pctGate && furnHeadSized(line, bodyHeight)
}

func furnOutsideFoot(line []furnWord, gate, pctGate, bodyHeight float64) bool {
	return lineBottom(line) > gate && lineTop(line) > pctGate && furnHeadSized(line, bodyHeight)
}

// layoutLines is a page's words cut into visual lines by centre y (within 5pt of the
// line's running centre, the half-pitch the checker's clustering uses on the printed
// PDFs). The layout's own line numbers are not visual lines for this: a head line's
// segments and a two-column row's columns carry different numbers at one centre, and
// the gap arithmetic below must see one line per row.
func layoutLines(page layoutPage) [][]furnWord {
	words := []furnWord{}
	for _, word := range page.Words {
		if len(word.Boxes) == 0 {
			continue
		}
		box := word.Boxes[0]
		if len(box) != 4 {
			continue
		}
		words = append(words, furnWord{text: word.Text, x0: box[0], y0: box[1], x1: box[2], y1: box[3],
			size: word.Size, minSize: word.MinSize})
	}
	sort.SliceStable(words, func(a, b int) bool {
		ca, cb := (words[a].y0+words[a].y1)/2, (words[b].y0+words[b].y1)/2
		if ca != cb {
			return ca < cb
		}
		return words[a].x0 < words[b].x0
	})
	lines := [][]furnWord{}
	centres := []float64{}
	for _, word := range words {
		centre := (word.y0 + word.y1) / 2
		if len(lines) > 0 && absFloat(centre-centres[len(centres)-1]) <= 5.0 {
			lines[len(lines)-1] = append(lines[len(lines)-1], word)
			n := float64(len(lines[len(lines)-1]))
			centres[len(centres)-1] += (centre - centres[len(centres)-1]) / n
		} else {
			lines = append(lines, []furnWord{word})
			centres = append(centres, centre)
		}
	}
	for index := range lines {
		sort.SliceStable(lines[index], func(a, b int) bool { return lines[index][a].x0 < lines[index][b].x0 })
	}
	return lines
}

// lineTop and lineBottom are a line's highest word top and lowest word bottom.
func lineTop(line []furnWord) float64 {
	top := line[0].y0
	for _, word := range line[1:] {
		top = min(top, word.y0)
	}
	return top
}

func lineBottom(line []furnWord) float64 {
	bottom := line[0].y1
	for _, word := range line[1:] {
		bottom = max(bottom, word.y1)
	}
	return bottom
}

func absFloat(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

// furnSegments cuts one line into segments at x gaps over furnSegmentGapPt and classes
// each by its centre's thirds of the text block.
func furnSegments(line []furnWord, left, right float64) []furnSegment {
	segments := []furnSegment{}
	current := []furnWord{}
	flush := func() {
		if len(current) == 0 {
			return
		}
		words := make([]string, len(current))
		for index, word := range current {
			words[index] = word.text
		}
		centre := (current[0].x0 + current[len(current)-1].x1) / 2
		class := "centre"
		if fraction := (centre - left) / (right - left); fraction < 0.35 {
			class = "left"
		} else if fraction > 0.65 {
			class = "right"
		}
		segments = append(segments, furnSegment{words: words, folio: -1, class: class})
		current = nil
	}
	for _, word := range line {
		if len(current) > 0 && word.x0-current[len(current)-1].x1 > furnSegmentGapPt {
			flush()
		}
		current = append(current, word)
	}
	flush()
	return segments
}

// folioToken is a word's digit value when the word is a bare folio (digits with
// punctuation at its ends only), and false otherwise.
func folioToken(word string) (int, bool) {
	trimmed := strings.Trim(word, " .,;:()[]{}-–—")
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
func markFolios(perPage []map[string][]furnLine) int {
	refs := furnSegmentRefs(perPage)
	offset, ok := furnFolioOffset(refs, len(perPage))
	if !ok {
		return 0
	}
	for _, ref := range refs {
		furnMarkSegment(ref.segment, ref.page, offset)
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
func furnFolioOffset(refs []furnSegRef, pageCount int) (int, bool) {
	votes := map[int]map[int]bool{}
	for _, ref := range refs {
		furnVote(ref, votes)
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
// journal head "2 • Authors", "Title • 3"); the sequence offset keeps a year or a number
// inside a head text from counting.
func furnFolioCandidates(segment *furnSegment) []int {
	count := len(segment.words)
	if count <= 3 {
		out := make([]int, count)
		for index := range out {
			out[index] = index
		}
		return out
	}
	return []int{0, count - 1}
}

func furnVote(ref furnSegRef, votes map[int]map[int]bool) {
	for _, index := range furnFolioCandidates(ref.segment) {
		if value, ok := folioToken(ref.segment.words[index]); ok {
			offset := value - (ref.page + 1)
			if votes[offset] == nil {
				votes[offset] = map[int]bool{}
			}
			votes[offset][ref.page] = true
		}
	}
}

// furnMarkSegment marks the segment's folio token for the modal offset, if it has one.
func furnMarkSegment(segment *furnSegment, page, offset int) {
	for _, wi := range furnFolioCandidates(segment) {
		if value, ok := folioToken(segment.words[wi]); ok && value-(page+1) == offset {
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

// furnLineKey is a band's recorded lines as one comparable key: segment classes and
// words, the folio token normalized to the placeholder.
func furnLineKey(lines []furnLine) string {
	var builder strings.Builder
	for _, line := range lines {
		builder.WriteString("/")
		for _, segment := range line.segments {
			builder.WriteString(segment.class)
			builder.WriteString("[")
			for index, word := range segment.words {
				if index > 0 {
					builder.WriteString(" ")
				}
				if index == segment.folio {
					builder.WriteString(furnFolioPlaceholder)
				} else {
					builder.WriteString(word)
				}
			}
			builder.WriteString("]")
		}
	}
	return builder.String()
}

// furnClassPattern is one class's band pattern: the longest run of lines (a prefix of
// the head runs, a suffix of the foot runs) a strict majority of the class's pages, and
// at least two, agree on. A page whose leading run continues into a figure fragment
// below the head (a wide float at the page top) therefore shares the head line and
// nothing more. Failing that, a folio whose band and position class such a majority
// agrees on prints alone. A class of fewer than two pages (a short document) prints
// the folio all the later pages agree on, if they do. A class with no majority
// (changing heads) yields nothing: no text is guessed.
func furnClassPattern(perPage []map[string][]furnLine, class, band string, offset int) ([]furnLine, bool) {
	collected := furnCollectClass(perPage, class, band, offset)
	if collected.inClass < 2 {
		all := furnCollectClass(perPage, "later", band, offset)
		return furnFolioOnly(all.folioCounts, all.inClass)
	}
	if lines, ok := furnCommonRun(collected.withBand, band, collected.inClass); ok {
		return lines, true
	}
	return furnFolioOnly(collected.folioCounts, collected.inClass)
}

// furnClassData is one class's sampled band lines and folio signatures.
type furnClassData struct {
	withBand    [][]furnLine
	inClass     int
	folioCounts map[string]int
}

// furnCollectClass gathers a class's band runs (pages carrying the band) and its folio
// position-class counts; class "later" is every page but the first. Pages before the
// folio sequence starts (an unnumbered front matter: page index plus offset under 1)
// are not the class's pages.
func furnCollectClass(perPage []map[string][]furnLine, class, band string, offset int) furnClassData {
	collected := furnClassData{folioCounts: map[string]int{}}
	for index, bands := range perPage {
		if bands == nil || index == 0 || index+1+offset < 1 || (class != "later" && furnClassOf(index) != class) {
			continue
		}
		collected.inClass++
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
				counts[segment.class]++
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
	representative := map[string][]furnLine{}
	for _, lines := range withBand {
		if len(lines) < length {
			continue
		}
		part := furnBandPart(lines, band, length)
		key := furnLineKey(part)
		counts[key]++
		if _, seen := representative[key]; !seen {
			representative[key] = part
		}
	}
	bestKey, bestCount := "", 0
	for key, count := range counts {
		if count > bestCount {
			bestKey, bestCount = key, count
		}
	}
	if bestKey != "" && bestCount >= 2 && bestCount*2 > inClass {
		return representative[bestKey], true
	}
	return nil, false
}

// furnFolioOnly is the folio-alone pattern: the position class a strict majority of
// the class's pages agree on (the class's words vary, its folio does not).
func furnFolioOnly(folioCounts map[string]int, inClass int) ([]furnLine, bool) {
	bestSig, bestFolio := "", 0
	for sig, count := range folioCounts {
		if count > bestFolio {
			bestSig, bestFolio = sig, count
		}
	}
	if bestSig != "" && bestFolio >= 2 && bestFolio*2 > inClass {
		segment := furnSegment{words: []string{furnFolioPlaceholder}, folio: 0, class: bestSig}
		return []furnLine{{segments: []furnSegment{segment}}}, true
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
	first := furnLinesExpr(p.byClass["first"][band], p.body, p.offset)
	odd := furnLinesExpr(p.byClass["odd"][band], p.body, p.offset)
	even := furnLinesExpr(p.byClass["even"][band], p.body, p.offset)
	if first == "none" && odd == "none" && even == "none" {
		return ""
	}
	expr := first
	if first != odd || odd != even {
		expr = "context if here().page() == 1 { " + first +
			" } else if calc.odd(here().page()) { " + odd +
			" } else { " + even + " }"
	}
	return expr
}

// furnLinesExpr is one class's band lines as a Typst content expression, each line at
// its recorded size when that differs from the body size by more than half a point
// (heads are often set smaller: acmart, amsart).
func furnLinesExpr(lines []furnLine, body float64, offset int) string {
	if len(lines) == 0 {
		return "none"
	}
	if len(lines) == 1 {
		return furnSized(lines[0], body, offset)
	}
	parts := make([]string, len(lines))
	for index, line := range lines {
		parts[index] = "#" + furnSized(line, body, offset)
	}
	return "block[" + strings.Join(parts, " \\\n") + "]"
}

// furnLineExpr is one line as a Typst content expression, its segments placed in the
// slot of their position class (segments sharing a class joined by a 2em space, wider
// than the segment gap the reading splits at): one class alone aligned, a left and a
// right text sharing the line with fill between them, and any centre text centred on
// the line between a left and a right column of equal width (a grid of two halves set
// a centred head left of the centre and wrapped it, papers6/0739).
func furnLineExpr(line furnLine, offset int) string {
	slots := map[string][]string{}
	for _, segment := range line.segments {
		slots[segment.class] = append(slots[segment.class], furnSegmentText(segment, offset))
	}
	text := func(class string) string { return strings.Join(slots[class], " #h(2em) ") }
	switch {
	case len(line.segments) == 0:
		return "none"
	case len(slots) == 1:
		class := line.segments[0].class
		return "align(" + furnAlign(class) + ")[" + text(class) + "]"
	case len(slots["centre"]) == 0:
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
	parts := make([]string, len(segment.words))
	folio := false
	for index, word := range segment.words {
		if index != segment.folio && word != furnFolioPlaceholder {
			parts[index] = escape(word)
			continue
		}
		folio = true
		prefix, suffix := folioPunctuation(word)
		number := "#context counter(page).display()"
		if offset != 0 {
			number = "#{str(n)}"
		}
		parts[index] = escape(prefix) + number + escape(suffix)
	}
	text := strings.Join(parts, " ")
	if !folio || offset == 0 {
		return text
	}
	return "#context { let n = here().page() + (" + strconv.Itoa(offset) + "); if n > 0 [" + text + "] }"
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

// firstPageLines is what the first page prints, from its own read lines: its folio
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
	out := furnLine{size: line.size}
	for _, segment := range line.segments {
		if segment.folio >= 0 && segment.folio < len(segment.words) {
			out.segments = append(out.segments, furnSegment{words: []string{segment.words[segment.folio]}, folio: 0, class: segment.class})
		}
	}
	return out
}

// furnSized is the line expression, wrapped in its recorded size when it differs from
// the body size.
func furnSized(line furnLine, body float64, offset int) string {
	expr := furnLineExpr(line, offset)
	if line.size <= 0 || body <= 0 || absFloat(line.size-body) <= 0.5 {
		return expr
	}
	return "text(size: " + formatPoints(line.size) + ")[#" + expr + "]"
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
// the writer would print flat).
func furnScripted(line []furnWord) bool {
	median := furnLineSize(line)
	if median <= 0 {
		return false
	}
	for _, word := range line {
		if word.minSize > 0 && word.minSize < furnScriptShare*median {
			return true
		}
	}
	return false
}
