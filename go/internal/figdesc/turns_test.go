package figdesc

import "testing"

// TestQuarterTurnsReadThePlacement: the placement's rotate operations, summed, as counterclockwise
// quarter turns (decision 123 amendment 3); any other angle, or none, is no turn.
func TestQuarterTurnsReadThePlacement(t *testing.T) {
	rotate := func(cos, sin float64) map[string]any { return map[string]any{"kind": "rotate", "cos": cos, "sin": sin} }
	scale := map[string]any{"kind": "scale", "x": 2.0, "y": 2.0}
	cases := []struct {
		operations []any
		want       int
	}{
		{nil, 0},
		{[]any{scale}, 0},
		{[]any{rotate(0, -1)}, 3},
		{[]any{rotate(0, 1), scale}, 1},
		{[]any{rotate(-1, 0)}, 2},
		{[]any{rotate(0.7071068, 0.7071068), rotate(0.7071068, 0.7071068)}, 1},
		{[]any{rotate(0.8660254, 0.5)}, 0},
		{[]any{map[string]any{"kind": "rotate", "cos": "0"}}, 0},
	}
	for _, test := range cases {
		span := map[string]any{"placement": map[string]any{"operations": test.operations}}
		if got := quarterTurns(span); got != test.want {
			t.Errorf("%v: %d, want %d", test.operations, got, test.want)
		}
	}
	if quarterTurns(map[string]any{}) != 0 {
		t.Error("a span without a placement is turned")
	}
}
