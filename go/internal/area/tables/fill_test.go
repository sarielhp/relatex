package tables

import (
	"testing"
)

// colortbl's \rowcolor fills a cell with a leader as tall as the row: an area inside the row,
// not a border; a booktabs rule or a | rule is a line (third cohort 639).
func TestAreaFillIsACellBackground(t *testing.T) {
	fill := map[string]any{"in_row": true, "rect_sp": []any{int64(0), int64(0), int64(1_277_952), int64(786_432)}}
	vertical := map[string]any{"in_row": true, "rect_sp": []any{int64(0), int64(0), int64(26_214), int64(786_432)}}
	border := map[string]any{"in_row": false, "rect_sp": []any{int64(0), int64(0), int64(3_787_981), int64(52_430)}}
	if !isAreaFillRule(decodeObject[NativeRule](fill)) || isAreaFillRule(decodeObject[NativeRule](vertical)) || isAreaFillRule(decodeObject[NativeRule](border)) {
		t.Fatalf("fill %v, vertical rule %v, border %v", isAreaFillRule(decodeObject[NativeRule](fill)), isAreaFillRule(decodeObject[NativeRule](vertical)), isAreaFillRule(decodeObject[NativeRule](border)))
	}
}

// An empty cell under a \multirow prints no tagged node, so its native row has no entry for
// column 0: the row's left edge is its first grid cell less that cell's column offset, not that
// cell's own left (third cohort 789, a \cmidrule{2-8} under a \multirow).
func TestRowLeftWithoutAFirstColumnEntry(t *testing.T) {
	cell := &GridCell{ID: "cell-7", SourceCell: int64(7), HasSourceCell: true, Row: 1, Column: 1, Rowspan: 1, Colspan: 1}
	l := &layout{cells: map[string]*GridCell{"cell-7": cell}, columnWidths: []any{int64(300), int64(500)}}
	native := &NativeRow{OriginSP: []any{int64(1000), int64(0)},
		Cells: []*NativeRowCell{{Cell: int64(7), Left: int64(300), HasLeft: true}}}
	if got := l.rowLeft(&NativeFragment{Rows: []*NativeRow{native}}, native); got != 1000 {
		t.Fatalf("row left %v, want 1000", got)
	}
}
