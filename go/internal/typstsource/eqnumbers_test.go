package typstsource

import (
	"strings"
	"testing"
)

// eqWord builds one layout word at x0..x1 on the given line (y is its box bottom).
func eqWord(text string, x0, x1, y float64, line int) layoutWord {
	return layoutWord{Text: text, Line: line, Boxes: [][]float64{{x0, y - 10, x1, y}}}
}

func eqPage(words ...layoutWord) layoutPage {
	return layoutPage{Width: 595.28, Height: 841.89, Words: words}
}

var eqSetupOneColumn = pageSetup{width: 595.28, height: 841.89, left: 85, right: 85, columns: 1}

func TestTagsOnLeft(t *testing.T) {
	// Three tags alone on their display lines at the text block's left edge (papers6/0785):
	// the first word of the line, at the edge, nothing follows it on the line.
	left := eqPage(
		eqWord("(2.1)", 86, 104.5, 100, 1), eqWord("x", 250, 260, 100, 11),
		eqWord("(3.1)", 86, 104.5, 150, 2), eqWord("y", 250, 260, 150, 12),
		eqWord("(3.4)", 86, 104.5, 200, 3), eqWord("z", 250, 260, 200, 13),
	)
	// A label alone at the edge with no display beside it (an enumerate item, a caption)
	// is no equation number.
	lonely := eqPage(
		eqWord("(1)", 86, 98, 100, 1), eqWord("(2)", 86, 98, 150, 2), eqWord("(3)", 86, 98, 200, 3),
	)
	if tagsOnLeft([]layoutPage{lonely}, eqSetupOneColumn) {
		t.Errorf("list labels with nothing on their baseline: want no tagsOnLeft")
	}
	// Panel labels are not numbers.
	panels := eqPage(
		eqWord("(a)", 86, 98, 100, 1), eqWord("x", 250, 260, 100, 11),
		eqWord("(b)", 86, 98, 150, 2), eqWord("y", 250, 260, 150, 12),
		eqWord("(c)", 86, 98, 200, 3), eqWord("z", 250, 260, 200, 13),
	)
	if tagsOnLeft([]layoutPage{panels}, eqSetupOneColumn) {
		t.Errorf("panel letters: want no tagsOnLeft")
	}
	if !tagsOnLeft([]layoutPage{left}, eqSetupOneColumn) {
		t.Errorf("three left-edge tags alone on their lines: want tagsOnLeft")
	}
	// Two such tags are not yet evidence.
	two := eqPage(eqWord("(2.1)", 86, 104.5, 100, 1), eqWord("(3.1)", 86, 104.5, 150, 2))
	if tagsOnLeft([]layoutPage{two}, eqSetupOneColumn) {
		t.Errorf("two left-edge tags: want no tagsOnLeft (below the evidence bar)")
	}
	// The same tags at the right edge are reqno, whatever their line holds.
	right := eqPage(
		eqWord("(2.1)", 492, 510.5, 100, 1),
		eqWord("(3.1)", 492, 510.5, 150, 2),
		eqWord("(3.4)", 492, 510.5, 200, 3),
	)
	if tagsOnLeft([]layoutPage{right}, eqSetupOneColumn) {
		t.Errorf("right-edge tags: want no tagsOnLeft")
	}
	// An inline reference at a wrapped line's start is followed at once by the next word:
	// word spacing, not a display's gap, so it is no tag evidence. A display whose tag is
	// far from its formula words on the same recorded line still counts.
	inline := eqPage(
		eqWord("(3.2)", 86, 104.5, 100, 1), eqWord("shows", 108, 130, 100, 1),
		eqWord("(3.2)", 86, 104.5, 150, 2), eqWord("shows", 108, 130, 150, 2),
		eqWord("(3.2)", 86, 104.5, 200, 3), eqWord("shows", 108, 130, 200, 3),
	)
	if tagsOnLeft([]layoutPage{inline}, eqSetupOneColumn) {
		t.Errorf("line-start references followed by their sentence: want no tagsOnLeft")
	}
	gapped := eqPage(
		eqWord("(3.2)", 86, 104.5, 100, 1), eqWord("x", 200, 210, 100, 1),
		eqWord("(3.3)", 86, 104.5, 150, 2), eqWord("y", 200, 210, 150, 2),
		eqWord("(3.4)", 86, 104.5, 200, 3), eqWord("z", 200, 210, 200, 3),
	)
	if !tagsOnLeft([]layoutPage{gapped}, eqSetupOneColumn) {
		t.Errorf("left tags far from their line's next word: want tagsOnLeft")
	}
	// Parenthetical prose at the left edge is not a tag shape.
	prose := eqPage(
		eqWord("(see", 86, 110, 100, 1),
		eqWord("(3.2),", 86, 112, 150, 2),
		eqWord("(Smith", 86, 115, 200, 3),
	)
	if tagsOnLeft([]layoutPage{prose}, eqSetupOneColumn) {
		t.Errorf("prose parentheses: want no tagsOnLeft")
	}
	// Two columns: a tag at the second column's left edge counts (papers4/1159's shape).
	twoCol := pageSetup{width: 612, height: 792, left: 49, right: 49, columns: 2, gutter: 18}
	second := 49 + twoCol.columnWidthPt() + 18
	col2 := eqPage(
		eqWord("(1)", second+1, second+20, 100, 1), eqWord("x", second+90, second+100, 100, 11),
		eqWord("(2)", second+1, second+20, 150, 2), eqWord("y", second+90, second+100, 150, 12),
		eqWord("(3)", 50, 69, 200, 3), eqWord("z", 150, 160, 200, 13),
	)
	if !tagsOnLeft([]layoutPage{col2}, twoCol) {
		t.Errorf("tags at both columns' left edges: want tagsOnLeft")
	}
	// No words at all (a layout without text, a typed document): the right side stands.
	if tagsOnLeft([]layoutPage{{Width: 612, Height: 792}}, eqSetupOneColumn) {
		t.Errorf("wordless pages: want no tagsOnLeft")
	}
	if tagsOnLeft(nil, pageSetup{}) {
		t.Errorf("no pages and no setup: want no tagsOnLeft")
	}
}

