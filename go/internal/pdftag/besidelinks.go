package pdftag

import (
	"math"
	"slices"
)

// A link that lies over nothing the page's text holds: an icon behind an author's name, drawn or included. The Link
// belongs to the text that is printed beside it on its line; at the end of the document a reader met it without knowing
// whose it is.

// besideMargin is how far (bp) the box of such a link may reach into the text beside it, whose own box is a little wider.
const besideMargin = 2

// besideReach is how far (bp) an icon stands from its text at most: less than the 10 pt between two columns. besideHeight is how high
// such an icon is at most, two lines of small text; anything higher is a picture of its own, and no line of text is its line.
const (
	besideReach  = 8
	besideHeight = 20
)

// besideText is the text element printed beside a box on its line, no further from it than the box is high or besideReach,
// the one before it unless that behind it is much nearer, and the content ordinal that puts a Link there: that of the last
// glyph before the box, or without one the ordinal before the first glyph behind it. Nil when there is none, or when the
// page paints other text under the box.
func (w *treeWriter) besideText(number int, box bounds) (host *selem, at glyphRef) {
	height := box[3] - box[1]
	if height > besideHeight {
		return nil, glyphRef{}
	}
	reach := min(height, besideReach)
	near := [2]float64{reach, reach} // the least distance before the box and behind it
	var found [2]*selem
	var ordinals [2]int
	for ordinal, glyph := range w.t.painted[number] {
		if glyph.unknown || glyph.fall != 0 || !glyph.onLine(bounds{math.Inf(-1), box[1], math.Inf(1), box[3]}) {
			continue
		}
		if glyph.inBox(box) {
			return nil, glyphRef{}
		}
		under := w.textHost(glyphRef{number, ordinal})
		if under == nil {
			continue
		}
		distances := [2]float64{box[0] - glyph.baseline[0] - glyph.advance, glyph.baseline[0] - box[2]}
		for side, distance := range distances {
			if distance >= -besideMargin && math.Max(distance, 0) <= near[side] {
				near[side], found[side], ordinals[side] = math.Max(distance, 0), under, ordinal
			}
		}
	}
	side := 0
	if found[0] == nil || found[1] != nil && near[1]+float64(height/2) < near[0] {
		side = 1 // much nearer
	}
	if found[side] == nil {
		return nil, glyphRef{}
	}
	return found[side], glyphRef{number, w.contentOrdinal(number, ordinals[side]) - side}
}

// pictureUnder is the Figure that most of a link's box lies over, nil for none.
func (w *treeWriter) pictureUnder(number int, box bounds) (found *selem) {
	at := slices.IndexFunc(w.t.prepared, func(page *prepared) bool { return page.number == number })
	if at < 0 || w.t.prepared[at].mapper == nil {
		return nil
	}
	most := (box[2] - box[0]) * (box[3] - box[1]) / 2
	w.eachPicture(w.t.prepared[at], func(element *selem, picture bounds) {
		common := box.intersect(picture)
		width, height := common[2]-common[0], common[3]-common[1]
		if width > 0 && height > 0 && width*height > most {
			found, most = element, width*height
		}
	})
	return found
}

// textHost is the text element that a glyph is read in, nil for a glyph of anything else.
func (w *treeWriter) textHost(ref glyphRef) *selem {
	if host := w.readIn(w.t.binding.leafOf[ref]); host != nil && textRoles[host.role] {
		return host
	}
	return nil
}

// readIn is the element of a leaf, the one around it for the leaf of a Link.
func (w *treeWriter) readIn(leaf string) *selem {
	for linked := w.t.linkHosts[leaf]; linked != nil; linked = w.t.linkHosts[leaf] {
		leaf = linked.leaf
	}
	return w.t.builder.leaves[leaf]
}

// contentOrdinal is the place of a layout glyph in the page's content, which orders marked content; the glyph's own index
// where the page has no mapping.
func (w *treeWriter) contentOrdinal(number, painted int) int {
	for _, page := range w.t.prepared {
		if page.number == number && page.mapper != nil {
			if at := slices.Index(page.mapper.mapping, painted); at >= 0 {
				return at
			}
		}
	}
	return painted
}

// hasArea reports whether a box can be pointed at.
func hasArea(b bounds) bool { return b[2]-b[0] > 0.5 && b[3]-b[1] > 0.5 }
