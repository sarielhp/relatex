package tablemodel

import (
	"strings"
	"testing"
)

func decimalCell(id string, column int64, alignment, text string) *Cell {
	fraction := ""
	if at := strings.IndexAny(text, ".,"); at >= 0 {
		fraction = text[at:]
	}
	return &Cell{ID: id, Column: column, Alignment: alignment, HasAlignment: true, DecimalFraction: fraction}
}

// A decimal-aligned cell is flush right, padded by the part of its column's widest fraction it lacks, so the markers meet.
func TestDecimalCellsPadToTheColumnsWidestFraction(t *testing.T) {
	cells := map[string]*Cell{}
	for _, cell := range []*Cell{decimalCell("a", 1, "d", "960"), decimalCell("b", 1, "d", "12.50"), decimalCell("c", 1, "d", "3.1"),
		decimalCell("t", 1, "c", ">100k"), decimalCell("o", 0, "d", "1.234567")} {
		cells[cell.ID] = cell
	}
	layout := &Layout{cells: cells}
	if got := HorizontalAlignment(cells["a"]); got != "right" {
		t.Fatalf("decimal cell alignment %q, want right", got)
	}
	want := map[string]float64{"a": 2.4, "b": 0, "c": 1, "t": 0}
	for id, pad := range want {
		if got := layout.DecimalPad(cells[id]); got < pad-1e-9 || got > pad+1e-9 {
			t.Errorf("DecimalPad(%s) = %v, want %v", id, got, pad)
		}
	}
}