func TestTagsLeftSettings(t *testing.T) {
	left := &exporter{page: pageSetup{width: 595.28, height: 841.89, left: 85, right: 85, columns: 1, tagsLeft: true}}
	if got := left.tagClearance(); !strings.Contains(got, "#align(left)[#tag]") {
		t.Errorf("leqno tagClearance does not align the dropped tag left:\n%s", got)
	}
	if got := left.settings(); !strings.Contains(got, "#set math.equation(number-align: start)") {
		t.Errorf("leqno settings lack number-align: start:\n%s", got)
	}
	right := &exporter{page: eqSetupOneColumn}
	if got := right.tagClearance(); !strings.Contains(got, "#align(right)[#tag]") {
		t.Errorf("reqno tagClearance changed:\n%s", got)
	}
	if got := right.settings(); strings.Contains(got, "number-align") {
		t.Errorf("reqno settings gained a number-align:\n%s", got)
	}
}

func TestMergedRowTextSides(t *testing.T) {
	cells := func() []string { return []string{"x", "= y"} }
	right := &exporter{page: eqSetupOneColumn}
	tagged, plain := right.mergedRowText(cells(), "(1)", newBracketQuoter())
	if tagged != `x & = y & #h(pad) "(1)"` || plain != `x & = y` {
		t.Errorf("right merged row = %q / %q", tagged, plain)
	}
	left := &exporter{page: pageSetup{tagsLeft: true}}
	tagged, plain = left.mergedRowText(cells(), "(1)", newBracketQuoter())
	if tagged != `"(1)" & #h(pad) x & = y` || plain != `x & = y` {
		t.Errorf("left merged row = %q / %q", tagged, plain)
	}
	// An empty row keeps only its tag on the left (no dangling pad cell).
	tagged, _ = left.mergedRowText([]string{""}, "(1)", newBracketQuoter())
	if tagged != `"(1)"` {
		t.Errorf("left empty merged row = %q", tagged)
	}
	// The qed mark opposite a left tag keeps the right margin without the tag-width inset.
	tag := "(1)"
	if got := qedEquation("E", "Q", &tag, false); !strings.Contains(got, "dx:") {
		t.Errorf("reqno qedEquation loses its tag inset: %s", got)
	}
	if got := qedEquation("E", "Q", &tag, true); strings.Contains(got, "dx:") || !strings.Contains(got, "#place(right + horizon)[Q]") {
		t.Errorf("leqno qedEquation should place the mark at the right margin plainly: %s", got)
	}
}
