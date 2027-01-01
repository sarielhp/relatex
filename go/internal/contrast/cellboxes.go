package contrast

import (
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// boxedKinds are the spans of a cell whose place the grid's glyphs tell: a picture, a rule or a nested table has none there.
var boxedKinds = []string{"text", "math"}

// minimumBoxSP is the smallest width and height of a painted area (2 pt, tablemodel.AreaFillRule).
const minimumBoxSP = 131_072

// cellBox is a coloured box painted in a table row (\colorbox), its edges in scaled points.
type cellBox struct {
	color                    string
	left, top, right, bottom float64
}

// CellBoxesOf is, by cell id, the colour of the box a cell with a fill of its own (CellFillOf) has its whole content on, as
// \cellcolor{blue}\colorbox{yellow}{..}: every glyph the PDF prints of the cell lies on a box of that one colour, the last one
// painted there. The table paints such a box as an area of its row, not as a rule of the cell's content (BehindSpans), and
// the content is on the box, not on the cell's fill. Content partly on a box is on the cell's fill still.
func CellBoxesOf(grid *paperdoc.Grid) map[string]string {
	boxes := map[string]string{}
	if !grid.Rich() {
		return boxes
	}
	fragments, _ := grid.Extra["native_fragments"].([]any)
	for _, cell := range grid.Cells {
		if cell == nil || cell.ID == nil || CellFillOf(cell) == "" || slices.ContainsFunc(cell.Content, unplaced) {
			continue
		}
		if color := boxBehind(cell.Extra["source_cell"], fragments); color != "" {
			boxes[*cell.ID] = color
		}
	}
	return boxes
}

func unplaced(span *paperdoc.Span) bool {
	return span == nil || !slices.Contains(boxedKinds, span.Type)
}

// boxBehind is the one colour of the boxes behind all glyphs of a native cell, "" when a glyph is on none or on another.
func boxBehind(cell any, fragments []any) string {
	color := ""
	for _, value := range fragments {
		fragment, _ := value.(map[string]any)
		boxes := rowBoxes(fragment)
		glyphs, _ := fragment["glyphs"].([]any)
		for _, entry := range glyphs {
			glyph, _ := entry.(map[string]any)
			if cell == nil || glyph["cell"] != cell {
				continue
			}
			on := boxUnder(glyph, boxes)
			if on == "" || color != "" && on != color {
				return ""
			}
			color = on
		}
	}
	return color
}

// rowBoxes are the coloured areas a table's rows paint, in paint order, less colortbl's fills, which are leaders.
func rowBoxes(fragment map[string]any) []cellBox {
	boxes := []cellBox{}
	rules, _ := fragment["rules"].([]any)
	for _, value := range rules {
		rule, _ := value.(map[string]any)
		color, _ := rule["color"].(string)
		rect, _ := rule["rect_sp"].([]any)
		if _, valid := Parse(color); !valid || rule["in_row"] != true || rule["native_leader"] == true || rule["math"] == true || len(rect) < 4 {
			continue
		}
		left, top, width, height := floatValue(rect[0]), floatValue(rect[1]), floatValue(rect[2]), floatValue(rect[3])
		if width > minimumBoxSP && height > minimumBoxSP {
			boxes = append(boxes, cellBox{color: color, left: left, top: top, right: left + width, bottom: top + height})
		}
	}
	return boxes
}

// boxUnder is the colour of the last box painted under a glyph's baseline, from its start to its end; "" for none.
func boxUnder(glyph map[string]any, boxes []cellBox) string {
	at, _ := glyph["baseline_sp"].([]any)
	if len(at) < 2 {
		return ""
	}
	x, y := floatValue(at[0]), floatValue(at[1])
	end := x + floatValue(glyph["width_sp"])
	for _, box := range slices.Backward(boxes) {
		if x >= box.left && end <= box.right && y >= box.top && y <= box.bottom {
			return box.color
		}
	}
	return ""
}
