package pdfpaint

import (
	"math"
	"slices"
)

// The marks of a page: the strokes, patterns and large glyphs in another colour than the paper's, as boxes. A faint glyph over one may be
// seen, whatever the last fill under it says (and so may one over a coloured band under a
// white shape that only its box covers), so the ink is one with an unread ground (TextPaintProof.UnreadGrounds).

// largeGlyph is the size, in bp, from which a glyph is a mark for every sign over it; a smaller one is a mark for the signs it is
// largerBy times as large as (a white digit on a filled circle). A letter of the sign's own size is no ground for it.
const (
	largeGlyph = 20
	largerBy   = 1.25
)

// paintedMark is the box of a mark; size is the font size of a glyph, 0 for a stroke or a pattern.
type paintedMark struct {
	box  [4]float64
	size float64
}

// strokes adds the boxes of a stroked path: one for each segment, as wide as the line.
func (r *backdropReader) strokes(path *pathReader) {
	scale := math.Sqrt(math.Abs(float64(path.matrix[0]*path.matrix[3]) - float64(path.matrix[1]*path.matrix[2])))
	half := float64(float64(path.width*scale) / 2)
	for _, segment := range path.segments {
		box := placedBox(path.matrix, segment)
		r.mark([4]float64{box[0] - half, box[1] - half, box[2] + half, box[3] + half}, 0, path.color)
	}
}

// mark notes a box painted in a colour; "" is a paint of unknown colour.
func (r *backdropReader) mark(box [4]float64, size float64, color string) {
	if color != paperWhite {
		r.marks = append(r.marks, paintedMark{box: r.clipped(box), size: size})
	}
}

// markGlyph notes a glyph: from its origin to its advance, an em up and a quarter down.
func (r *backdropReader) markGlyph(matrix, trm []float64, x, y, advance float64, color string) {
	corners := [][2]float64{}
	for _, corner := range [][2]float64{{0, -0.25}, {advance, -0.25}, {0, 1}, {advance, 1}} {
		corners = append(corners, [2]float64{x + float64(trm[0]*corner[0]) + float64(trm[2]*corner[1]), y + float64(trm[1]*corner[0]) + float64(trm[3]*corner[1])})
	}
	r.mark(placedBox(matrix, corners), glyphSize(matrix, trm), color)
}

// glyphSize is the font size, in bp, of a glyph set through both matrices.
func glyphSize(matrix, trm []float64) float64 {
	return math.Sqrt(math.Abs(float64(matrix[0]*matrix[3])-float64(matrix[1]*matrix[2])) * math.Abs(float64(trm[0]*trm[3])-float64(trm[1]*trm[2])))
}

// marked: a sign of a size stands over a mark.
func (r *backdropReader) marked(point [2]float64, size float64) bool {
	return slices.ContainsFunc(r.marks, func(mark paintedMark) bool {
		ground := mark.size == 0 || mark.size >= largeGlyph || mark.size >= largerBy*size
		return ground && holdsPoint(mark.box, point)
	})
}

// overColor: a fill in another colour lies under a white one, whose box may be more than its shape.
func (r *backdropReader) overColor(point [2]float64) bool {
	return slices.ContainsFunc(r.fills, func(fill paintedFill) bool { return fill.color != paperWhite && holdsPoint(fill.box, point) })
}

func holdsPoint(box [4]float64, point [2]float64) bool {
	return box[0] <= point[0] && point[0] <= box[2] && box[1] <= point[1] && point[1] <= box[3]
}
