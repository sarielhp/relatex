package html

import "testing"

// A link to the one row of a display goes to the display and records the row; a link to a row of a
// display of several rows, or to any other element, stays.
func TestRetargetRows(t *testing.T) {
	display := func(id string) map[string]any {
		return map[string]any{"type": "display_math", "content": []any{map[string]any{"type": "math", "node": id}}}
	}
	p := testPaper(map[string]any{}, map[string]any{
		"one": display("m1"), "m1": map[string]any{"type": "math", "children": []any{"r1"}},
		"two": display("m2"), "m2": map[string]any{"type": "math", "children": []any{"r2", "r3"}},
		"r1": map[string]any{"type": "math_row"}, "r2": map[string]any{"type": "math_row"}, "r3": map[string]any{"type": "math_row"},
	})
	p.focusTargets = map[string]bool{"r1": true, "r2": true}
	got := p.retargetRows(`<a href="#r1">1</a><a href="#r2">2</a><a href="#r3">3</a>`)
	want := `<a href="#one" data-row-target="r1">1</a><a href="#r2">2</a><a href="#r3">3</a>`
	if got != want {
		t.Errorf("retargetRows = %q, want %q", got, want)
	}
}
