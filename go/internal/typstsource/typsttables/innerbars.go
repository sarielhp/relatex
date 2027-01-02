package typsttables

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// A bar an author drew in a cell with \rule or \vrule, as the lines of a natural deduction have them (fitch.sty, books/0014): the layout
// counts it to the nearest edge of a column, and the bar of a proof within a proof stood on the one of the outer proof. Such a bar is
// drawn in its cell, where the print has it.

// innerBar is that bar: the place of its middle from the left side of its cell and from the top of the row, its length and its width, in points.
type innerBar struct {
	left, top, length, thickness float64
	flat                         bool // the line under a hypothesis, which begins at its bar
	color                        string
	cell                         int64 // the native cell it stands in
}

// cellBars are a bar and the flat lines at it, in one cell.
type cellBars struct{ lines []innerBar }

const (
	// nearEdgePT is how near to an edge of a column a bar is the line of that edge.
	nearEdgePT = 2.0
	// wholeRow is the share of the height of its row that a line between two columns has at least.
	wholeRow = 0.9
	// samePlacePT is how far apart two readings of one place are.
	samePlacePT = 0.6
)

// printedRow is a printed row: its left and top side and its height in points, its cells, and the upright and the
// flat lines set within it.
type printedRow struct {
	left, top, height float64
	cells             []any
	lines, flats      []map[string]any
}

// printedRowsOf are the printed rows of a grid by their row index.
func printedRowsOf(grid *paperdoc.Grid) map[int]printedRow {
	rows := map[int]printedRow{}
	fragments, _ := grid.Extra["native_fragments"].([]any)
	for _, raw := range fragments {
		fragment, _ := raw.(map[string]any)
		list, _ := fragment["rows"].([]any)
		for _, raw := range list {
			row, _ := raw.(map[string]any)
			origin, _ := row["origin_sp"].([]any)
			if len(origin) != 2 || row["row"] == nil {
				continue
			}
			cells, _ := row["cells"].([]any)
			own := printedRow{left: spPoints(origin[0]), top: spPoints(origin[1]), height: spPoints(row["height"]) + spPoints(row["depth"]), cells: cells}
			own.lines, own.flats = linesWithin(fragment, own)
			rows[int(rubynum.Float(row["row"]))] = own
		}
	}
	return rows
}

// linesWithin are the upright and the flat lines a fragment records as set within a row, by an author and not by the table.
func linesWithin(fragment map[string]any, row printedRow) (upright, flat []map[string]any) {
	rules, _ := fragment["rules"].([]any)
	for _, raw := range rules {
		rule, _ := raw.(map[string]any)
		rect, _ := rule["rect_sp"].([]any)
		if len(rect) != 4 || rule["in_row"] != true || rule["math"] == true {
			continue
		}
		middle, wide, high := spPoints(rect[1])+float64(spPoints(rect[3])/2), spPoints(rect[2]), spPoints(rect[3])
		switch {
		case middle <= row.top || middle >= row.top+row.height || row.bordered(spPoints(rect[0])+float64(wide/2)):
		case high > wide:
			upright = append(upright, rule)
		default:
			flat = append(flat, rule)
		}
	}
	return upright, flat
}

// bordered is whether a line of the table itself (a | of the preamble) is recorded at this place.
func (row printedRow) bordered(at float64) bool {
	for _, raw := range row.cells {
		cell, _ := raw.(map[string]any)
		borders, _ := cell["borders"].([]any)
		for _, raw := range borders {
			border, _ := raw.(map[string]any)
			if math.Abs(row.left+spPoints(cell["left"])+spPoints(border["x"])+float64(spPoints(border["width"])/2)-at) < samePlacePT {
				return true
			}
		}
	}
	return false
}

// markInnerBars finds the rules of the layout that are such bars.
func markInnerBars(rules []tableRule, grid *paperdoc.Grid, layout *tablemodel.Layout) []tableRule {
	var rows map[int]printedRow
	for index := range rules {
		rule := &rules[index]
		if rule.axis != "vertical" || rule.style == "double" || rule.y > len(layout.ColumnWidths) {
			continue
		}
		if rows == nil {
			rows = printedRowsOf(grid)
		}
		row, known := rows[rule.start]
		if !known {
			continue
		}
		at := row.left + rule.offset
		for _, width := range layout.ColumnWidths[:rule.y] {
			at += spPoints(width)
		}
		rule.bars = row.barsAt(at, rule)
	}
	return rules
}

