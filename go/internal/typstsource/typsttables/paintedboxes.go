package typsttables

import (
	"math"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// The coloured boxes a table's rows paint beside colortbl's cell colours: a \colorbox or \fcolorbox around words of a cell,
// soul's \hl, a coloured bar, and the cell colours of tabularray, which paints a rule as large as the cell. The grid
// records them as rules inside a row; drawn as rules of the table they stood beside their text, over that of the row above.

const (
	// blackPaint is the colour of a rule recorded without one.
	blackPaint = "#000000"
	// boxSlackSP is how far apart edges that meet may be recorded (half a point).
	boxSlackSP = 32_768.0
	// thinRuleSP is the largest thickness of a line of a frame (2 pt, tablemodel.AreaFillRule's least area).
	thinRuleSP = 131_072.0
	// rowShare is the least part of its row's height a cell's colour fills.
	rowShare = 0.9
	// lineShare is how far apart, as a share of the type size, the baselines of one line stand at most: indexes and exponents.
	lineShare = 0.8
)

// nativeBox is a rectangle on the page, in scaled points from its upper left corner.
type nativeBox struct{ left, top, right, bottom float64 }

func (box nativeBox) holds(x, y float64) bool {
	return x >= box.left && x <= box.right && y >= box.top && y <= box.bottom
}

// paintedBox is a coloured box of a cell and the part of the cell's glyphs that stands on it.
type paintedBox struct {
	nativeBox
	color     string // "" for a frame alone
	baseline  float64
	deep      bool    // the area was recorded with a depth: its baseline is known
	line      float64 // the thickness of the frame around it, 0 for none
	lineColor string
	leader    bool
	// before, on and after are the characters of the cell's glyphs before the box, on it and after it.
	before, on, after string
	// padLeft and padRight are the space between the box's edges and the glyphs on it; a bar's padLeft that to the glyph before it.
	padLeft, padRight float64
	fills             bool // it is the colour of the whole cell
	placed            bool // its glyphs are one run of the cell's, on one line
}

// tablePaint is what a grid's rows paint beside its rules.
type tablePaint struct {
	boxes map[int64][]paintedBox // by source cell
	rules map[[2]int]bool        // the native rules (fragment, rule) that are boxes or their frames
	stray int                    // boxes of no cell
	lost  []string               // the cells that a box is left out of
}

// paintOf reads the boxes of a grid's native record. A cell printed again on a later page keeps those of the first.
func paintOf(extra map[string]any) *tablePaint {
	paint := &tablePaint{boxes: map[int64][]paintedBox{}, rules: map[[2]int]bool{}}
	fragments, _ := extra["native_fragments"].([]any)
	printed := map[int64]int{}
	for index, raw := range fragments {
		fragment, _ := raw.(map[string]any)
		boxes := paint.fragmentBoxes(index, fragment)
		if len(boxes) == 0 {
			continue
		}
		glyphs := fragmentGlyphs(fragment)
		cells := nativeCells(fragment)
		for _, box := range boxes {
			cell, ok := box.owner(glyphs, cells)
			if !ok {
				paint.stray++
				continue
			}
			if first, seen := printed[cell]; seen && first != index {
				continue
			}
			printed[cell] = index
			box.placeAmong(glyphs[cell])
			box.fills = box.line == 0 && covers(box.nativeBox, cells, cell)
			paint.boxes[cell] = append(paint.boxes[cell], box)
		}
	}
	return paint
}

// fragmentBoxes are the boxes a fragment's rows paint, each with its frame, in paint order.
func (paint *tablePaint) fragmentBoxes(index int, fragment map[string]any) []paintedBox {
	rules, _ := fragment["rules"].([]any)
	boxes := []paintedBox{}
	for at, raw := range rules {
		fields, _ := raw.(map[string]any)
		box, ok := areaBox(fields)
		if !ok {
			continue
		}
		paint.rules[[2]int{index, at}] = true
		if last := len(boxes) - 1; last >= 0 && boxes[last].continues(box) {
			boxes[last].right = max(boxes[last].right, box.right)
			continue
		}
		boxes = append(boxes, box)
	}
	for at := range boxes {
		paint.take(index, rules, boxes[at].frame(rules))
	}
	return append(boxes, paint.bareFrames(index, rules, boxes)...)
}

// bareFrames are the boxes of \fbox: four lines of a cell around no coloured area. Two boxes side by side, those of a Young
// tableau, print the line between them twice, at one place (papers2/0344): it makes one box to its right and one to its left.
// known are the coloured boxes, whose frames make no box again.
func (paint *tablePaint) bareFrames(index int, rules []any, known []paintedBox) []paintedBox {
	upright := []nativeBox{}
	for _, raw := range rules {
		fields, _ := raw.(map[string]any)
		rule := tablemodel.DecodeNativeRule(fields)
		if !rule.InRow || rule.Math || len(rule.RectSP) < 4 {
			continue
		}
		if line := ruleBox(rule); line.right-line.left <= thinRuleSP && line.bottom-line.top > thinRuleSP && !slices.Contains(upright, line) {
			upright = append(upright, line)
		}
	}
	boxes := []paintedBox{}
	for at, left := range upright {
		for _, right := range upright[at+1:] {
			if !meet(left.top, right.top) || !meet(left.bottom, right.bottom) || right.left <= left.right {
				continue
			}
			box := paintedBox{nativeBox: nativeBox{left: left.right, top: left.top, right: right.left, bottom: left.bottom}}
			if sides := box.frame(rules); sides != nil {
				paint.take(index, rules, sides)
				if !slices.ContainsFunc(known, func(other paintedBox) bool { return other.nativeBox == box.nativeBox }) {
					boxes = append(boxes, box)
				}
			}
			break
		}
	}
	return boxes
}

// take marks the sides of a frame as no lines of the table, and every line of a row that is printed over one of them.
func (paint *tablePaint) take(index int, rules []any, sides []int) {
	lines := make([]nativeBox, len(sides))
	for at, side := range sides {
		fields, _ := rules[side].(map[string]any)
		lines[at] = ruleBox(tablemodel.DecodeNativeRule(fields))
	}
	for at, raw := range rules {
		fields, _ := raw.(map[string]any)
		if rule := tablemodel.DecodeNativeRule(fields); rule.InRow && len(rule.RectSP) >= 4 && slices.Contains(lines, ruleBox(rule)) {
			paint.rules[[2]int{index, at}] = true
		}
	}
}

// areaBox reads a rule inside a row that paints an area and is no colortbl cell colour.
func areaBox(fields map[string]any) (paintedBox, bool) {
	rule := tablemodel.DecodeNativeRule(fields)
	area, err := tablemodel.AreaFillRule(rule)
	if err != nil || !area || rule.Math {
		return paintedBox{}, false
	}
	if fill, err := tablemodel.CellFillRule(rule); err != nil || fill {
		return paintedBox{}, false
	}
	box := paintedBox{nativeBox: ruleBox(rule), color: rule.Color, leader: rule.NativeLeader}
	if box.color == "" {
		box.color = blackPaint
	}
	box.baseline = box.bottom
	if depth := spNumber(rule.Depth); depth > 0 {
		box.baseline -= depth
		box.deep = true
	}
	return box, true
}

func ruleBox(rule *tablemodel.NativeRule) nativeBox {
	left, top := spNumber(rule.RectSP[0]), spNumber(rule.RectSP[1])
	return nativeBox{left: left, top: top, right: left + spNumber(rule.RectSP[2]), bottom: top + spNumber(rule.RectSP[3])}
}

// continues reports whether next goes on where a \hl's box ends: soul paints each syllable and space by itself.
func (box *paintedBox) continues(next paintedBox) bool {
	return box.leader && next.leader && box.color == next.color && meet(box.top, next.top) && meet(box.bottom, next.bottom) &&
		next.left >= box.left && next.left <= box.right+boxSlackSP
}

func meet(a, b float64) bool { return math.Abs(a-b) <= boxSlackSP }

// frame takes the four lines \fcolorbox draws around the box into it and is their indexes among the rules.
func (box *paintedBox) frame(rules []any) []int {
	sides := make([]int, 4) // left, top, right, bottom
	outer := box.nativeBox
	for at, raw := range rules {
		fields, _ := raw.(map[string]any)
		rule := tablemodel.DecodeNativeRule(fields)
		if !rule.InRow || rule.Math || len(rule.RectSP) < 4 {
			continue
		}
		line := ruleBox(rule)
		side := box.side(line)
		if side < 0 {
			continue
		}
		sides[side] = at + 1
		outer = nativeBox{min(outer.left, line.left), min(outer.top, line.top), max(outer.right, line.right), max(outer.bottom, line.bottom)}
		box.lineColor = rule.Color
	}
	if slices.Contains(sides, 0) {
		return nil
	}
	box.line = box.left - outer.left
	box.nativeBox = outer
	for at := range sides {
		sides[at]--
	}
	return sides
}

// side is the side of the box (0 left, 1 top, 2 right, 3 bottom) a thin line stands along, -1 for none.
func (box *paintedBox) side(line nativeBox) int {
	upright := line.right-line.left <= thinRuleSP && line.top <= box.top+boxSlackSP && line.bottom >= box.bottom-boxSlackSP
	level := line.bottom-line.top <= thinRuleSP && line.left <= box.left+boxSlackSP && line.right >= box.right-boxSlackSP
	switch {
	case upright && line.left < box.left && meet(line.right, box.left):
		return 0
	case level && line.top < box.top && meet(line.bottom, box.top):
		return 1
	case upright && line.right > box.right && meet(line.left, box.right):
		return 2
	case level && line.bottom > box.bottom && meet(line.top, box.bottom):
		return 3
	}
	return -1
}

// cellGlyph is a glyph of a cell, on its baseline. A turned one is recorded where it would stand if it were level.
type cellGlyph struct {
	text              string
	x, y, width, size float64
	turned            bool
}

// fragmentGlyphs are a fragment's glyphs by cell, in the order they are printed.
func fragmentGlyphs(fragment map[string]any) map[int64][]cellGlyph {
	cells := map[int64][]cellGlyph{}
	list, _ := fragment["glyphs"].([]any)
	for _, raw := range list {
		fields, _ := raw.(map[string]any)
		at, _ := fields["baseline_sp"].([]any)
		if fields["cell"] == nil || len(at) < 2 {
			continue
		}
		glyph := cellGlyph{x: spNumber(at[0]), y: spNumber(at[1]), width: spNumber(fields["width_sp"]), size: spNumber(fields["size_sp"]),
			turned: fields["transform"] != nil}
		glyph.text, _ = fields["text"].(string)
		id := int64(rubynum.Float(fields["cell"]))
		cells[id] = append(cells[id], glyph)
	}
	return cells
}

func spNumber(value any) float64 {
	if value == nil {
		return 0
	}
	return rubynum.Float(value)
}

// nativeCells are the places of a fragment's cells, in their rows.
func nativeCells(fragment map[string]any) map[int64]nativeBox {
	cells := map[int64]nativeBox{}
	rows, _ := fragment["rows"].([]any)
	for _, raw := range rows {
		row, _ := raw.(map[string]any)
		origin, _ := row["origin_sp"].([]any)
		list, _ := row["cells"].([]any)
		if len(origin) < 2 {
			continue
		}
		x, y := spNumber(origin[0]), spNumber(origin[1])
		for _, item := range list {
			cell, _ := item.(map[string]any)
			if cell["cell"] == nil {
				continue
			}
			left := x + spNumber(cell["left"])
			cells[int64(rubynum.Float(cell["cell"]))] = nativeBox{left: left, top: y, right: left + spNumber(cell["width"]),
				bottom: y + spNumber(row["height"]) + spNumber(row["depth"])}
		}
	}
	return cells
}

// owner is the cell the box belongs to: that of the glyphs on it, for an empty box the one it stands in.
func (box *paintedBox) owner(glyphs map[int64][]cellGlyph, cells map[int64]nativeBox) (int64, bool) {
	found := []int64{}
	for id, list := range glyphs {
		cell, known := cells[id]
		if slices.ContainsFunc(list, func(glyph cellGlyph) bool {
			return box.under(glyph) && (!glyph.turned || !known || box.startsIn(cell))
		}) {
			found = append(found, id)
		}
	}
	if len(found) == 0 {
		for id, cell := range cells {
			if cell.holds((box.left+box.right)/2, (box.top+box.bottom)/2) {
				found = append(found, id)
			}
		}
	}
	if len(found) != 1 {
		return 0, false
	}
	return found[0], true
}

// under reports whether the box is painted under a glyph.
func (box *paintedBox) under(glyph cellGlyph) bool {
	return box.holds(glyph.x+float64(glyph.width/2), glyph.y)
}

// startsIn reports whether the box begins in the cell. A turned text recorded as level reaches over the cells after its own, and
// is on no box of theirs.
func (box *paintedBox) startsIn(cell nativeBox) bool {
	return box.left >= cell.left-boxSlackSP && box.left < cell.right-boxSlackSP
}

// covers reports whether the box is as large as the cell.
func covers(box nativeBox, cells map[int64]nativeBox, id int64) bool {
	cell, ok := cells[id]
	return ok && box.left <= cell.left+boxSlackSP && box.right >= cell.right-boxSlackSP && box.bottom-box.top >= rowShare*(cell.bottom-cell.top)
}

// placeAmong records which of the cell's glyphs stand on the box: one run of them on one line, else it has no place.
func (box *paintedBox) placeAmong(glyphs []cellGlyph) {
	first, last := -1, -1
	upper, lower, size := math.Inf(1), math.Inf(-1), 0.0
	for at, glyph := range glyphs {
		if !box.under(glyph) {
			continue
		}
		if first < 0 {
			first, last = at, at
		}
		upper, lower, size = min(upper, glyph.y), max(lower, glyph.y), max(size, glyph.size)
		if at > last+1 || lower-upper > lineShare*size {
			return
		}
		last = at
	}
	if first < 0 { // a bar: after the glyphs to its left
		first = 0
		for first < len(glyphs) && glyphs[first].x < box.left {
			first++
		}
		last = first - 1
		if last >= 0 {
			box.padLeft = max(box.left-glyphs[last].x-glyphs[last].width, 0)
		}
	} else {
		box.on = glyphText(glyphs[first : last+1])
		box.padLeft = max(glyphs[first].x-box.left, 0)
		box.padRight = max(box.right-glyphs[last].x-glyphs[last].width, 0)
	}
	if box.color == "" || box.on != "" && !box.deep { // its lines, or an area that is all height, record no baseline
		box.baseline = lower
		if box.on == "" {
			box.baseline = box.bottom
		}
	}
	box.before, box.after, box.placed = glyphText(glyphs[:first]), glyphText(glyphs[last+1:]), true
}

func glyphText(glyphs []cellGlyph) string {
	all := strings.Builder{}
	for _, glyph := range glyphs {
		all.WriteString(glyph.text)
	}
	return all.String()
}

// boxesOf are the boxes of a cell.
func (paint *tablePaint) boxesOf(cell *paperdoc.Cell) []paintedBox {
	if paint == nil || cell == nil || cell.Extra["source_cell"] == nil {
		return nil
	}
	return paint.boxes[int64(rubynum.Float(cell.Extra["source_cell"]))]
}
