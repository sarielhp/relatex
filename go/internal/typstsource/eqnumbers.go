package typstsource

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
// is followed at once by the next word, a display's tag is not. Three such tags in the
// pages read are the evidence; a document with fewer numbered displays keeps the right
// side it had, whatever its class said.

// eqTagNumber is a tag that holds a digit or is the starred form: panel labels "(a)", "(b)" and
// glossary or hypothesis names "(WTS)", "(M1)"-style words are not equation numbers.
var eqTagNumber = regexp.MustCompile(`\A\((?:[A-Z]\.)?[0-9]+(?:[.\-][0-9A-Za-z]+)*[a-z]?\)\z|\A\(\*\)\z`)

const (
	// A tag's ink box starts at the column edge within this slack (the measured examples
	// sit about 1pt inside it), and the next word of its line is at least this far past
	// the tag's end when the tag is not alone on the line.
	eqTagLeftSlackPt = 6.0
	eqTagMinGapPt    = 12.0
	// eqTagsLeftMin tags at a column's left edge before the side is read as left.
	eqTagsLeftMin = 3
)

// tagsOnLeft reports whether the layout pages print equation numbers at a column's left
// edge: at least eqTagsLeftMin tag-like words are the first word of their line, at a
// column's left edge (the setup's derived edges), isolated from what follows them.
func tagsOnLeft(pages []layoutPage, setup pageSetup) bool {
	lefts := setup.columnLefts()
	if len(lefts) == 0 {
		return false
	}
	found := 0
	for _, page := range pages {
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
			found++
			if found >= eqTagsLeftMin {
				return true
			}
		}
	}
	return false
}

// pageLines groups a page's words by their recorded line, each group sorted by x; a part
// without line numbers falls back to grouping by the boxes' bottoms.
func pageLines(page layoutPage) [][]layoutWord {
	groups := map[int][]layoutWord{}
	keys := []int{}
	hasLines := false
	for _, word := range page.Words {
		if len(word.Boxes) == 0 {
			continue
		}
		hasLines = hasLines || word.Line != 0
	}
	keyOf := func(word layoutWord) int {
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
	lines := make([][]layoutWord, 0, len(keys))
	for _, key := range keys {
		line := groups[key]
		sort.Slice(line, func(i, j int) bool { return eqWordSpan(line[i]).lo < eqWordSpan(line[j]).lo })
		lines = append(lines, line)
	}
	return lines
}

type eqSpan struct{ lo, hi, hiY float64 }

// eqWordSpan is one word's x extent over its boxes (the first box's bottom for line grouping).
func eqWordSpan(word layoutWord) eqSpan {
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
func hasBaselinePartner(page layoutPage, tag layoutWord) bool {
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
