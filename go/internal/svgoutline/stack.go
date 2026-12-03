package svgoutline

// A stacked piece is one of the copies of an extensible delimiter's extension glyph that TeX
// stacks to build a tall bar (\left| or \left\| around a tall formula, \bigg|): one outline, at
// one scale and one horizontal placement, each copy overlapping the next. The page SVG and the
// paint trace keep every copy; MuPDF's structured text measures these zero-advance glyphs as
// overlapping repeats of one character and merges them (it flags the kept one bold), so some
// copies have no text glyph to bind to (papers/0124: three pieces, two characters). The page
// SVG still draws them; only the binding of text to ink lacks them. A copy is a stacked piece
// when it touches, within the overprint tolerance, a bound copy or a copy already admitted, so
// the admitted copies form one unbroken column with a glyph the text binds.

// stackedPieces is the uses of unbound that continue a column of a bound use of their outline.
func stackedPieces(unbound []Use, bound map[string][]Use) map[int64]bool {
	admitted := map[int64]bool{}
	column := map[string][]Use{}
	for path, entries := range bound {
		column[path] = append([]Use(nil), entries...)
	}
	for changed := true; changed; {
		changed = false
		for _, entry := range unbound {
			if admitted[entry.Use] || !continuesColumn(entry, column[entry.Path]) {
				continue
			}
			admitted[entry.Use] = true
			column[entry.Path] = append(column[entry.Path], entry)
			changed = true
		}
	}
	return admitted
}

// continuesColumn: entry is a copy of one of the column's uses at its scale and horizontal place
// whose outline box touches it vertically.
func continuesColumn(entry Use, column []Use) bool {
	if !entry.HasBounds {
		return false
	}
	for _, other := range column {
		if !other.HasBounds || !CloseFloats(entry.Matrix[:5], other.Matrix[:5]) ||
			CloseFloats(entry.Matrix[5:], other.Matrix[5:]) {
			continue
		}
		if touching(entry.Bounds[1], entry.Bounds[3], other.Bounds[1], other.Bounds[3]) {
			return true
		}
	}
	return false
}

// touching: two intervals overlap or lie at most the overprint tolerance apart.
func touching(top, bottom, otherTop, otherBottom float64) bool {
	return top <= otherBottom+overprint && otherTop <= bottom+overprint
}
