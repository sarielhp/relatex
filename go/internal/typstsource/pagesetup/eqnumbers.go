package pagesetup

import (
	"math"
	"regexp"
	"sort"
)

// Equation number side (leqno): a document whose class puts its equation numbers at the
// left margin (papers6/0785: amsart's leqno default; papers/0012; a documentclass[leqno]
// or amsmath [leqno]) printed its tags at the left edge of the text block in LaTeX, and the
// Typst export must set them there too (math.equation number-align: start, and the merged
// rows / tag-below fallback mirrored to the left), or the overflow check's tag side fails.
//
// The side is read from the bundle's layout part, never from the source's options: the
// recorded word boxes hold a tag-like word ("(3.4)") at a column's left edge, alone on its
// display line (or far from the next word) — an inline reference at a wrapped line's start
// is followed at once by the next word, a display's tag is not. Three such tags across the
// first layout part's pages are needed: one left-edge label in a right-tag document (a
// list number, a hanging theorem label) must not flip the whole document's side.

// eqTagNumber is a tag that holds a digit or is the starred form: panel labels "(a)", "(b)" and
// glossary or hypothesis names "(WTS)", "(M1)"-style words are not equation numbers.
var eqTagNumber = regexp.MustCompile(`\A\((?:[A-Z]\.)?[0-9]+(?:[.\-][0-9A-Za-z]+)*[a-z]?\)\z|\A\(\*\)\z`)

const (
	// A tag's ink box starts at the column edge within this slack (the measured examples
	// sit about 1pt inside it), and the next word of its line is at least this far past
	// the tag's end when the tag is not alone on the line.
	eqTagLeftSlackPt = 6.0
	eqTagMinGapPt    = 12.0
	// The fewest qualifying left-edge tags over the first part's pages that call a
	// document leqno.
	eqTagsLeftMin = 3
)

// tagsOnLeft reports whether the layout pages print equation numbers at a column's left
// edge: a tag-like word is the first word of its line, at a column's left edge (the
// setup's derived edges), isolated from what follows it (and, alone on its line, sharing
// its baseline with the display), on at least eqTagsLeftMin lines.
func tagsOnLeft(pages []LayoutPage, setup PageSetup) bool {
	return tagCount(pages, setup) >= eqTagsLeftMin
}

// tagCount is the number of qualifying left-edge tags among the pages.
func tagCount(pages []LayoutPage, setup PageSetup) int {
	count := 0
	for index, page := range pages {
		lefts := setup.columnLeftsFor(pageNumberOf(page, index))
		for _, line := range pageLines(page) {
			first := line[0]
			if !eqTagNumber.MatchString(first.Text) || !atColumnLeft(eqWordSpan(first).lo, lefts) {
				continue
			}
			if len(line) > 1 && eqWordSpan(line[1]).lo-eqWordSpan(first).hi < eqTagMinGapPt {
				continue
			}
			if len(line) == 1 && !hasBaselinePartner(page, line[0]) {
				continue
			}
			count++
		}
	}
	return count
}

// tagsOnLeft reads the body pages from mainStart one part at a time until enough
// left-edge tags decide the side, so a tag after the margin sample window is still read.
func (d LayoutData) tagsOnLeft(setup PageSetup, mainStart int) bool {
	count := 0
	d.eachPage(mainStart, 0, func(page LayoutPage) bool {
		count += tagCount([]LayoutPage{page}, setup)
		return count >= eqTagsLeftMin
	})
	return count >= eqTagsLeftMin
}

// TagsLeftInPages reports whether the recorded pages print equation numbers at their
// text block's left edge when no page setup could be derived (a short document whose body
// never reaches the right edge): the column edge is the most common left x of the pages'
// line starts, so a page number or margin note further left does not move it. All pages
// of the first part contribute tags, like the derived setup's reading.
func TagsLeftInPages(pages []LayoutPage) bool {
	left, ok := modalLineStart(pages)
	if !ok {
		return false
	}
	return tagsOnLeft(pages, PageSetup{Left: left, Columns: 1})
}

// modalLineStart is the most common left x of the pages' line starts, rounded to the
// nearest point (ties take the smaller x); false when the pages hold no lines.
func modalLineStart(pages []LayoutPage) (float64, bool) {
	counts := map[int]int{}
	for _, page := range pages {
		for _, line := range pageLines(page) {
			x := int(math.Round(eqWordSpan(line[0]).lo))
			counts[x]++
		}
	}
	best, bestCount := 0, 0
	for x, count := range counts {
		if count > bestCount || (count == bestCount && x < best) {
			best, bestCount = x, count
		}
	}
	return float64(best), bestCount > 0
}

// pageLines groups a page's words by their recorded line, each group sorted by x; a part
// without line numbers falls back to grouping by the boxes' bottoms.
func pageLines(page LayoutPage) [][]LayoutWord {
	groups := map[int][]LayoutWord{}
	keys := []int{}
	hasLines := false
	for _, word := range page.Words {
		if len(word.Boxes) == 0 {
			continue
		}
		hasLines = hasLines || word.Line != 0
	}
	keyOf := func(word LayoutWord) int {
		if word.Line != 0 {
			return word.Line
		}
		if hasLines {
			return -1
		}
		return int(math.Round(eqWordSpan(word).hiY * 2))
	}
	for _, word := range page.Words {
		if len(word.Boxes) == 0 {
			continue
		}
		if key := keyOf(word); key >= 0 {
			if _, seen := groups[key]; !seen {
				keys = append(keys, key)
			}
			groups[key] = append(groups[key], word)
		}
	}
	sort.Ints(keys)
	lines := make([][]LayoutWord, 0, len(keys))
	for _, key := range keys {
		line := groups[key]
		sort.Slice(line, func(i, j int) bool { return eqWordSpan(line[i]).lo < eqWordSpan(line[j]).lo })
		lines = append(lines, line)
	}
	return lines
}

type eqSpan struct{ lo, hi, hiY float64 }

// eqWordSpan is one word's x extent over its boxes (the first box's bottom for line grouping).
func eqWordSpan(word LayoutWord) eqSpan {
	span := eqSpan{lo: math.Inf(1), hi: math.Inf(-1)}
	for _, box := range word.Boxes {
		if len(box) == 4 {
			span.lo = min(span.lo, box[0])
			span.hi = max(span.hi, box[2])
			span.hiY = max(span.hiY, box[3])
		}
	}
	return span
}

// atColumnLeft is x at a column's left edge, within the slack above.
func atColumnLeft(x float64, lefts []float64) bool {
	for _, left := range lefts {
		if edge := x - left; edge >= -2 && edge <= eqTagLeftSlackPt {
			return true
		}
	}
	return false
}

// eqBaselineSlackPt is how far a display's glyphs may sit from the tag's baseline.
const eqBaselineSlackPt = 4.0

// hasBaselinePartner reports whether another recorded line holds a word on the tag's
// baseline to its right: a left-hand equation number is alone on its own line yet shares its
// baseline with the display's math, while a list label or a caption word alone at the
// edge has nothing beside it.
func hasBaselinePartner(page LayoutPage, tag LayoutWord) bool {
	span := eqWordSpan(tag)
	for _, word := range page.Words {
		if word.Line == tag.Line || len(word.Boxes) == 0 {
			continue
		}
		other := eqWordSpan(word)
		if other.lo >= span.hi+eqTagMinGapPt && math.Abs(other.hiY-span.hiY) <= eqBaselineSlackPt {
			return true
		}
	}
	return false
}
