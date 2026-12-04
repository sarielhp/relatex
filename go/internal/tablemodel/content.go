// Package tablemodel is the document model's rich table (RichTable, decision 102): the table_grid
// span's grid as document.json holds it (a classic grid normalized), its validation, its
// rows and occupancy, and the contracts (schemas/) it is checked by. The core's table evidence
// (tables) builds grids; every reader of the model reads them here.
package tablemodel

// classicCellContent returns a classic grid cell's content as rich inline spans: its runs,
// or its plain text, each a text span.
func classicCellContent(cell *ClassicCell) []InlineSpan {
	if !cell.HasRuns {
		return []InlineSpan{{Type: "text", TypeValid: true, Text: cell.Text, TextValid: true}}
	}
	content := make([]InlineSpan, 0, len(cell.Runs))
	for _, run := range cell.Runs {
		span := InlineSpan{
			Type:      "text",
			TypeValid: true,
			Text:      run.Text,
			TextValid: true,
			Style:     run.Style,
			HasStyle:  run.HasStyle,
		}
		content = append(content, span)
	}
	return content
}

// AreaFillRule reports whether a native table rule paints an area inside a row: colortbl's
// \rowcolor and \cellcolor fill a cell with a rule as tall as the row and as wide as the
// cell. A fill is the cell's background, not a border at a row or column edge.
func AreaFillRule(rule *NativeRule) (bool, error) {
	if !rule.InRow || len(rule.RectSP) < 4 {
		return false, nil
	}
	width, err := ruleCoordinate(rule.RectSP[2])
	if err != nil || !(width > fillThickness) {
		return false, err
	}
	height, err := ruleCoordinate(rule.RectSP[3])
	return height > fillThickness, err
}

// runningDimension is TeX's running size, which a colortbl cell fill's leader takes for its height
// and depth (as tall as the row). soul's \hl highlight is an area leader of fixed height and depth
// behind a word: it is rule paint, not a cell's background.
const runningDimension = -1_073_741_824

// CellFillRule reports whether an area fill is a colortbl cell background (\rowcolor, \cellcolor,
// \columncolor, \rowcolors): an area leader of running height and depth. A soul highlight
// (\hl) is an area rule of fixed height and depth and stays rule paint.
func CellFillRule(rule *NativeRule) (bool, error) {
	fill, err := AreaFillRule(rule)
	if err != nil || !fill || !rule.NativeLeader {
		return false, err
	}
	height, err := ruleCoordinate(rule.Height)
	if err != nil {
		return false, err
	}
	depth, err := ruleCoordinate(rule.Depth)
	if err != nil {
		return false, err
	}
	return height == runningDimension && depth == runningDimension, nil
}

func ruleCoordinate(value any) (float64, error) {
	n, ok := asNumber(value)
	if !ok {
		return 0, recordError(modelError("%s can't be coerced into Integer", Inspect(value)))
	}
	return n, nil
}

// sourceCell returns the grid cell a native cell entry belongs to, or nil (a covered
// placeholder, a hidden column, a classic grid).
func sourceCell(cells map[string]*Cell, source any) *Cell {
	if source == nil {
		return nil
	}
	for _, cell := range cells {
		if cell.HasSourceCell && valuesEqual(cell.SourceCell, source) {
			return cell
		}
	}
	return nil
}

// fillThickness is the thinnest a painted rectangle is in both directions to be an area and
// not a line: table rules are at most a few tenths of a point thick.
const fillThickness = 131_072
