package pdftag

import (
	"math"
	"slices"
	"strings"
	"unicode"
)

// Program listings (decision 105, "Listings"). The model has a listing as a code node with a paragraph a line. A line
// stays a paragraph of its own, so that a reader stops at each, and what it holds is a Code element; its indentation,
// which TeX only moves by, is measured on the page and written as spaces.

// code is a listing's element.
func (b *builder) code(n node) *selem {
	element := &selem{role: "Div"}
	var lines []string
	for _, child := range n.Children {
		for _, line := range b.build(child) {
			if line.role == "P" && line.leaf != "" {
				line.role = "Code"
				lines = append(lines, line.leaf)
				if startsWithFormula(b.doc.Nodes[child].Content) {
					b.leadByFormula(line.leaf)
				}
				line = &selem{role: "P", kids: []*selem{line}}
			}
			element.kids = append(element.kids, line)
		}
	}
	b.listings = append(b.listings, lines)
	return element
}

// startsWithFormula reports whether a formula is the first of a line's code, behind its number.
func startsWithFormula(items []contentItem) bool {
	for _, item := range items {
		if item.Type == "math" {
			return true
		}
		if item.Type != "text" || strings.ContainsFunc(item.Text, func(r rune) bool { return !unicode.IsSpace(r) && !unicode.IsDigit(r) }) {
			return false
		}
	}
	return false
}

func (b *builder) leadByFormula(leaf string) {
	if b.formulaLed == nil {
		b.formulaLed = map[string]bool{}
	}
	b.formulaLed[leaf] = true
}

// leadSuffix marks the leaf of the line number that begins a listing's line in the model and is painted behind it, as
// lineno's are (papers4 1081). Its glyphs are marked content of the line's element, read before the rest.
const leadSuffix = "#n"

// leadNumbers gives such numbers their leaves.
func (t *tagger) leadNumbers() {
	byLeaf := t.textGlyphs()
	for _, leaf := range slices.Concat(t.builder.listings...) {
		refs := byLeaf[leaf]
		number := t.numberBehind(refs, []rune(t.leafText[leaf].text))
		if number == nil {
			continue
		}
		t.builder.leaves[leaf+leadSuffix] = t.builder.leaves[leaf]
		for _, ref := range number {
			t.binding.leafOf[ref] = leaf + leadSuffix
		}
	}
}

// numberBehind are the last glyphs of a line when they are the number its text begins with and stand left of the glyph
// painted first; nil otherwise.
func (t *tagger) numberBehind(refs []glyphRef, text []rune) []glyphRef {
	digits := 0
	for digits < len(text) && unicode.IsDigit(text[digits]) {
		digits++
	}
	read := t.readRunes(refs)
	at := len(read) - digits
	if digits == 0 || at <= 0 || read[at].ref == read[at-1].ref {
		return nil
	}
	first, number := t.glyphAt(refs[0]), t.glyphAt(read[at].ref)
	if read[at].ref.page != refs[0].page || number.baseline[0] >= first.baseline[0] {
		return nil
	}
	for index, r := range text[:digits] {
		if read[at+index].r != r {
			return nil
		}
	}
	return refs[slices.Index(refs, read[at].ref):]
}

// lead reports whether a leaf is such a number's, and the leaf it belongs to.
func lead(leaf string) (string, bool) { return strings.CutSuffix(leaf, leadSuffix) }

// greatestIndent bounds the spaces written before a line: what stands further right is no program's indentation.
const greatestIndent = 60

// indent adds the indentation of a listing's lines to what is written with their first glyphs. A line that starts with a
// formula has none written: its first glyph of text stands behind the formula, which is no indentation (papers3/0593).
func (t *tagger) indent(lines []string, byLeaf map[string][]glyphRef, found map[glyphRef]joint) {
	var starts []glyphRef
	var refs []glyphRef
	for _, leaf := range lines {
		line := byLeaf[leaf]
		if first := t.lineNumber(line, found); first < len(line) && !t.builder.formulaLed[leaf] {
			starts = append(starts, line[first])
		}
		refs = append(refs, line...)
	}
	pitch := t.pitch(refs)
	for len(starts) > 0 && pitch > 0 {
		column := t.column(starts)
		left := math.Inf(1)
		for _, ref := range column {
			left = min(left, t.glyphAt(ref).baseline[0])
		}
		for _, ref := range column {
			mark := found[ref]
			mark.before = min(int(math.Round((t.glyphAt(ref).baseline[0]-left)/pitch)), greatestIndent)
			if mark != (joint{}) {
				found[ref] = mark
			}
		}
		starts = starts[len(column):]
	}
}

// lineNumber is the number of glyphs of the line number a listing's line begins with, 0 without one; a line of digits alone
// has nothing else.
func (t *tagger) lineNumber(line []glyphRef, found map[glyphRef]joint) int {
	for index, ref := range line {
		text := t.textAt(ref)
		if text == "" || !unicode.IsDigit([]rune(text)[0]) {
			return 0
		}
		if found[ref].after {
			return index + 1
		}
	}
	return len(line)
}

// column is the listing's first lines that stand below one another, up to the next column or page.
func (t *tagger) column(starts []glyphRef) []glyphRef {
	for index := 1; index < len(starts); index++ {
		last, next := starts[index-1], starts[index]
		if last.page != next.page || t.glyphAt(next).baseline[1] <= t.glyphAt(last).baseline[1] {
			return starts[:index]
		}
	}
	return starts
}

// pitch is the width of a character of a listing: the median distance between the middles of neighbours on a line, for
// the package may set each character in the middle of a column of its own. 0 when there are none.
func (t *tagger) pitch(refs []glyphRef) float64 {
	var steps []float64
	for index := 1; index < len(refs); index++ {
		last, next := t.glyphAt(refs[index-1]), t.glyphAt(refs[index])
		if refs[index-1].page == refs[index].page && sameBaseline(last, next) {
			steps = append(steps, next.baseline[0]+float64(next.advance/2)-last.baseline[0]-float64(last.advance/2))
		}
	}
	if len(steps) == 0 {
		return 0
	}
	slices.Sort(steps)
	return steps[len(steps)/2]
}
