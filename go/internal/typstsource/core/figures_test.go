package core

import (
	"strings"
	"testing"
)

// A kind's first float sets its style; a later float of the kind printing another word names its own.
func TestFigureStylesFirstFloatSetsTheKind(t *testing.T) {
	styles := &FigureStyles{}
	if got := styles.Style("image", "Figure", ":"); got != "" {
		t.Fatalf("first float = %q, want no argument", got)
	}
	if got := styles.Style("image", "Figure", "."); got != "" {
		t.Fatalf("same word = %q, want no argument", got)
	}
	if got := styles.Style("image", "Algorithm", ":"); got != ", supplement: [Algorithm]" {
		t.Fatalf("other word = %q", got)
	}
	lines := styles.Lines()
	if len(lines) != 2 || !strings.Contains(lines[0], "supplement: [Figure]") || !strings.Contains(lines[1], "separator: [: ]") {
		t.Fatalf("lines = %q", lines)
	}
	styles.Reset()
	if len(styles.Lines()) != 0 {
		t.Fatal("Reset kept a style")
	}
}
