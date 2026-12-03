package tablemodel

// horizontalAlignments: a decimal-aligned cell (d: a number of a siunitx S column) is set flush right, then padded on the
// right by DecimalPad so that its marker lines up with its column's.
var horizontalAlignments = map[string]string{"l": "left", "c": "center", "r": "right", "d": "right"}

// HorizontalAlignment is the CSS alignment of a typed cell's l/c/r/d (or already CSS) alignment.
func HorizontalAlignment(cell *Cell) string {
	alignment := "l"
	if cell.HasAlignment {
		alignment = cell.Alignment
	}
	if value, ok := horizontalAlignments[alignment]; ok {
		return value
	}
	if cell.HasAlignment {
		return cell.Alignment
	}
	return "left"
}

// markerWidth is a decimal marker's width in digit widths (ch).
const markerWidth = 0.4

// DecimalPad is the space, in digit widths (ch), a decimal-aligned cell keeps on its right: its column's widest
// fraction (marker and digits after it) less its own. 0 for a cell that is not decimal-aligned.
func (l *Layout) DecimalPad(cell *Cell) float64 {
	if cellAlignment(cell) != "d" {
		return 0
	}
	widest := 0.0
	for _, other := range l.cells {
		if cellAlignment(other) == "d" && other.Column == cell.Column {
			widest = max(widest, fractionWidth(other))
		}
	}
	return widest - fractionWidth(cell)
}

func cellAlignment(cell *Cell) string {
	if cell.HasAlignment {
		return cell.Alignment
	}
	return "l"
}

// fractionWidth is the width, in digit widths, of a decimal cell's fraction (the number from its marker on, kept by the
// product as decimal_fraction): the marker and its digits.
func fractionWidth(cell *Cell) float64 {
	if cell.DecimalFraction == "" {
		return 0
	}
	return markerWidth + float64(len([]rune(cell.DecimalFraction))-1)
}
