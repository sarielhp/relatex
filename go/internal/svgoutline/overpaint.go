package svgoutline

import (
	"math"
	"slices"
	"strconv"
)

// Overpaints are copies of one glyph at one placement that repaint.go's identical repaints do not
// cover; the structured text keeps one character for them all (plot markers set in ZapfDingbats in
// a figure, slides/0011):
//
//   - A glyph shown with text render mode 2 (fill, then stroke) is painted twice: MuPDF's paint
//     trace records a fill_text and then a stroke_text, its page SVG a filled use and then an
//     unfilled, stroked use of the same outline. The glyph binds to the fill; the stroke is its
//     companion, admitted only when it adds no more than the overprint tolerance of ink around the
//     measured outline (half its line width at most overprint).
//   - Two plot series marking one point paint the same glyph twice, in two colors. A copy is
//     hidden under a later opaque copy of the same shape (outline, stroke geometry, whether it fills
//     and strokes), whatever their colors: the glyph binds to the topmost copy, the one that shows,
//     and the earlier copies add no ink. A later copy in another color than the bound one is not
//     hidden: it is ink the binding does not show (verifyCoverage).

// strokeCompanion is the half line width (points) of a use that strokes its outline without filling
// it, plainly opaque, or -1.
func strokeCompanion(use *element, matrix [6]float64) float64 {
	stroke, stroked := use.attrs["stroke"]
	if use.attrs["fill"] != "none" || !stroked || stroke == "none" || signature(use) == "" {
		return -1
	}
	width := 1.0
	if text, ok := use.attrs["stroke-width"]; ok {
		value, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
			return -1
		}
		width = value
	}
	return width * math.Sqrt(math.Abs(float64(matrix[0]*matrix[3])-float64(matrix[1]*matrix[2]))) / 2
}

// A glyph shown in text render mode 1 (stroked, not filled: R's plot symbols, ZapfDingbats "l", set
// as outlines) is one stroke_text record in the paint trace and one use that strokes its outline
// without filling it in the page SVG. It binds to that use when the use is the only stroke-only
// one at its placement and its line adds no more than the overprint tolerance of ink around the
// measured outline, as a stroke companion does (strokedUse); a wider line is ink the outline does
// not measure.
func (b *binder) bindStroked(paint *Paint, id string, matches []Use) *OutlineBinding {
	stroked := []Use{}
	for _, entry := range matches {
		if entry.Use >= 0 && int(entry.Use) < len(b.svg.strokes) && b.svg.strokes[entry.Use] >= 0 {
			stroked = append(stroked, entry)
		}
	}
	strokeWidths(paint, paint)
	if len(stroked) > 1 && b.repeatedUses(stroked, paint) {
		stroked = stroked[:1] // the same symbol plotted again at one point
	}
	if len(stroked) != 1 || b.svg.strokeInk(int(stroked[0].Use), paint) > overprint {
		fail("Native glyph has no SVG outline placement: %s (%d matches)", id, len(stroked))
	}
	return bindingFromUse(stroked[0], paint)
}

// strokedUse: entry is a stroke companion that adds at most the overprint tolerance of ink, and the
// filled use it strokes (filledUse) is other, other painted again, or a copy other hides. paint is
// the paint bound to other, or nil: when entry strokes other itself, its ink is strokeInk's.
func (o *Outlines) strokedUse(entry, other Use, paint *Paint) bool {
	stroke := int(entry.Use)
	filled, ok := o.filledUse(stroke)
	if !ok {
		return false
	}
	if filled.Use == other.Use {
		return o.strokeInk(stroke, paint) <= overprint
	}
	return o.strokes[stroke] <= overprint && (o.repaintedUse(filled, other) || o.hiddenUse(filled, other))
}

// strokeInk is the half line width (points) of the stroke companion at stroke. MuPDF 1.28.2's SVG
// device writes a stroked glyph's stroke-width as the line width in the user space of the text,
// left untransformed by the page CTM: a glyph of a figure scaled to 0.08 stroked with line width
// 2.16 is drawn 2.16 pt wide in the SVG, 0.18 pt in the PDF (papers/0073, papers4/0976). When paint,
// the fill's paint, carries the line width of its stroke in the paint trace (stroke_line_width) and
// the SVG's width is that line width, the ink is the trace's width transformed by the CTM
// (stroke_device_width); otherwise it is the SVG's width.
func (o *Outlines) strokeInk(stroke int, paint *Paint) float64 {
	drawn := o.strokes[stroke]
	if paint == nil || !paint.HasStrokeWidths || !(paint.StrokeLineWidth > 0) ||
		!(paint.StrokeDeviceWidth >= 0) || math.IsInf(paint.StrokeDeviceWidth, 0) ||
		math.Abs(2*drawn-paint.StrokeLineWidth) > 1e-4*paint.StrokeLineWidth {
		return drawn
	}
	return paint.StrokeDeviceWidth / 2
}

