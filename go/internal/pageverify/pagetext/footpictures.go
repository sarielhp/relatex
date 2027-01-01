package pagetext

import (
	"maps"
	"slices"
)

// The pictures of the copyright notices (a license badge) are printed at the foot of the first page, and the page has
// them after the text (decision 016, amendment 3): they are matched with the prints of that page by their shape, apart
// from the order of the other pictures.

// withoutFootPictures are the printed drawings without, for each picture of the page's footer, the last drawing of the
// first page that has its shape.
func withoutFootPictures(drawings Drawings, foot []ShownPicture) Drawings {
	if len(foot) == 0 {
		return drawings
	}
	kept := slices.Clone(drawings[1])
	for _, own := range foot {
		shown := picture{0, own.Left, own.Top, own.Left + own.Width, own.Top + own.Height, ""}
		for at, one := range slices.Backward(kept) {
			if sameShape(picture{1, one[0], one[1], one[2], one[3], ""}, shown) {
				kept = slices.Delete(kept, at, at+1)
				break
			}
		}
	}
	rest := maps.Clone(drawings)
	rest[1] = kept
	return rest
}
