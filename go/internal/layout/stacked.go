package layout

import (
	"fmt"
	"math"
	"unicode"
	"unicode/utf8"
)

// TeX builds a tall bar (\left| around a tall formula) from copies of an extensible delimiter's
// extension piece stacked in one column; cmex's vextendsingle reads as U+20D3, a nonspacing mark.
// MuPDF 1.28.2's structured text places each such mark zero-width at the pen of the glyph before
// the column, and check_for_fake_bold (FAKE_BOLD_MAX_DIST, a tenth of the size on each axis)
// compares each new glyph's own origin with the characters already kept: when the pen lies that
// near a later piece's origin (the bar right after "dudy", papers/0204 page 15: the pen at x 488.596,
// the column at 489.029, the last piece 0.6 pt under the baseline), that piece is dropped and the
// kept mark flagged bold. The paint trace and the page SVG keep every piece, so the layout had no
// glyph for the dropped paint and the tagged PDF could not bind it (the page's last paint, nothing
// after it to check its place). A dropped piece is given back as a copy of the run's last mark, so
// the layout keeps one glyph per piece as it does for a column MuPDF kept whole; the binder then
// checks the copy at the previous paint's pen (svgoutline combiningOrigin) like the others.

// recoverStackedMarks inserts, after each run of bold-flagged stacked marks, a copy for every piece of
// its paint column that MuPDF dropped, and numbers the page's glyphs again when it inserted any.
func recoverStackedMarks(glyphs []*Glyph, flags []int64, painted []*PaintGlyph, number int64) []*Glyph {
	if len(flags) != len(glyphs) {
		fail("Metric glyph flags differ")
	}
	result := make([]*Glyph, 0, len(glyphs))
	inserted := false
	for index := 0; index < len(glyphs); {
		end := markRunEnd(glyphs, index)
		if end == index {
			result = append(result, glyphs[index])
			index++
			continue
		}
		result = append(result, glyphs[index:end]...)
		if anyBold(flags[index:end]) {
			last := glyphs[end-1]
			for missing := len(stackedColumn(last, painted)) - (end - index); missing > 0; missing-- {
				result = append(result, copyGlyph(last))
				inserted = true
			}
		}
		index = end
	}
	if inserted {
		for position, glyph := range result {
			glyph.ID = fmt.Sprintf("p%d-g%d", number, position+1)
		}
	}
	return result
}

// markRunEnd is the end of the run of zero-width marks of one character, font, line and origin that
// starts at index; index itself when glyphs[index] is no such mark.
func markRunEnd(glyphs []*Glyph, index int) int {
	first := glyphs[index]
	if !nonspacingMark(first.Text) {
		return index
	}
	end := index
	for end < len(glyphs) && sameMark(glyphs[end], first) {
		end++
	}
	return end
}

func sameMark(glyph, first *Glyph) bool {
	return glyph.Text == first.Text && glyph.HasFont == first.HasFont && glyph.Font == first.Font &&
		glyph.Line == first.Line && withinPair(glyph.Baseline, first.Baseline) && zeroWidth(glyph)
}

func nonspacingMark(text string) bool {
	character, size := utf8.DecodeRuneInString(text)
	return size > 0 && size == len(text) && unicode.Is(unicode.Mn, character)
}

func anyBold(flags []int64) bool {
	for _, flag := range flags {
		if flag&boldFlag != 0 {
			return true
		}
	}
	return false
}

// stackedColumn is the column of paints a mark's dropped piece belongs to: the consecutive paints of
// its character and font glyph at one horizontal place around the paints whose own origins lie
// within check_for_fake_bold's distance of the mark's origin. Nil when no paint lies that near, or
// the near paints are not in one column.
func stackedColumn(mark *Glyph, painted []*PaintGlyph) []*PaintGlyph {
	reach := fakeBoldDistance * mark.Size
	near := []int{}
	for index, paint := range painted {
		if sameCharacter(paint, mark) && nearOrigin(paint.Baseline, mark.Baseline, reach) {
			near = append(near, index)
		}
	}
	if len(near) == 0 {
		return nil
	}
	first, last := near[0], near[0]
	for first > 0 && sameColumn(painted[first-1], painted[near[0]]) {
		first--
	}
	for last+1 < len(painted) && sameColumn(painted[last+1], painted[near[0]]) {
		last++
	}
	if near[len(near)-1] > last {
		return nil
	}
	return painted[first : last+1]
}

// fakeBoldDistance is MuPDF's FAKE_BOLD_MAX_DIST, a fraction of the glyph's size.
const fakeBoldDistance = 0.1

func sameCharacter(paint *PaintGlyph, mark *Glyph) bool {
	return paint.Text == mark.Text && paintFont(paint.Font) == mark.Font
}

func sameColumn(paint, other *PaintGlyph) bool {
	return paint.Font == other.Font && paint.Glyph == other.Glyph &&
		paint.Text == other.Text && withinSlice(paint.Baseline[:1], other.Baseline[:1])
}

// nearOrigin: each axis less than reach apart, as check_for_fake_bold compares.
func nearOrigin(origin, other [2]float64, reach float64) bool {
	for axis := range 2 {
		if !(math.Abs(origin[axis]-other[axis]) < reach) {
			return false
		}
	}
	return true
}

func copyGlyph(record *Glyph) *Glyph {
	copied := *record
	return &copied
}
