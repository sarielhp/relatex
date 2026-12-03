package layout

import (
	"strconv"

	"github.com/sarielhp/relatex/internal/nativetrace"
)

// MuPDF's structured text drops a character that repeats the one before it at the same origin,
// taking it for an overstruck (fake bold) copy, and marks the kept one bold. A ligature whose
// ToUnicode spells several letters gives its last letter a zero-width continuation at the pen
// after the ligature; when the next glyph is that same letter (the "fi" ligature and "i" of
// "Rafii", papers4/1123), MuPDF drops the real glyph as an overstrike of the continuation and
// fills the gap its advance leaves with a synthetic space. The paint trace still has the glyph,
// and the page SVG its outline. Such a synthetic space is the dropped glyph: it takes the
// glyph's text when it is exactly that glyph's advance box after a bold continuation of the same
// letter in the same font, and the paint trace has that glyph there; any other synthetic space
// stays a space.

// Structured-text character flags (MuPDF's FZ_STEXT_*).
const (
	syntheticFlag = 4
	boldFlag      = 8
)

// charFlags are a page's structured-text characters' flags, in glyphsFor's order.
func charFlags(page *nativetrace.Node) []int64 {
	flags := []int64{}
	for _, line := range page.Descendants("line") {
		for _, char := range line.Descendants("char") {
			value, _ := char.Attr("flags")
			number, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				number = 0
			}
			flags = append(flags, number)
		}
	}
	return flags
}

// recoverOverstruck gives each synthetic space that stands for a dropped overstruck glyph that
// glyph's text.
func recoverOverstruck(glyphs []*Glyph, flags []int64, painted []*PaintGlyph) {
	if len(flags) != len(glyphs) {
		fail("Metric glyph flags differ")
	}
	for index := 1; index < len(glyphs); index++ {
		glyph, before := glyphs[index], glyphs[index-1]
		if flags[index]&syntheticFlag == 0 || flags[index-1]&boldFlag == 0 || glyph.Text != " " ||
			glyph.Line != before.Line || glyph.HasFont != before.HasFont || glyph.Font != before.Font || !zeroWidth(before) {
			continue
		}
		if paint := droppedPaint(glyph, before.Text, painted); paint != nil {
			glyph.Text = paint.Text
		}
	}
}

// zeroWidth: a record whose quad has no width, as a continuation's has.
func zeroWidth(record *Glyph) bool {
	q := record.MetricQuad
	return withinSlice(q[0:2], q[2:4]) && withinSlice(q[4:6], q[6:8])
}

// droppedPaint is the one paint of text in the space's font at its origin whose horizontal
// advance ends where the space's box does, or nil.
func droppedPaint(space *Glyph, text string, painted []*PaintGlyph) *PaintGlyph {
	quad := space.MetricQuad
	var found *PaintGlyph
	for _, paint := range painted {
		if paint.Text != text || paintFont(paint.Font) != space.Font ||
			!withinPair(paint.Baseline, space.Baseline) {
			continue
		}
		endX := paint.Baseline[0] + paint.Advance[0]
		if !withinSlice([]float64{paint.Advance[1], quad[2], quad[6]}, []float64{0.0, endX, endX}) {
			continue
		}
		if found != nil {
			return nil
		}
		found = paint
	}
	return found
}