// filledUse is the filled use whose stroke companion the use at stroke is (filledUses), or false.
func (o *Outlines) filledUse(stroke int) (Use, bool) {
	if stroke < 0 || stroke >= len(o.filled) || o.filled[stroke] < 0 {
		return Use{}, false
	}
	return o.TypedUses[o.filled[stroke]], true
}

// filledUses is, by use index, the filled use a stroke companion strokes, or -1: the nearest earlier
// filled use of its outline at its placement whose run the stroke's run repeats (mirroredRun).
func (o *Outlines) filledUses() []int {
	result := make([]int, len(o.TypedUses))
	fills := map[string][]int{}
	for stroke, entry := range o.TypedUses {
		result[stroke] = -1
		if o.strokes[stroke] < 0 {
			fills[entry.Path] = append(fills[entry.Path], stroke)
			continue
		}
		for _, fill := range slices.Backward(fills[entry.Path]) {
			if o.companion(fill, stroke) && mirroredRun(fill, stroke-fill, func(at int) bool { return o.companion(at, at+stroke-fill) }) {
				result[stroke] = fill
				break
			}
		}
	}
	return result
}

// companion: the use at stroke strokes the outline the use at fill fills, at its placement; how much
// ink the stroke adds is strokedUse's question.
func (o *Outlines) companion(fill, stroke int) bool {
	if fill < 0 || stroke >= len(o.strokes) || o.strokes[fill] >= 0 || o.strokes[stroke] < 0 {
		return false
	}
	entry, filled := o.TypedUses[stroke], o.TypedUses[fill]
	return entry.Path == filled.Path && closeMatrix(entry.Matrix, filled.Matrix)
}

// inklessUse: the use itself is fully transparent (fill-opacity 0) and strokes nothing, so it adds no
// ink wherever it lies: the hidden copy of a figure's labels that some plotting tools draw over the
// visible ones (1912.02959, p6).
func inklessUse(use *element) bool {
	if use.attrs["fill-opacity"] != "0" {
		return false
	}
	for node := use; node != nil; node = node.parent {
		if value, present := node.attrs["stroke"]; present {
			return value == "none"
		}
	}
	return true
}

// visibleUses are the matches that add ink: when some match is inkless and another is not, the
// inkless ones are copies that show nothing. Without such a mix the matches stay as they are.
func (o *Outlines) visibleUses(matches []Use) []Use {
	visible := []Use{}
	for _, entry := range matches {
		if entry.Use < 0 || int(entry.Use) >= len(o.inkless) || !o.inkless[entry.Use] {
			visible = append(visible, entry)
		}
	}
	if len(visible) == 0 {
		return matches
	}
	return visible
}

// inklessCopy: entry paints nothing and sits where the bound use does.
func (o *Outlines) inklessCopy(entry, other Use) bool {
	return entry.Use >= 0 && int(entry.Use) < len(o.inkless) && o.inkless[entry.Use] &&
		entry.Path == other.Path && closeMatrix(entry.Matrix, other.Matrix)
}

// A stack of copies drawn a little apart (three plot stars 0.0005 pt apart, 0.001 pt end to end) is
// hidden as a chain: each copy lies under the next within the tolerance (hiddenChain).
func (o *Outlines) hiddenUse(entry, other Use) bool {
	return o.hiddenStep(entry, other) || o.hiddenChain(entry, other)
}

// chainReach is how many uses apart the ends of a chain of hidden copies may lie in the page SVG.
const chainReach = 64

// hiddenChain: the uses between entry and other, in paint order, lead from one to the other, each
// hidden under the next.
func (o *Outlines) hiddenChain(entry, other Use) bool {
	left, right := int(entry.Use), int(other.Use)
	if left < 0 || left >= right || right-left > chainReach || right >= len(o.TypedUses) {
		return false
	}
	current := entry
	for index := left + 1; index <= right; index++ {
		next := o.TypedUses[index]
		if o.hiddenStep(current, next) {
			if index == right {
				return true
			}
			current = next
		}
	}
	return false
}

