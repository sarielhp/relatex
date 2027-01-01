package pdftag

import "slices"

// liesOver reports whether a piece of a link lies over the Link of the piece before it and over nothing behind that: TeX
// writes one over the whole foot of a page when the link goes on overleaf, and the line's words before the link are not its.
func (t *tagger) liesOver(number int, rects []bounds, last *selem) bool {
	held := t.linkGlyphs(number, rects)
	if len(held[last.leaf]) == 0 {
		return false
	}
	end := slices.Max(held[last.leaf])
	for _, ordinals := range held {
		if slices.Max(ordinals) > end {
			return false
		}
	}
	return true
}
