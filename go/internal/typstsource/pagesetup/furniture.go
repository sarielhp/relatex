package pagesetup

import (
	"maps"
	"sort"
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
	// furnEdgeShare is the share of the block width within which a segment edge stands at
	// the block edge (the acceptance check reads a folio at the edge with the same share,
	// lib/relatex/typst_furniture.rb EDGE_SHARE).
	furnEdgeShare = 0.05
	// furnCentreShare is the share of the block width within which a head text is centred on
	// the block: amsart centres it exactly (papers/0051, papers2/0431, papers4/1084, papers6/1455
	// within 0.1pt of the block centre in the layout words); the share allows the derived
	// block edges a few points of error.
	furnCentreShare = 0.02
	// furnFolioPlaceholder stands for the folio token in a segment's recorded words.
	furnFolioPlaceholder = "\x00"
	// furnSampleLimit bounds the pages read: the layout part's first pages, ample for a
	// class majority and cheap on a long part.
	furnSampleLimit = 40
	// furnScriptShare is the size share under which a glyph of a head line is a script
	// (a sub- or superscript of a formula the line holds), unless it stands on the line's
	// baseline (furnScripted).
	furnScriptShare = 0.85
)

// furnSegment is one run of a furniture line: its recorded words, the index of its folio
// token (-1 when it has none) and its horizontal position class.
type furnSegment struct {
	words  []string
	kerned []bool // per word: joined to the previous word by a kern (furnMarkKerned); nil when none
	folio  int
	total  int    // 1 + the index of its page-total token (furntotal.go), 0 when it has none
	class  string // "left", "centre" or "right"
	// frames: its folio and total are a deck's frame number and frame count, frames the
	// recorded frame count they print against (furnframes.go; 0: no frame number); fixed: its
	// total prints as recorded (a deck total, furnframes.go).
	frames int
	fixed  bool
	// untitled is the number of the deck's frames before the first recorded frame number (furnframes.go).
	untitled int
	// counted is 1 + the index of the word whose number counts the pages while the rest of the segment
	// stays (furncounted.go; 0: none), lead the text joined before that number.
	counted int
	lead    string
	// joined is the distance to the next segment when the two are one part of the line (furnspread.go; 0: none).
	joined float64
	x0, x1 float64 // its recorded extent (furnplace.go), 0 for a segment the writer built
	// calls: the stand-ins of the names of headings in its words, each with its Typst; grown: the width it may take
	// with the longest of the names (furnheads.go).
	calls []string
	grown float64
}

// furnLine is one recorded head or foot line.
type furnLine struct {
	segments []furnSegment
	size     float64   // the line's recorded font size in points, 0 when not recorded
	style    furnStyle // the recorded run's family, series and size
	base     float64   // the recorded baseline's y, 0 when a glyph records none
	scripted bool      // a glyph is set as a script (a formula): the line's text is not printed
}

// furnPattern is the derived furniture: per page class ("first", "odd", "even"), per
// band ("head", "foot"), the recorded lines to print. A missing entry prints nothing.
// present records which classes had a sampled page at all: a present class with no
// pattern prints nothing in the band (a plain page), while an absent class falls back
// (furnEffective).
type furnPattern struct {
	byClass map[string]map[string][]furnLine
	offset  int        // the folio sequence's offset from the page index (a volume starting at page 215: 214)
	body    float64    // the document's body size in points (a line set apart from it prints at its own size)
	place   *furnPlace // a recorded slide deck's lines print at their recorded places (furnplace.go); nil otherwise
	block   furnPlace  // the text block's sides on an odd page, which every page's segments are recorded against
}

// furnWord is one layout word as furniture sees it: text and its first box.
type furnWord struct {
	text           string
	x0, y0, x1, y1 float64
	size, minSize  float64
	index          int               // the word's index in its LayoutPage.Words
	folioRow       bool              // a folio the record holds as a row of its own (furnfoliorow.go)
	kerned         bool              // set apart from the previous word by a kern, not a space (furnMarkKerned)
	style          furnStyle         // the matched decoration row's recorded text style
	glyphs         []layoutGlyphLink // the word's recorded glyphs (furnsmallcaps.go reads their sizes and baselines)
}

