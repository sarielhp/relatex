package tablemodel

import (
	"regexp"
	"slices"
)

// HeaderInferred and HeaderFirstColumnInferred are the sources of a header row, and of a row header
// column, read from the kinds of content alone (decision 186, amendment 1): words or formulas over a body that is
// mostly numbers, and the same turned sideways. Nothing in the typesetting marks either; the author's hint
// and every cue above them win.
const (
	HeaderInferred            = "inferred"
	HeaderFirstColumnInferred = "first_column_inferred"
)

// citationPattern is a bracketed citation ("[5]", "[3, 7]"): a label with no letter, a word here.
var citationPattern = regexp.MustCompile(`^\[[\d,\s–-]+\]$`)

// headLabelCell: the cell is a word or a formula: text with a letter that is no number (or a bracketed citation), or
// content with a formula in it and no image or nested table, spanning one row and one column.
func headLabelCell(cell *Cell) bool {
	if cell.Colspan > 1 || cell.Rowspan > 1 {
		return false
	}
	if text, ok := cellText(cell); ok && citationPattern.MatchString(text) || wordsCell(cell) {
		return true
	}
	formula := false
	for _, span := range cell.Content {
		switch span.Type {
		case "math":
			formula = true
		case "text":
		default:
			return false
		}
	}
	return formula
}

// inferredHeaderRows is [0] when the first row is all words or formulas (two cells at least) and the
// body below it is mostly numbers: at least two, and at least half of the written body cells (a table
// of a label column and numbers has exactly half). A body of words, or of formulas, is no such table: a
// glossary, a list of definitions or a layout of equal cells has no header row to infer.
func (l *Layout) inferredHeaderRows() []int {
	if l.Model.Data.RowCount < 2 || l.Model.Data.ColumnCount < 2 {
		return nil
	}
	labels, numbers, written := 0, 0, 0
	for _, cell := range l.Model.Data.Cells {
		if cell.Row == 0 {
			if !headLabelCell(cell) {
				return nil
			}
			labels++
			continue
		}
		written += boolCount(!blankCell(cell))
		numbers += boolCount(numberCell(cell))
	}
	if labels < 2 || (numbers < 2 || numbers*2 < written) && !l.wordsOverFormulas() {
		return nil
	}
	return []int{0}
}

// quantityPattern begins a number, with or without a unit ("5.11 MeV").
var quantityPattern = regexp.MustCompile(`^[+\-−–±<>~≈]?[\s\p{Zs}]*[$€£]?\d`)

// quantityText: text that begins with a number.
func quantityText(cell *Cell) bool {
	text, ok := cellText(cell)
	return ok && quantityPattern.MatchString(text)
}

// wordsOverFormulas: some column of three or more has words in the first row and nothing but formulas, or formulas and
// quantities, below it, two at least: a list of symbols under the names of its columns (papers6/0538), the parameters of several
// objects (papers2/0349).
func (l *Layout) wordsOverFormulas() bool {
	columns := int(l.Model.Data.ColumnCount)
	head, formulas, quantities, others := make([]bool, columns), make([]int, columns), make([]int, columns), make([]int, columns)
	for _, cell := range l.Model.Data.Cells {
		switch {
		case cell.Row == 0:
			head[cell.Column] = textCell(cell)
		case FormulaCell(cell):
			formulas[cell.Column]++
		case quantityText(cell):
			quantities[cell.Column]++
		case !blankCell(cell):
			others[cell.Column]++
		}
	}
	for column := range columns {
		if columns >= 3 && head[column] && formulas[column] > 0 && formulas[column]+quantities[column] >= 2 && others[column] == 0 {
			return true
		}
	}
	return false
}

// inferredHeaderColumns is [0] when the first column below the header rows is all words or formulas
// (two cells at least, none spanning) and the other columns of the body are mostly numbers: at least
// two, and more than half of their written cells.
func (l *Layout) inferredHeaderColumns() []int {
	if l.Model.Data.RowCount < 2 || l.Model.Data.ColumnCount < 2 {
		return nil
	}
	rows := l.HeaderRows()
	labels, numbers, written := 0, 0, 0
	for _, cell := range l.Model.Data.Cells {
		if slices.Contains(rows, int(cell.Row)) || !l.writtenRow(int(cell.Row)) {
			continue
		}
		if cell.Column == 0 {
			if !headLabelCell(cell) {
				return nil
			}
			labels++
			continue
		}
		written += boolCount(!blankCell(cell))
		numbers += boolCount(numberCell(cell))
	}
	if labels < 2 || numbers < 2 || numbers*2 <= written {
		return nil
	}
	return []int{0}
}
