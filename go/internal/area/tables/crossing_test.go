package tables

import "testing"

func crossingRow(index int64, top float64) *NativeRow {
	idx := index
	return &NativeRow{RowIndex: &idx, OriginSP: []any{100.0, top}, Height: 700.0, Depth: 300.0}
}

// A \multirow{3} over two rows before an \hline: the full rule printed between its second and
// third rows ends it there, while a \cline over the other columns leaves it whole (fourth cohort
// 1159).
func TestMultirowEndsAtARuleAcrossItsColumns(t *testing.T) {
	rows := []*NativeRow{crossingRow(0, 0), crossingRow(1, 1000), crossingRow(2, 2000)}
	cline := &NativeRule{RectSP: []any{150.0, 995.0, 250.0, 10.0}, InRow: false, HasInRow: true}
	hline := &NativeRule{RectSP: []any{100.0, 1995.0, 300.0, 10.0}, InRow: false, HasInRow: true}
	fragments := []*NativeFragment{{Rows: rows, Rules: []*NativeRule{cline, hline}}}
	boundaries := []int64{0, 50, 150, 300}
	group := &GridCell{Row: 0, Column: 0, Colspan: 1, Rowspan: 3}
	right := &GridCell{Row: 0, Column: 1, Colspan: 2, Rowspan: 3}
	cutAtCrossingRules([]*GridCell{group, right}, fragments, boundaries)
	if group.Rowspan != 2 {
		t.Fatalf("group rowspan %d, want 2 (ended by the full rule)", group.Rowspan)
	}
	if right.Rowspan != 1 {
		t.Fatalf("right rowspan %d, want 1 (the cline crosses it after the first row)", right.Rowspan)
	}
}
