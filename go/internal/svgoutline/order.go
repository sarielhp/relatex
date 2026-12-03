package svgoutline

import "sort"

// Stacked fonts are glyphs of different fonts painted at one placement with the same text: xy-pic
// draws an arrow tip as one glyph of xyatip10 and one of xybtip10 at one point, both read as
// U+FFFD (papers/0102). Their SVG uses name different fonts (font_17_2 and font_18_2) and nothing
// but the order of painting tells which use is which paint: MuPDF's paint trace and its SVG device
// draw one display list, so the k-th of those paints (by paint index) is the k-th of those uses (by
// use index). The pairing holds only when the paints are as many as the uses and come from
// distinct fonts drawn by distinct SVG fonts; the validator's font identity (bindFont) then checks
// it against every other glyph of those fonts on the page.

// stackedFontUse is the use a paint binds to among several matches by paint order, or false.
func (b *binder) stackedFontUse(paint *Paint, first string) (Use, bool) {
	if first == "" {
		return Use{}, false
	}
	paints := b.placementPaints(first, paint.Matrix)
	uses := []Use{}
	for _, entry := range b.candidates[first].near(matrixOrigin(paint.Matrix)) {
		if closeMatrix(entry.Matrix, paint.Matrix) {
			uses = append(uses, entry)
		}
	}
	if len(paints) != len(uses) || len(uses) < 2 {
		return Use{}, false
	}
	sort.Slice(paints, func(a, c int) bool { return paints[a].Index < paints[c].Index })
	sort.Slice(uses, func(a, c int) bool { return uses[a].Use < uses[c].Use })
	if !sameFontPattern(paints, uses) {
		return Use{}, false
	}
	for rank, entry := range paints {
		if entry.Index == paint.Index && !b.used[uses[rank].Use] {
			return uses[rank], true
		}
	}
	return Use{}, false
}

// placementPaints are the page's text paints whose text starts with first, at the matrix.
func (b *binder) placementPaints(first string, matrix [6]float64) []*Paint {
	found := []*Paint{}
	for _, entry := range b.all {
		if entry.Operation != "fill_text" && entry.Operation != "clip_text" {
			continue
		}
		entryText := spaceText(requirePaintText(entry))
		if entryText == "" || []rune(entryText)[0] != []rune(first)[0] {
			continue
		}
		if closeMatrix(entry.Matrix, matrix) {
			found = append(found, entry)
		}
	}
	return found
}

// sameFontPattern: the paints, in paint order, come from at least two fonts, and the uses, in use
// order, from SVG fonts that repeat in the same places: paint i and paint j are one font exactly
// when use i and use j are one SVG font. An arrow tip drawn twice at one point (xy-pic, a double
// arrow: xyatip, xybtip, xyatip, xybtip) has this pattern; all-distinct fonts are its simplest form.
func sameFontPattern(paints []*Paint, uses []Use) bool {
	distinct := map[string]bool{}
	for index, entry := range paints {
		distinct[paintFont(entry.Font)] = true
		for other := range index {
			if (paintFont(entry.Font) == paintFont(paints[other].Font)) != (prefix(uses[index].Path) == prefix(uses[other].Path)) {
				return false
			}
		}
	}
	return len(distinct) >= 2
}

// stackedFontCompanion: entry is an unbound use stacked on a bound use of another SVG font, with
// the same text at one placement. MuPDF's structured text keeps one character for the stacked
// zero-advance glyphs (the xyatip half of the arrow tip, not the xybtip half), so the other has
// no text glyph to bind to; the page SVG still draws it, as for stacked pieces (stack.go).
func stackedFontCompanion(entry Use, bound []Use) bool {
	font := prefix(entry.Path)
	for _, other := range bound {
		if other.Text == entry.Text && (prefix(other.Path) != font || other.Path != entry.Path) &&
			closeMatrix(other.Matrix, entry.Matrix) {
			return true
		}
	}
	return false
}
