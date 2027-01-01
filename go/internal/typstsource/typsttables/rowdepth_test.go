package typsttables

import "testing"

// A row whose cells record no depth has that of the row itself; a row with cells of some depth keeps theirs.
func TestARowOfCellsWithoutDepthHasItsOwn(t *testing.T) {
	row := func(index int64, height, depth float64) map[string]any {
		return map[string]any{"row": index, "origin_sp": []any{0.0, 0.0}, "height": height * pointSP, "depth": depth * pointSP}
	}
	grid := nativeGrid(map[string]any{"rows": []any{row(0, 10, 5), row(1, 9, 6), row(2, 5, 20)}})
	rows := deepened(map[int]rowMetrics{0: {height: 8, total: 8}, 1: {height: 8, depth: 3, total: 11}, 2: {height: 5, total: 5}}, grid)
	want := map[int]rowMetrics{0: {height: 10, depth: 5, total: 15}, 1: {height: 8, depth: 3, total: 11}, 2: {height: 5, total: 5}}
	for index, metrics := range want {
		if rows[index] != metrics {
			t.Errorf("row %d: %+v, want %+v", index, rows[index], metrics)
		}
	}
}
