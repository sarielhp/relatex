package pagetext

import (
	"cmp"
	"math"
	"slices"
	"strconv"
)

// A line that runs over the edge of the paper: mutool gives its words up to the edge, the page has them whole (the URLs of papers5/1187, p. 22).
// The records of TeX have the glyphs beyond the edge too, and are read on from where mutool stopped.

const (
	// edgeStep is the most room, in ems, between the last glyph that mutool gives and the edge, and between two glyphs of the line beyond it.
	edgeStep = 1.0
	// edgeSpace is the least room between two words, in ems.
	edgeSpace = 0.15
	// edgeLine is how far apart, in bp, the places of the glyphs of one line are at most.
	edgeLine = 0.1
)

// edgeGlyph is a glyph of the records that ends beyond the right edge of the paper: its places in bp.
type edgeGlyph struct {
	char               string
	left, right, below float64
}

// overEdge are the glyphs of a page that end beyond its right edge, from the left.
func (p *recordPage) overEdge() []edgeGlyph {
	columns := p.Glyphs
	if p.Width <= 0 {
		return nil
	}
	var found []edgeGlyph
	across, down := 0.0, 0.0
	for index := range min(len(columns.Text), len(columns.DX), len(columns.DY), len(columns.Font), len(columns.Char)) {
		across, down = across+columns.DX[index], down+columns.DY[index]
		right := across + p.Metrics[strconv.Itoa(columns.Font[index])+":"+strconv.Itoa(columns.Char[index])][0]
		if right > p.Width && value(columns.Picture, index) == 0 {
			found = append(found, edgeGlyph{character(columns.Text[index]), across / spPerBP, right / spPerBP, down / spPerBP})
		}
	}
	slices.SortStableFunc(found, func(a, b edgeGlyph) int { return cmp.Compare(a.left, b.left) })
	return found
}

// overTheEdge reads on a line that mutool ended at the edge of the paper. What stands beyond the edge by itself is no part of a line.
func (r *reader) overTheEdge() {
	before := r.last.right
	for _, own := range r.places.over[r.page] {
		if math.Abs(own.below-r.last.below) > edgeLine || own.left <= r.last.left+edgeLine {
			continue
		}
		room := own.left - before
		if room > edgeStep*r.size {
			return
		}
		if room > edgeSpace*r.size {
			r.kind = inText
			r.close()
		}
		r.further = false
		r.add(own.char, own.left, own.below)
		before = own.right
	}
}