// furnitureFromPages derives the page furniture from the layout pages and the derived
// setup (whose margins give the text block's sides). A slide without a decoration record is
// exempt: its footline stands inside its block, where the gates cannot tell it from the
// frame's own lines. A recorded slide deck reads its footline and headline from the
// rows beamer's output routine printed, like any recorded page (W6).
// Every page of the part is read (up to furnSampleLimit). A class prints a band only
// when at least two of its pages agree on it (a strict majority of the class): one
// page cannot tell a running head from a title or a body line set apart. The first
// page prints only its folio and the lines a body class prints, or the lines of its record. Fewer than three pages
// in the part read no pattern unless a decoration record is present, whose rows (the
// output routine's own) are authoritative. When unsure nothing prints: missing furniture
// is a lesser defect than wrong furniture. With a decoration record (furnrecord.go) the
// head and foot lines are the recorded ones; without one, the gates below find them.
func furnitureFromPages(pages []LayoutPage, setup PageSetup, recorded furnRecorded, lastPage int) furnPattern {
	return furnitureFromPagesWithNumbers(pages, setup, recorded, lastPage, nil, nil)
}

// furnitureFromPagesWithNumbers is furnitureFromPages with the printed page numbers and, when mark is given, the names of
// headings marked in the pages' lines (furnheads.go) before their folios are read.
func furnitureFromPagesWithNumbers(pages []LayoutPage, setup PageSetup, recorded furnRecorded, lastPage int, pageNumbers map[int64]string,
	mark func([]LayoutPage, []map[string][]furnLine)) furnPattern {
	if len(pages) == 0 || (recorded == nil && (len(pages) < 3 || SlideSized(setup.Width, setup.Height))) {
		return furnPattern{}
	}
	left, right := setup.Left, setup.Width-setup.Right
	if right-left <= 0 {
		return furnPattern{}
	}
	sampled := pages[:min(len(pages), furnSampleLimit)]
	perPage := furnPageLines(sampled, setup, recorded)
	deck := recorded != nil && SlideSized(setup.Width, setup.Height)
	if mark != nil {
		mark(sampled, perPage)
	}
	offset := furnMarkNumbers(perPage, lastPage, deck, pageNumbers)
	first := map[string][]furnLine{}
	if recorded != nil {
		first = furnFirstPage(perPage[0])
	}
	furnReduceUnsure(perPage)
	pattern := furnPattern{byClass: map[string]map[string][]furnLine{}, offset: offset, body: setup.TextSize,
		block: furnPlace{left: left, right: right, top: setup.Top}}
	if deck {
		pattern.place = &furnPlace{left: left, right: right}
	}
	for _, class := range furnBodyClasses(perPage) {
		pattern.byClass[class] = map[string][]furnLine{}
		for _, band := range []string{"head", "foot"} {
			if lines, ok := furnClassPattern(perPage, class, band, offset, recorded != nil); ok {
				pattern.byClass[class][band] = lines
			}
		}
	}
	// No third page was read: an odd page then prints what the even one does, as one-sided pages are alike.
	if recorded != nil && len(perPage) == 2 && !setup.TwoSided && furnPageClass(perPage[1], 1) == "even" {
		pattern.byClass["odd"] = maps.Clone(pattern.byClass["even"])
	}
	pattern.byClass["first"] = first
	if recorded == nil {
		pattern.byClass["first"] = pattern.firstPageLines(perPage[0])
	}
	if !pattern.prints() {
		return furnPattern{}
	}
	return pattern
}

// prints reports whether a page of any class prints a line.
func (p furnPattern) prints() bool {
	for _, bands := range p.byClass {
		for _, lines := range bands {
			if len(lines) > 0 {
				return true
			}
		}
	}
	return false
}

// furnPageLines is each sampled page's head and foot lines, read from the record or by the gates, their
// segments placed as on an odd page.
func furnPageLines(sampled []LayoutPage, setup PageSetup, recorded furnRecorded) []map[string][]furnLine {
	// The block's edges are the derived setup's margins: the top margin's lower edge is
	// where the block starts, so a head line's top stands above it and a foot line's
	// bottom below the bottom margin's upper edge. A second gate from the pages' own word
	// extents (the 3rd percentile of word bottoms, the 97th of word tops: near the
	// block's first and last lines' edges) keeps the block's own last lines out of the
	// foot when a folio stands a footskip below them at a gap the pitch arithmetic
	// cannot separate, and a title page's title lines out of the head.
	headGate, footGate := setup.Top+2, setup.Height-setup.Bottom-2
	headPct, footPct := furniturePctGates(sampled)
	perPage := make([]map[string][]furnLine, len(sampled))
	for index, page := range sampled {
		left, right, shift := setup.furnBlock(pageNumberOf(page, index))
		if recorded != nil {
			head, foot := recorded[index].furnSplit(setup.Top)
			perPage[index] = map[string][]furnLine{"head": furnLinesOf(head, left, right), "foot": furnLinesOf(foot, left, right)}
			furnShift(perPage[index], shift)
			perPage[index][furnUnplaced] = furnUnplacedRow(recorded[index])
			continue
		}
		perPage[index] = map[string][]furnLine{
			"head": furnitureLines(page, "head", left, right, headGate, headPct, setup.Pitch),
			"foot": furnitureLines(page, "foot", left, right, footGate, footPct, setup.Pitch),
		}
		furnShift(perPage[index], shift)
	}
	return perPage
}

