package pdftag

import "testing"

// The number beside a display is said with its formula, a link in it too.
func TestTheNumberBesideADisplay(t *testing.T) {
	items := []contentItem{{Type: "math"}, {Type: "text", Text: " (by Hölder "}, {Type: "reference", Text: "55.4"}, {Type: "text", Text: ")"}}
	if number, last := displayNumber(items); number != "(by Hölder 55.4)" || last != 0 {
		t.Errorf("number %q at %d", number, last)
	}
}
