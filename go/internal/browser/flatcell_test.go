package browser

import "testing"

func TestOnlyAnEmptyCellOfARowWithoutHeightIsFlat(t *testing.T) {
	empty, words := map[string]any{"content": []any{}}, map[string]any{"content": []any{map[string]any{"type": "text"}}}
	for _, check := range []struct {
		height float64
		cell   map[string]any
		want   bool
	}{{0.00002, empty, true}, {0, empty, true}, {0, words, false}, {12, empty, false}, {0.02, empty, false}} {
		if got := flatCell(check.height, check.cell); got != check.want {
			t.Errorf("%v high with %v: got %v", check.height, check.cell, got)
		}
	}
}
