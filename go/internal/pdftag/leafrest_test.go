package pdftag

import (
	"slices"
	"testing"
)

// A header turned a quarter has its first glyph placed in its cell and the rest open: the open
// glyphs that spell the cell's remaining text, small capitals in either case, join the cell; an open
// glyph that does not (another cell's digit) and one after a gap stay open.
func TestCompleteCellTextTakesTheRestOfTheText(t *testing.T) {
	builder := newBuilder(&document{})
	builder.leaves["head"], builder.leaves["data"] = &selem{role: "TH"}, &selem{role: "TD"}
	tagger := &tagger{builder: builder, leafText: map[string]expectedText{
		"head": {text: "Mix", caps: []bool{false, true, true}},
		"data": {text: "5"},
	}}
	painted := []paintedGlyph{{text: "M"}, {text: "I"}, {text: "X"}, {text: "7"}, {text: "5"}, {text: "x"}}
	leaves := []string{"head", "", "", "", "data", ""}
	decided := []bool{true, false, false, false, true, false}
	if given := tagger.completeLeafText(painted, leaves, decided); given != 2 {
		t.Fatalf("gave %d glyphs, want 2", given)
	}
	if want := []string{"head", "head", "head", "", "data", ""}; !slices.Equal(leaves, want) {
		t.Fatalf("leaves %q, want %q", leaves, want)
	}
	if !decided[1] || !decided[2] || decided[3] {
		t.Fatalf("decided %v", decided)
	}
}

// The model's text has no hyphens (the check drops them from both sides), so a URL's hyphen the page
// paints does not stop the rest rule: a paragraph's last "s" after "coref-diff" (papers6 1334) joins it.
func TestCompleteLeafTextSkipsPaintedHyphens(t *testing.T) {
	builder := newBuilder(&document{})
	builder.leaves["note"] = &selem{role: "P"}
	tagger := &tagger{builder: builder, leafText: map[string]expectedText{"note": {text: "corefdiffs"}}}
	var painted []paintedGlyph
	var leaves []string
	var decided []bool
	for _, text := range []string{"c", "o", "r", "e", "f", "-", "d", "i", "f", "f", "s"} {
		painted = append(painted, paintedGlyph{text: text})
		leaves = append(leaves, "note")
		decided = append(decided, true)
	}
	leaves[10], decided[10] = "", false
	if given := tagger.completeLeafText(painted, leaves, decided); given != 1 || leaves[10] != "note" || !decided[10] {
		t.Fatalf("gave %d glyphs, last glyph %q", given, leaves[10])
	}
}
