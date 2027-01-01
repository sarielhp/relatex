package browser

import "testing"

func TestAListTakesThePagesWidthAtMost(t *testing.T) {
	for name, test := range map[string]struct {
		cell  map[string]any
		words int
		plain bool
	}{
		"names":     {map[string]any{"content": []any{map[string]any{"type": "text", "text": "C. Moutou, E.M. Hébrard"}, map[string]any{"type": "math"}}}, 2, true},
		"a picture": {map[string]any{"content": []any{map[string]any{"type": "image"}}}, 0, false},
		"a table":   {map[string]any{"content": []any{map[string]any{"type": "table_grid"}}}, 0, false},
		"a fill":    {map[string]any{"fill": "#ffee00", "content": []any{map[string]any{"type": "text", "text": "Some names"}}}, 0, false},
		"blocks":    {map[string]any{"children": []any{"n-1"}}, 0, false},
	} {
		if words, plain := listWords(test.cell); words != test.words || plain != test.plain {
			t.Errorf("%s: %d %v, want %d %v", name, words, plain, test.words, test.plain)
		}
	}
	for width, accepted := range map[float64]bool{296: true, 800: true, 900: false, 0: false} {
		refused := func() (refused bool) {
			defer func() { refused = recover() != nil }()
			check := &richCheck{}
			check.verifyWidth(tableObservation{boxObservation: boxObservation{width: readField(map[string]any{"width": width}, "width")}}, true)
			return false
		}()
		if refused == accepted {
			t.Errorf("a list %v px wide: refused %v", width, refused)
		}
	}
}
