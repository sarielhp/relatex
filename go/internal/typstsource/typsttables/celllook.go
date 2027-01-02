package typsttables

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// A cell set otherwise than its column: at another alignment (\multicolumn{4}{c}{Head}) or turned (\rotatebox).

// recordedTurns is the angle, in whole degrees counterclockwise, by which the text of each native cell is turned; no
// cell that stands as most of the table does.
// Set level, turned heads print over one another: their columns are as wide as one line is high (papers5/1187).
// A table set sideways turns all its cells by one matrix; cells turned each by its own, or a single one, are turned in
// a level table, however little of its text is level (a grid of pictures with turned names, papers3/0615).
func recordedTurns(grid *paperdoc.Grid) map[int64]int {
	cells := map[int64]map[int]int{}
	all := map[int]int{}
	centres := map[int]map[string]bool{} // the matrices that turn text by each angle
	fragments, _ := grid.Extra["native_fragments"].([]any)
	for _, raw := range fragments {
		fragment, _ := raw.(map[string]any)
		glyphs, _ := fragment["glyphs"].([]any)
		for _, item := range glyphs {
			glyph, _ := item.(map[string]any)
			if glyph["cell"] == nil {
				continue // the text of a column template (@{=}) is of no cell
			}
			id := int64(rubynum.Float(glyph["cell"]))
			angle, matrix := glyphTurn(glyph["transform"])
			if cells[id] == nil {
				cells[id] = map[int]int{}
			}
			cells[id][angle]++
			all[angle]++
			if centres[angle] == nil {
				centres[angle] = map[string]bool{}
			}
			centres[angle][matrix] = true
		}
	}
	table := commonest(all)
	alike := 0 // the cells turned as most of the text is
	for _, angles := range cells {
		if commonest(angles) == table {
			alike++
		}
	}
	if len(centres[table]) > 1 || alike < 2 {
		table = 0
	}
	turns := map[int64]int{}
	for id, angles := range cells {
		if turn := commonest(angles); turn != table {
			turns[id] = turn
		}
	}
	return turns
}

// glyphTurn is the angle, in whole degrees from -179 to 180, of the innermost turn a glyph's record holds: its
// transforms are PDF matrices from the page inwards, and the outer ones turn the table (a table set sideways). matrix
// is that turn as recorded, "" for level text.
func glyphTurn(transforms any) (angle int, matrix string) {
	values := turnOf(transforms)
	if values == nil {
		return 0, ""
	}
	return matrixAngle(values), fmt.Sprint(values)
}

func matrixAngle(values []float64) int {
	return int(math.Round(math.Atan2(values[1], values[0]) * 180 / math.Pi))
}

// turnOf is the innermost of a glyph's transforms that turns it, nil for level text.
func turnOf(transforms any) []float64 {
	list, _ := transforms.([]any)
	for _, raw := range slices.Backward(list) {
		entries, _ := raw.([]any)
		if len(entries) != 6 {
			continue
		}
		values := make([]float64, 6)
		for at, entry := range entries {
			values[at] = rubynum.Float(entry)
		}
		if matrixAngle(values) != 0 {
			return values
		}
	}
	return nil
}

// commonest is the key counted most, the smallest of equals.
func commonest(counts map[int]int) int {
	best, count := 0, 0
	for key, seen := range counts {
		if seen > count || seen == count && key < best {
			best, count = key, seen
		}
	}
	return best
}

// turn is the angle a cell's text is turned by, 0 for a level one.
func (geometry *tableGeometry) turn(cell *paperdoc.Cell) int {
	if geometry == nil || cell == nil || cell.Extra["source_cell"] == nil {
		return 0
	}
	return geometry.turns[int64(rubynum.Float(cell.Extra["source_cell"]))]
}

// turnedText is the text turned as in LaTeX, on one line whatever the column's width.
func turnedText(content string, turn int) string {
	return "#context { let turned = [" + content + "]; rotate(" + strconv.Itoa(-turn) + "deg, reflow: true, box(width: measure(turned).width, turned)) }"
}

// dressed is a cell's written content on the line box LaTeX gave it: the row's strut, kept on one line where LaTeX
// did, and turned. An empty cell carries no line box: it gets its row's recorded height as a box of no width.
func (geometry *tableGeometry) dressed(cell *paperdoc.Cell, content string) string {
	if geometry == nil {
		return content
	}
	content = geometry.drawnBars(cell) + content
	if !cellHasContent(cell) {
		if top, bottom, ok := geometry.cellTextEdges(cell); ok && geometry.holdsBar(cell) {
			// A frame is wider than its column by a line: on a line of its own it stood under the height of its row.
			return "#ltd-line[#box(height: " + insetLength(top+bottom) + ", baseline: " + insetLength(bottom) + ")" + content + "]"
		}
		if box := geometry.rowBox(ReqInt(cell.Row, "row")); box != "" {
			return geometry.drawnBars(cell) + box
		}
		return content
	}
	if turn := geometry.turn(cell); turn != 0 {
		return turnedText(content, turn) // its row is as high as the text is long, which is no measure of its line
	}
	if top, bottom, ok := geometry.cellTextEdges(cell); ok {
		content = cellTextRules(top, bottom) + content + geometry.matrixStrut(cell, content)
		if geometry.tightLine(cell) {
			content = "#ltd-line[" + content + "]"
		}
	}
	return content
}

// matrixStrut is a box of no width as high and as deep as the row LaTeX set, for a cell of one line with a matrix: Typst's matrix is
// as high as its ink and stood on the lines over and under it, LaTeX's has the struts of its rows (papers4/0942).
func (geometry *tableGeometry) matrixStrut(cell *paperdoc.Cell, content string) string {
	metrics, known := geometry.rows[ReqInt(cell.Row, "row")]
	if !known || !strings.Contains(content, "mat(") || cellBreaksLines(cell) || cellWraps(cell) || metrics.height <= geometry.strutHeight {
		return ""
	}
	depth := max(metrics.depth, 0)
	return "#box(height: " + insetLength((metrics.height+depth)*geometry.scale) + ", baseline: " + insetLength(depth*geometry.scale) + ")"
}

// alignArg is the cell's own alignment where it is not its column's: across, and down the rows for a cell of several
// (\multirow sets its text in their middle) and for a turned text.
func (geometry *tableGeometry) alignArg(cell *paperdoc.Cell) string {
	if geometry == nil {
		return ""
	}
	column := ReqInt(cell.Column, "column")
	across := markup.CellAlignments[text.Prefix(text.PtrText(cell.Alignment), 1)]
	if across == "" && column < len(geometry.aligns) {
		across = geometry.aligns[column]
	}
	if down := geometry.down(cell); down != "" && across != "" {
		return across + " + " + down
	}
	if column >= len(geometry.aligns) || across == geometry.aligns[column] {
		return ""
	}
	return across
}

// down is where the cell's text stands down its rows, "" at their top. A turned text no glyph is recorded of stands at the foot
// of its row, or in the middle of several.
func (geometry *tableGeometry) down(cell *paperdoc.Cell) string {
	if cell.Extra["source_cell"] == nil {
		return ""
	}
	place := geometry.places[int64(rubynum.Float(cell.Extra["source_cell"]))]
	switch {
	case place == "top":
		return ""
	case place != "" || geometry.turn(cell) == 0:
		return place
	case ReqInt(cell.Rowspan, "rowspan") > 1:
		return "horizon"
	}
	return "bottom"
}
