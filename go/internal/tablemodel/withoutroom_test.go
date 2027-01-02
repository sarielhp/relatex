package tablemodel

import "testing"

func TestCellNarrowerThanItsSpaces(t *testing.T) {
	const pt = 65536
	for name, test := range map[string]struct {
		width int64
		want  float64
	}{"between two @{}": {9 * pt, 0}, "as wide as its spaces": {12 * pt, 6 * pt}, "no width recorded": {0, 6 * pt}} {
		cell := map[string]any{"alignment": "c", "wrap": false, "padding_sp": int64(6 * pt), "content": []any{}}
		if test.width > 0 {
			cell["width_sp"] = test.width
		}
		records := &TableRecords{Grid: map[string]any{}}
		if left, right := records.SideSpace(cell); left != test.want || right != test.want {
			t.Errorf("%s: %v and %v, want %v", name, left, right, test.want)
		}
		if left, _ := records.RecordedSpace(cell); left != 6*pt {
			t.Errorf("%s: recorded %v", name, left)
		}
	}
}
