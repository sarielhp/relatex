package tables

import "math"

// The thresholds are in TeX's scaled points; the acceptance reads the same ink (decision 196).
const (
	// alignTolerance is one point: two gaps are equal within it.
	alignTolerance = 65536.0
	// alignSlack is the slack a cell needs for its alignment to show (3 pt).
	alignSlack = 3 * 65536.0
)

// inkGaps is a single cell's gaps in its box: the left and right slack and the ink's width.
type inkGaps struct {
	cell      *GridCell
	left      float64
	right     float64
	inkWidth  float64
	alignment string
}

// columnReading is one column's reading of an alignment.
type columnReading struct {
	column    int64
	alignment string
}

// markPrintedAlignments sets a cell's alignment to the one TeX printed when it differs from its column's letter: a
// \parbox{\textwidth}{\raggedright ...} in a {c} column prints flush left (papers2/0385's author block). A reading
// holds only with its column's evidence (two cells that read the same with inks of different widths), as the acceptance
// requires; a cell that fits no alignment, spans, or whose ink passes its box keeps its column's letter.
func (e *rich) markPrintedAlignments(table any, rows []*NativeRow, cells []*GridCell) {
	gaps := e.inkGapsOf(table, rows, cells)
	padLeft, padRight := map[int64]float64{}, map[int64]float64{}
	for _, gap := range gaps {
		column := gap.cell.Column
		padLeft[column] = minGap(padLeft, column, gap.left)
		padRight[column] = minGap(padRight, column, gap.right)
	}
	widths := map[columnReading][2]float64{}
	for index := range gaps {
		gap := &gaps[index]
		column := gap.cell.Column
		gap.alignment = printedAlignment(gap.left-padLeft[column], gap.right-padRight[column])
		if gap.alignment == "" {
			continue
		}
		reading := columnReading{column, gap.alignment}
		span, seen := widths[reading]
		if !seen {
			span = [2]float64{gap.inkWidth, gap.inkWidth}
		}
		widths[reading] = [2]float64{math.Min(span[0], gap.inkWidth), math.Max(span[1], gap.inkWidth)}
	}
	for _, gap := range gaps {
		span := widths[columnReading{gap.cell.Column, gap.alignment}]
		if gap.alignment != "" && span[1]-span[0] > 2*alignTolerance {
			gap.cell.Alignment = gap.alignment
		}
	}
}

// inkGapsOf is the gaps of the single cells of l, c and r columns whose ink lies inside their box.
func (e *rich) inkGapsOf(table any, rows []*NativeRow, cells []*GridCell) []inkGaps {
	boxes := cellBoxes(rows)
	inks := e.cellInks(table)
	noalign := noalignCellSet(rows)
	gaps := []inkGaps{}
	for _, cell := range cells {
		if noalign[key(cell.SourceCell)] || cell.Alignment == decimalAlignment || cell.Colspan > 1 || cell.Rowspan > 1 {
			continue
		}
		box, ink := boxes[key(cell.SourceCell)], inks[key(cell.SourceCell)]
		if box == nil || ink == nil {
			continue
		}
		if kind := e.cell(cell.SourceCell).Kind; kind != "l" && kind != "c" && kind != "r" {
			continue
		}
		if ink[0]-box[0] < -alignTolerance || box[1]-ink[1] < -alignTolerance {
			continue
		}
		gaps = append(gaps, inkGaps{cell: cell, left: ink[0] - box[0], right: box[1] - ink[1], inkWidth: ink[1] - ink[0]})
	}
	return gaps
}

func minGap(pads map[int64]float64, column int64, gap float64) float64 {
	if current, ok := pads[column]; ok && current < gap {
		return current
	}
	return gap
}

func printedAlignment(left, right float64) string {
	switch {
	case left+right < alignSlack:
		return ""
	case left <= alignTolerance:
		return "l"
	case right <= alignTolerance:
		return "r"
	case math.Abs(left-right) <= alignTolerance:
		return "c"
	}
	return ""
}

// cellBoxes is each cell's box in the table's own scaled points, from the first row snapshot that holds it.
func cellBoxes(rows []*NativeRow) map[string][]float64 {
	boxes := map[string][]float64{}
	for _, row := range rows {
		origin := number(row.OriginSP[0])
		for _, entry := range row.Cells {
			if _, seen := boxes[key(entry.Cell)]; seen {
				continue
			}
			leftVal := any(0.0)
			if entry.HasLeft {
				leftVal = entry.Left
			}
			widthVal := any(0.0)
			if entry.HasWidth {
				widthVal = entry.Width
			}
			left := origin + number(leftVal)
			boxes[key(entry.Cell)] = []float64{left, left + number(widthVal)}
		}
	}
	return boxes
}

// cellInks is the left and right edge of each cell's glyphs.
func (e *rich) cellInks(table any) map[string][]float64 {
	inks := map[string][]float64{}
	for _, event := range e.events {
		if event.Type != "glyphs" || !equalValues(event.Table, table) {
			continue
		}
		for _, glyph := range event.Glyphs {
			at := number(glyph.BaselineSP[0])
			widthVal := any(0.0)
			if glyph.HasWidth {
				widthVal = glyph.WidthSP
			}
			end := at + number(widthVal)
			span, seen := inks[key(glyph.Cell)]
			if !seen {
				inks[key(glyph.Cell)] = []float64{at, end}
				continue
			}
			span[0], span[1] = math.Min(span[0], at), math.Max(span[1], end)
		}
	}
	return inks
}
