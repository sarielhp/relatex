// suite: unit
package papersource

import "testing"

func TestLevelScale(t *testing.T) {
	page := glyphMapPage{Matrices: map[string]any{"2": []any{1.5, 0.0, 0.0, 1.5}, "3": []any{0.0, 1.0, -1.0, 0.0}, "4": []any{-1.0, 0.0, 0.0, 1.0}, "5": []any{1.0, 0.0, 0.2, 1.0}}}
	for at, want := range []float64{1, 1.5, 0, 0, 0} {
		if got := page.levelScale(at); got != want {
			t.Errorf("glyph %d: %v, want %v", at+1, got, want)
		}
	}
}
