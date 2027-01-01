package contrast

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A backdrop is matched by words, so a filled cell's own fill goes before it: a cell's "w" is not on
// the box that holds "white text".
func TestCellFillGoesBeforeABackdrop(t *testing.T) {
	ink, word := "#ffffff", "w"
	list := []*paperdoc.Span{{Type: "text", Color: &ink, Text: &word}}
	backdrops := Backdrops{ink: {{Fill: "#0000cc", Text: "whitetext"}}}
	if got := BehindSpansOn(list, "#000099", backdrops)[0]; got != "#000099" {
		t.Errorf("in a filled cell: %q", got)
	}
	if got := BehindSpansOn(list, "", backdrops)[0]; got != "#0000cc" {
		t.Errorf("outside a cell: %q", got)
	}
}
