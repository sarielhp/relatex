package tablemodel

import (
	"regexp"
	"strings"
)

// Two inferred header rows that follow from WCAG table semantics (decision 167, amendment 3), read
// only when no rule, bold or span cue marked a header: the empty corner over labelled columns, and
// a row of words over a numeric body. Both name the first row only.
const (
	HeaderCorner  = "corner"
	HeaderNumeric = "numeric"
)

// cornerHeaderRows: the top-left cell is empty, every other cell of the first row is written, and
// at least half of the cells below it in the first column are written: the empty corner sits where
// row labels meet column labels, so the first row labels the columns. A table of two columns has one label beside the
// corner; its second column must hold numbers.
func (l *Layout) cornerHeaderRows() []int {
	if l.Model.Data.RowCount < 2 || l.Model.Data.ColumnCount < 2 {
		return nil
	}
	corner, labelled, below, named, numbers := false, 0, 0, 0, 0
	for _, cell := range l.Model.Data.Cells {
		switch {
		case cell.Row == 0 && cell.Column == 0:
			corner = blankCell(cell)
		case cell.Row == 0 && blankCell(cell):
			return nil
		case cell.Row == 0:
			labelled++
		case cell.Column == 0:
			below++
			named += boolCount(!blankCell(cell))
		default:
			numbers += boolCount(numberCell(cell))
		}
	}
	if !corner || named*2 < below || labelled < 2 && (numbers < 2 || numbers*2 <= below) {
		return nil
	}
	return []int{0}
}

// numericHeaderRows: every cell of the first row is words (text with a letter, no number) spanning one
// row and one column (a spanned head is a multi-row head no rule here reads), two or more of them, and most of the written body cells are numbers (at least two).
func (l *Layout) numericHeaderRows() []int {
	if l.Model.Data.RowCount < 2 || l.Model.Data.ColumnCount < 2 {
		return nil
	}
	words, numbers, written := 0, 0, 0
	for _, cell := range l.Model.Data.Cells {
		if cell.Row == 0 {
			if !wordsCell(cell) || cell.Colspan > 1 || cell.Rowspan > 1 {
				return nil
			}
			words++
			continue
		}
		written += boolCount(!blankCell(cell))
		numbers += boolCount(numberCell(cell))
	}
	if words < 2 || numbers < 2 || numbers*2 <= written {
		return nil
	}
	return []int{0}
}

// cellText is the cell's text when it holds text spans only; ok is false for any other content.
func cellText(cell *Cell) (text string, ok bool) {
	var builder strings.Builder
	for _, span := range cell.Content {
		if span.Type != "text" {
			return "", false
		}
		builder.WriteString(span.Text)
	}
	return strings.TrimSpace(builder.String()), true
}

var (
	letterPattern = regexp.MustCompile(`\p{L}`)
	numberPattern = regexp.MustCompile(`^[+\-−–±∓]?[\s\p{Zs}]*[$€£]?[\s\p{Zs}]*\d[\d.,\s\p{Zs}]*([\s\p{Zs}]*[±∓][\s\p{Zs}]*\d[\d.,\s\p{Zs}]*)?[\s\p{Zs}]*%?[*†‡]*$`)
)

// wordsCell: the cell is text with a letter in it and is no number.
func wordsCell(cell *Cell) bool {
	text, ok := cellText(cell)
	return ok && letterPattern.MatchString(text) && !numberPattern.MatchString(text)
}

// numberCell: the cell's text is one number (sign, currency, decimals, a plus-minus, a percent).
func numberCell(cell *Cell) bool {
	text, ok := cellText(cell)
	return ok && numberPattern.MatchString(text)
}
