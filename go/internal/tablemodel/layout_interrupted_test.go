package tablemodel

import "testing"

func printedRow(logical int64, top float64) *NativeRow {
	return &NativeRow{Row: logical, RowValid: true, OriginSP: []any{100.0, top}, OriginValid: true, Height: 700.0, Depth: 300.0}
}

// A rule between two consecutive logical rows is inside the table; one between the last body row of a page and the
// longtable foot printed under it (logical row 5), or under the page's last row, is at a page break (papers/0161).
func TestInterruptedAt(t *testing.T) {
	page := []*NativeRow{printedRow(0, 0), printedRow(1, 1000), printedRow(2, 2000), printedRow(5, 3000)}
	if interruptedAt(page, 2000) {
		t.Fatal("rule between rows 1 and 2 read as a page break")
	}
	if !interruptedAt(page, 3000) {
		t.Fatal("rule between body row 2 and the foot (row 5) not read as a page break")
	}
	if !interruptedAt(page, 4000) {
		t.Fatal("rule under the page's last row not read as a page break")
	}
}
