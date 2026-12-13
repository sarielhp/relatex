package tables

import "regexp"

// fillColor is a fill's colour as the collector records it.
var fillColor = regexp.MustCompile(`\A#[0-9a-f]{6}\z`)

// cellFills are the colortbl fills of a table's cells (\cellcolor, \rowcolor, \columncolor,
// \rowcolors): the colour of each cell's last area fill in paint order, by cell id. colortbl
// paints a column's, then a row's, then a cell's own colour over each other; the PDF shows the
// last one. The collector gives such a leader its colour and its cell; a fill of an empty cell
// under a \multirow names no cell and colours nothing. Only a leader of running height and depth
// (colortbl's \vrule, as tall as the row) is one: soul's \hl leader behind a word is not.
func (e *rich) cellFills(table any) map[string]string {
	fills := map[string]string{}
	for _, event := range e.events {
		if event.Type != "rule" || event.Rule == nil {
			continue
		}
		rule := event.Rule
		if !rule.HasColor || !rule.HasCell || !fillColor.MatchString(rule.Color) ||
			!equalValues(rule.Table, table) || !isAreaFillRule(rule) || !runningLeader(rule) {
			continue
		}
		fills[key(rule.Cell)] = rule.Color
	}
	return fills
}

// runningLeader: a leader rule of running height and depth, as tall as its row.
func runningLeader(rule *NativeRule) bool {
	return truthy(rule.NativeLeader) && equalValues(rule.Height, int64(runningSize)) &&
		equalValues(rule.Depth, int64(runningSize))
}

// recognizeSpannedCellFills: tabularray paints a cell's bg as an area rule over the cell's whole
// area (in a row, coloured, neither a running leader nor naming its cell), so the layout reads a
// spanned cell's fill as a horizontal rule whose centre falls on the row edge inside the span,
// which no edge owner covers, and the grid falls back to text (papers6/0290 Tables 6 and 11).
// Where a fill's rectangle is exactly a spanned cell's area it is that cell's background, not a
// border: publish it in the running-leader form every reader (the layout checks and the paint
// audit) already reads as a cell fill, with the rectangle unchanged, and give the cell its colour.
func recognizeSpannedCellFills(cells []*GridCell, fragments []*NativeFragment) {
	for _, cell := range cells {
		if cell.Rowspan <= 1 || !cell.HasSourceCell {
			continue
		}
		for _, fragment := range fragments {
			area, ok := spannedCellArea(fragment, cell)
			if !ok {
				continue
			}
			for _, rule := range fragment.Rules {
				if isCellFillRule(rule) || !isAreaFillRule(rule) || !rule.HasColor || !fillColor.MatchString(rule.Color) {
					continue
				}
				if sameRect(rule.RectSP, area) {
					asRunningFill(rule)
					cell.Fill = rule.Color
				}
			}
		}
	}
}

// spannedCellArea is a spanned cell's painted area in its fragment: its entry's left and width at
// its first row's origin, from that row's top to the bottom of the last row it spans. Every row
// it spans must be in the fragment (a span broken over pages is not matched).
func spannedCellArea(fragment *NativeFragment, cell *GridCell) ([4]float64, bool) {
	last := cell.Row + cell.Rowspan - 1
	var first, bottomRow *NativeRow
	var entry *NativeRowCell
	present := int64(0)
	for _, row := range fragment.Rows {
		if row.RowIndex == nil || *row.RowIndex < cell.Row || *row.RowIndex > last {
			continue
		}
		present++
		if *row.RowIndex == cell.Row {
			first = row
			for _, candidate := range row.Cells {
				if equalValues(candidate.Cell, cell.SourceCell) {
					entry = candidate
				}
			}
		}
		if *row.RowIndex == last {
			bottomRow = row
		}
	}
	if first == nil || entry == nil || bottomRow == nil || present != cell.Rowspan {
		return [4]float64{}, false
	}
	top := rowTop(first)
	bottom := rowTop(bottomRow) + number(bottomRow.Height) + number(bottomRow.Depth)
	left := number(fetchIndex(first.OriginSP, 0)) + number(entry.Left)
	return [4]float64{left, top, number(entry.Width), bottom - top}, true
}

func sameRect(rect []any, area [4]float64) bool {
	if len(rect) < 4 {
		return false
	}
	for index, want := range area {
		if abs(number(rect[index])-want) > 2 {
			return false
		}
	}
	return true
}

// asRunningFill publishes an area fill in the running-leader form: a leader of running height and
// depth, as tall as its row(s), which the layout and paint readers take as a cell background.
func asRunningFill(rule *NativeRule) {
	rule.Height = int64(runningSize)
	rule.Depth = int64(runningSize)
	rule.NativeLeader = true
	if rule.present == nil {
		rule.present = map[string]bool{}
	}
	rule.present["height"] = true
	rule.present["depth"] = true
	rule.present["native_leader"] = true
}

// withFill gives a grid cell the fill painted behind it, if any.
func withFill(cell *GridCell, fills map[string]string) *GridCell {
	if fill, ok := fills[key(cell.SourceCell)]; ok {
		cell.Fill = fill
	}
	return cell
}
