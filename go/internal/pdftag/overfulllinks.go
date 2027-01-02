package pdftag

import (
	"maps"
	"slices"
)

// The link that goes past the margin and on in the next line. TeX ends the box of its first piece where the line should end, so
// the letters that stand out of an overfull line ("a/" of ".../licenses/by-sa/4.0/") lie beside it, and were read as text
// between two halves of the link.

// pastMargin are the glyphs between the box of the first annotation and that of the next one, when both are pieces of one link: they
// lead to the same place, lie over two lines of one text, and no space stands between them.
func (t *tagger) pastMargin(links []linkAnnot) []int {
	if len(links) < 2 || links[0].page != links[1].page || !t.file.sameTarget(links[0].annot, links[1].annot) {
		return nil
	}
	number := links[0].page
	held, next := t.linkGlyphs(number, links[0].rects), t.linkGlyphs(number, links[1].rects)
	if len(held) != 1 || len(next) != 1 {
		return nil
	}
	leaf := slices.Collect(maps.Keys(held))[0]
	if len(next[leaf]) == 0 {
		return nil
	}
	painted := t.painted[number]
	last, goal := held[leaf][len(held[leaf])-1], next[leaf][0]
	if goal <= last+1 || painted[goal].baseline[1] == painted[last].baseline[1] {
		return nil
	}
	var past []int
	for ordinal := last; ordinal < goal; ordinal++ {
		glyph := painted[ordinal]
		if glyph.unknown || glyph.spaced || glyph.baseline[1] != painted[last].baseline[1] || t.binding.leafOf[glyphRef{number, ordinal}] != leaf {
			return nil
		}
		if ordinal > last {
			past = append(past, ordinal)
		}
	}
	return past
}
