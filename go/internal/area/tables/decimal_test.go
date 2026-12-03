package tables

import (
	"slices"
	"testing"
)

func TestColumnLetters(t *testing.T) {
	cases := map[string][]string{
		"l S[table-format=5.0] S l":     {"l", "S", "S", "l"},
		"|l|S[table-format=1.2]|c|":     {"l", "S", "c"},
		"@{}l@{\\hspace{1em}}S[a={b}]r": {"l", "S", "r"},
		">{\\bfseries}l p{2.7cm}":       {"l", "p"},
		"l *{2}{S[table-format=2.1]}":   {"l", "S", "S"},
	}
	for preamble, want := range cases {
		if got := columnLetters(preamble); !slices.Equal(got, want) {
			t.Errorf("columnLetters(%q) = %v, want %v", preamble, got, want)
		}
	}
	for _, broken := range []string{"l @{", "*{x}{c}"} {
		if got := columnLetters(broken); got != nil {
			t.Errorf("columnLetters(%q) = %v, want unreadable", broken, got)
		}
	}
}

var decimalTestEvents = &rich{}

// decimalTestCell is a cell of the table 3 whose glyphs, in reverse order on the line, print text (a number set in math
// has a formula for content, only its glyphs hold the digits).
func decimalTestCell(column int64, text string) *GridCell {
	id := int64(len(decimalTestEvents.events) + 1)
	glyphs := []NativeGlyph{}
	runes := []rune(text)
	for index := range runes {
		at := float64(len(runes) - index)
		glyphs = append(glyphs, NativeGlyph{Cell: id, Text: string(runes[len(runes)-1-index]), BaselineSP: []any{at, 0.0}})
	}
	decimalTestEvents.events = append(decimalTestEvents.events, RichEvent{Type: "glyphs", Table: int64(3), Glyphs: glyphs})
	return &GridCell{Column: column, Colspan: 1, Alignment: "c", SourceCell: id, HasSourceCell: true,
		Content: []*Span{{Type: "math"}}}
}

// An S column's numbers are decimal-aligned; its braced text, the other columns' cells and a preamble that does not
// account for the table's columns keep their kind.
func TestSColumnNumbersAreDecimalAligned(t *testing.T) {
	cells := []*GridCell{decimalTestCell(0, "960"), decimalTestCell(1, "1.9"), decimalTestCell(1, ">100k"), decimalTestCell(1, "-2,5"),
		decimalTestCell(1, "1.2(3)")}
	decimalTestEvents.markDecimalCells(int64(3), cells, "l S[table-format=5.0]", 2, nil)
	got := []string{}
	for _, cell := range cells {
		got = append(got, cell.Alignment)
	}
	if want := []string{"c", "d", "c", "d", "c"}; !slices.Equal(got, want) ||
		cells[3].DecimalFraction == nil || *cells[3].DecimalFraction != ",5" ||
		cells[1].DecimalFraction == nil || *cells[1].DecimalFraction != ".9" {
		t.Fatalf("alignments %v, want %v", got, want)
	}
	other := []*GridCell{decimalTestCell(1, "1.9")}
	decimalTestEvents.markDecimalCells(int64(3), other, "l S S", 2, nil)
	if other[0].Alignment != "c" {
		t.Fatalf("a preamble of three columns marked a table of two: %v", other[0].Alignment)
	}
}