// furnFirstPage is what the first page prints of its recorded lines: each whole, as LaTeX's output routine set
// it on that page (a journal's notice under the title, papers6/1518's "Under consideration for publication in
// J. Fluid Mech."), a line holding a formula with its folio alone.
func furnFirstPage(bands map[string][]furnLine) map[string][]furnLine {
	out := map[string][]furnLine{}
	for band, lines := range bands {
		for _, line := range lines {
			if line.scripted {
				line = furnFolioSegments(line)
			}
			if len(line.segments) > 0 {
				out[band] = append(out[band], line)
			}
		}
	}
	return out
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
	out := furnLine{size: line.size, style: line.style, base: line.base}
	for _, segment := range line.segments {
		if segment.folio >= 0 && segment.counted != segment.folio+1 && furnOtherNumber(segment) {
			segment = segment.folioAlone()
		}
		out.segments = append(out.segments, segment)
	}
	return out
}

// furnOtherNumber reports a digit in any word of the segment but its folio and page total.
func furnOtherNumber(segment furnSegment) bool {
	for index, word := range segment.words {
		if index != segment.folio && index != segment.furnTotalIndex() && strings.ContainsAny(word, "0123456789") {
			return true
		}
	}
	return false
}

// furniturePctGates is the percentile gate pair: a head line's bottom below the first
// (3rd percentile of word bottoms, plus slack), a foot line's top above the last
// (97th percentile of word tops, less slack). Zero when no word boxes are recorded.
func furniturePctGates(pages []LayoutPage) (headPct, footPct float64) {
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
func furnitureLines(page LayoutPage, band string, left, right, gate, pctGate, bodyPitch float64) []furnLine {
	lines := layoutLines(page)
	if len(lines) < 2 || gate == 0 || pctGate == 0 {
		return nil
	}
	lines, centres := furnSortedLines(lines)
	pitch := furnPitch(centres)
	// A sparse or display-math-heavy page inflates its per-page median line gap
	// past the footskip, hiding its folio (papers4/0969 page 5: 24.3pt pitch vs
	// 14.4pt body pitch, hiding a 30pt folio gap and dropping odd-page footers).
	if bodyPitch > 0 && (pitch <= 0 || bodyPitch < pitch) {
		pitch = bodyPitch
	}
	if pitch <= 0 {
		return nil
	}
	picked := furnTrimRun(furnRun(lines, centres, pitch, band), band, gate, pctGate, furnBodyHeight(lines))
	return furnLinesOf(picked, left, right)
}

// furnLinesOf is picked head or foot lines as recorded segments, nil when none has a
// segment.
func furnLinesOf(picked [][]furnWord, left, right float64) []furnLine {
	out := make([]furnLine, 0, len(picked))
	for _, line := range picked {
		if segments := furnSegments(line, left, right); len(segments) > 0 {
			style := line[0].style
			size := furnLineSize(line)
			if style.single && style.size > 0 {
				size = style.size
			}
			scripted := furnScripted(line)
			if marked, ok := furnMarkScripts(line); scripted && ok {
				segments, scripted = furnSegments(marked, left, right), false
			}
			base, _ := furnLineBaseline(line)
			out = append(out, furnLine{segments: segments, size: size, style: style, base: base, scripted: scripted})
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
			sum += float64((word.y0 + word.y1) / 2)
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
func layoutLines(page LayoutPage) [][]furnWord {
	words := []furnWord{}
	for at, word := range page.Words {
		if len(word.Boxes) == 0 {
			continue
		}
		box := word.Boxes[0]
		if len(box) != 4 {
			continue
		}
		words = append(words, furnWord{text: word.Text, x0: box[0], y0: box[1], x1: box[2], y1: box[3],
			size: word.Size, minSize: word.MinSize, index: at, glyphs: word.Glyphs})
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
		centre := float64((word.y0 + word.y1) / 2)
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

// furnSegments cuts one line into segments at x gaps over furnSegmentGapPt, splits an edge
// folio off a segment (furnSplitEdgeFolio) and classes each segment (furnClass).
func furnSegments(line []furnWord, left, right float64) []furnSegment {
	groups := [][]furnWord{}
	for _, word := range line {
		last := len(groups) - 1
		if last >= 0 && word.x0-groups[last][len(groups[last])-1].x1 <= furnSegmentGapPt {
			groups[last] = append(groups[last], word)
			continue
		}
		groups = append(groups, []furnWord{word})
	}
	segments := []furnSegment{}
	for _, group := range groups {
		for _, part := range furnSplitEdgeFolio(group, left, right) {
			segments = append(segments, furnSegmentOf(part, left, right))
		}
	}
	return segments
}

// furnSegmentOf is one run of words as a segment, its kerned words marked.
func furnSegmentOf(run []furnWord, left, right float64) furnSegment {
	words := make([]string, len(run))
	var kerned []bool
	for index, word := range run {
		words[index] = word.text
		if index > 0 && word.kerned {
			if kerned == nil {
				kerned = make([]bool, len(run))
			}
			kerned[index] = true
		}
	}
	x0, x1 := run[0].x0, run[len(run)-1].x1
	return furnSegment{words: words, kerned: kerned, folio: -1, class: furnClass(x0, x1, left, right), x0: x0, x1: x1}
}

// furnSplitEdgeFolio splits a run's last word off when it is a bare number standing at the
// block's right edge and the rest of the run is centred on the block (and likewise a first
// word at the left edge): amsart sets its head as \hfil text \hfil \llap{folio}, the folio of
// no width, so the text is centred on the whole block, and a long centred title ends closer
// to the folio than furnSegmentGapPt (papers/0051: 10.7pt; papers2/0431: 7.3pt): the folio
// printed beside the centred text, not at the edge. A number printed over the end of a title too long for the
// line is no part of it either. Any other run keeps its number: a
// right-set "Title \quad 3", or a line from the left edge ending in a year.
func furnSplitEdgeFolio(run []furnWord, left, right float64) [][]furnWord {
	if len(run) < 2 {
		return [][]furnWord{run}
	}
	bound := furnEdgeShare * (right - left)
	first, last := run[0], run[len(run)-1]
	if _, ok := folioToken(last.text); ok && last.x0 > right && last.x0 < run[len(run)-2].x1+furnEdgeSlack {
		return [][]furnWord{run[:len(run)-1], {last}}
	}
	if _, ok := folioToken(last.text); ok && absFloat(last.x1-right) <= bound &&
		(furnCentred(run[:len(run)-1], left, right) || (last.folioRow && furnMiddle(run[:len(run)-1], left, right))) {
		return [][]furnWord{run[:len(run)-1], {last}}
	}
	if _, ok := folioToken(first.text); ok && absFloat(first.x0-left) <= bound &&
		(furnCentred(run[1:], left, right) || (first.folioRow && furnMiddle(run[1:], left, right))) {
		return [][]furnWord{{first}, run[1:]}
	}
	return [][]furnWord{run}
}

// furnCentred reports whether a run is centred on the block [left, right] as amsart centres
// its head text: its centre within furnCentreShare of the block width of the block's centre,
// and clear of both edges by more than that (a line from the left edge ending a little short
// of the right one has its centre near the block's too).
func furnCentred(run []furnWord, left, right float64) bool {
	bound := furnCentreShare * (right - left)
	return furnMiddle(run, left, right) && run[0].x0-left > bound && right-run[len(run)-1].x1 > bound
}

// furnMiddle reports whether a run's centre is the block's, within furnCentreShare of the block width.
func furnMiddle(run []furnWord, left, right float64) bool {
	middle := float64((run[0].x0 + run[len(run)-1].x1) / 2)
	return absFloat(middle-float64((left+right)/2)) <= furnCentreShare*(right-left)
}

// furnClass is a segment's horizontal position class from its extent [x0, x1] in the block
// [left, right]: "left" ("right") when its left (right) edge stands within furnEdgeShare of
// the block's and nearer it than the segment's centre to the block's centre, so a long text
// set flush at one edge is no centred text (papers/0098's title, papers5/1224's foot);
// otherwise the third of the block holding its centre.
func furnClass(x0, x1, left, right float64) string {
	bound := furnEdgeShare * (right - left)
	nearLeft, nearRight := absFloat(x0-left), absFloat(x1-right)
	nearCentre := absFloat(float64((x0+x1)/2) - float64((left+right)/2))
	switch {
	case nearLeft <= bound && nearLeft < nearCentre && nearLeft <= nearRight:
		return "left"
	case nearRight <= bound && nearRight < nearCentre:
		return "right"
	}
	fraction := (float64((x0+x1)/2) - left) / (right - left)
	switch {
	case fraction < 0.35:
		return "left"
	case fraction > 0.65:
		return "right"
	}
	return "centre"
}