// barsAt is the author's bar that is printed at a place of a row and the flat lines that begin at it; none where the line is the one
// between two columns.
func (row printedRow) barsAt(at float64, rule *tableRule) *cellBars {
	for _, line := range row.lines {
		rect, _ := line["rect_sp"].([]any)
		left, width, top, height := spPoints(rect[0]), spPoints(rect[2]), spPoints(rect[1]), spPoints(rect[3])
		if math.Abs(left+float64(width/2)-at) > samePlacePT {
			continue
		}
		for _, raw := range slices.Backward(row.cells) { // a bar between two cells begins the second one
			cell, _ := raw.(map[string]any)
			from := row.left + spPoints(cell["left"])
			to := from + spPoints(cell["width"])
			if at < from-samePlacePT || at > to+samePlacePT {
				continue
			}
			if height >= wholeRow*row.height && min(math.Abs(at-from), math.Abs(to-at)) <= nearEdgePT {
				return nil
			}
			own := innerBar{left: at - from, top: top - row.top, length: height, thickness: width, color: rule.color, cell: int64(rubynum.Float(cell["cell"]))}
			return &cellBars{append([]innerBar{own}, row.flatsAt(own, from)...)}
		}
	}
	return nil
}

// flatsAt are the flat lines that begin at a bar.
func (row printedRow) flatsAt(bar innerBar, from float64) []innerBar {
	lines := []innerBar{}
	for _, line := range row.flats {
		rect, _ := line["rect_sp"].([]any)
		if left := spPoints(rect[0]) - from; math.Abs(left-bar.left) <= float64(bar.thickness/2)+samePlacePT {
			own := bar
			own.flat, own.left, own.length, own.thickness = true, left, spPoints(rect[2]), spPoints(rect[3])
			own.top = spPoints(rect[1]) + float64(own.thickness/2) - row.top
			lines = append(lines, own)
		}
	}
	return lines
}

// takeInnerBars takes the bars out of the rules, by the native cell they stand in.
func takeInnerBars(rules []tableRule) (kept []tableRule, bars map[int64][]innerBar) {
	bars = map[int64][]innerBar{}
	for _, rule := range rules {
		if rule.bars == nil {
			kept = append(kept, rule)
			continue
		}
		cell := rule.bars.lines[0].cell
		bars[cell] = append(bars[cell], rule.bars.lines...)
	}
	return kept, bars
}

// drawnBars is the markup of a cell's bars: placed lines, which take no room in the text.
func (geometry *tableGeometry) drawnBars(cell *paperdoc.Cell) string {
	if geometry == nil || cell.Extra["source_cell"] == nil {
		return ""
	}
	var markup strings.Builder
	inset := cellInset{}
	for index, bar := range geometry.bars[int64(rubynum.Float(cell.Extra["source_cell"]))] {
		if index == 0 {
			inset = geometry.cellInset(cell)
		}
		stroke := insetLength(round2(bar.thickness * geometry.scale))
		if bar.color != "" {
			stroke += " + rgb(\"" + bar.color + "\")"
		}
		angle := "90deg"
		if bar.flat {
			angle = "0deg"
		}
		markup.WriteString("#place(top + left, dx: " + strconv.FormatFloat(round2(float64(bar.left*geometry.scale)-inset.left), 'f', -1, 64) + "pt" + ", dy: " +
			insetLength(round2(bar.top*geometry.scale)) + ", line(angle: " + angle + ", length: " + insetLength(round2(bar.length*geometry.scale)) +
			", stroke: " + stroke + "))")
	}
	return markup.String()
}

// keepBars records the bars of the table.
func (geometry *tableGeometry) keepBars(bars map[int64][]innerBar) {
	if geometry != nil {
		geometry.bars = bars
	}
}