func (o *Outlines) hiddenStep(entry, other Use) bool {
	left, right := entry.Use, other.Use
	if left < 0 || left >= right || int(right) >= len(o.shapes) {
		return false
	}
	return o.shapes[left] != "" && o.shapes[left] == o.shapes[right] && entry.Path == other.Path &&
		closeMatrix(entry.Matrix, other.Matrix)
}

// topCopy is the use a glyph painted several times binds to: the last filled match, when every
// other match is hidden under it or is the stroke companion of a copy; false otherwise. paint is the
// paint the glyph binds.
func (o *Outlines) topCopy(matches []Use, paint *Paint) (Use, bool) {
	var top Use
	found := false
	for _, entry := range matches {
		if entry.Use >= 0 && int(entry.Use) < len(o.strokes) && o.strokes[entry.Use] < 0 {
			top = entry
			found = true
		}
	}
	if !found {
		return Use{}, false
	}
	for _, entry := range matches {
		if entry.Use != top.Use && !o.hiddenUse(entry, top) && !o.strokedUse(entry, top, paint) {
			return Use{}, false
		}
	}
	return top, true
}

// strokeWidths gives the fill the line width of its stroke from the paint trace, as the layout reads
// it (line_width, and device_line_width through the CTM), for strokeInk.
func strokeWidths(fill, stroke *Paint) {
	if stroke.HasLineWidth {
		fill.StrokeLineWidth = stroke.LineWidth
		fill.StrokeDeviceWidth = stroke.DeviceLineWidth
		fill.HasStrokeWidths = true
		if fill.raw != nil {
			fill.raw["stroke_line_width"] = stroke.LineWidth
			fill.raw["stroke_device_width"] = stroke.DeviceLineWidth
		}
	}
}

// strokedFill: the paints are one glyph filled, once or more often, and stroked at one placement, each
// stroke in the stroke run that repeats the run of the fill before it (mirroredRun): a glyph shown in
// text render mode 2, alone or after the same glyph shown filled (a checkmark set as fill, then as fill
// and stroke: three paints, papers6/1469). The first stroke gives the first fill its line width.
func (b *binder) strokedFill(matches []*Paint) bool {
	first := -1
	for index, entry := range matches {
		if !samePaint(entry, matches[0]) {
			return false
		}
		switch entry.Operation {
		case "fill_text":
		case "stroke_text":
			if index == 0 || matches[index-1].Operation != "fill_text" || !b.strokesFill(matches[index-1].Index, entry.Index) {
				return false
			}
			if first < 0 {
				first = index
			}
		default:
			return false
		}
	}
	if first < 0 {
		return false
	}
	strokeWidths(matches[0], matches[first])
	return true
}

// strokesFill: the paint at stroke is the stroke of the fill at fill, in text render mode 2.
func (b *binder) strokesFill(fill, stroke int64) bool {
	distance := stroke - fill
	return distance > 0 && mirroredRun(int(fill), int(distance), func(at int) bool {
		filled, stroked := b.byIndex[int64(at)], b.byIndex[int64(at)+distance]
		return filled != nil && stroked != nil && filled.Operation == "fill_text" && stroked.Operation == "stroke_text" &&
			samePaint(stroked, filled)
	})
}

// mirroredRun: a run of distance items holding at is followed by its copy, in the same order, so
// that at's copy is distance items after it; pairs(item) is whether the item distance after item
// copies it. A glyph run shown in text render mode 2 is so (papers/0073, papers5/1289): MuPDF's
// paint trace records the run's fill_text and then its stroke_text, its page SVG the run's filled
// uses and then its stroked ones, so a glyph's stroke is the run's length after its fill.
func mirroredRun(at, distance int, pairs func(int) bool) bool {
	before, after := 0, 0
	for before < distance-1 && pairs(at-1-before) {
		before++
	}
	for after < distance && pairs(at+after) {
		after++
	}
	return before+after >= distance
}

// samePaint: equal font, glyph and text at one placement; the font may be another subset of one
// font (repaint.go).
func samePaint(entry, first *Paint) bool {
	if paintFont(entry.Font) != paintFont(first.Font) {
		return false
	}
	if entry.Glyph != first.Glyph || requirePaintText(entry) != requirePaintText(first) {
		return false
	}
	return closeMatrix(entry.Matrix, first.Matrix) &&
		closePair(entry.Baseline, first.Baseline) &&
		closePair(entry.Advance, first.Advance)
}
