package core

import (
	"strings"
	"testing"
)

// A kind's first float sets its style; a later float of the kind printing another word names its own.
func TestFigureStylesFirstFloatSetsTheKind(t *testing.T) {
	styles := &FigureStyles{}
	if got, caption := styles.Style("image", "Figure", ":", false); got != "" || caption != "" {
		t.Fatalf("first float = %q, %q, want no argument", got, caption)
	}
	if got, caption := styles.Style("image", "Figure", ".", false); got != "" || caption != "separator: [. ]" {
		t.Fatalf("other end of the head = %q, %q", got, caption)
	}
	if got, caption := styles.Style("image", "Algorithm", ":", false); got != ", supplement: [Algorithm]" || caption != "" {
		t.Fatalf("other word = %q, %q", got, caption)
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

// Figures without a caption text do not say how the heads of the others end, wherever they stand (books/0003).
func TestFigureStylesOfFiguresWithoutText(t *testing.T) {
	styles := &FigureStyles{}
	for _, float := range []struct {
		separator string
		bare      bool
		want      string
	}{{"", true, "separator: [ ]"}, {":", false, ""}, {"", true, "separator: [ ]"}, {":", true, ""}} {
		if _, got := styles.Style("image", "Figure", float.separator, float.bare); got != float.want {
			t.Errorf("%+v = %q", float, got)
		}
	}
	if lines := styles.Lines(); !strings.Contains(lines[1], "separator: [: ]") {
		t.Errorf("lines = %q", lines)
	}
}
