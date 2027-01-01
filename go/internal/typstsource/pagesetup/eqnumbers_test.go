package pagesetup

import (
	"testing"
)

// eqWord builds one layout word at x0..x1 on the given line (y is its box bottom).
func eqWord(text string, x0, x1, y float64, line int) LayoutWord {
	return LayoutWord{Text: text, Line: line, Boxes: [][]float64{{x0, y - 10, x1, y}}}
}

func eqPage(words ...LayoutWord) LayoutPage {
	return LayoutPage{Width: 595.28, Height: 841.89, Words: words}
}

var eqSetupOneColumn = PageSetup{Width: 595.28, Height: 841.89, Left: 85, Right: 85, Columns: 1}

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
	if tagsOnLeft([]LayoutPage{lonely}, eqSetupOneColumn) {
		t.Errorf("list labels with nothing on their baseline: want no tagsOnLeft")
	}
	// Panel labels are not numbers.
	panels := eqPage(
		eqWord("(a)", 86, 98, 100, 1), eqWord("x", 250, 260, 100, 11),
		eqWord("(b)", 86, 98, 150, 2), eqWord("y", 250, 260, 150, 12),
		eqWord("(c)", 86, 98, 200, 3), eqWord("z", 250, 260, 200, 13),
	)
	if tagsOnLeft([]LayoutPage{panels}, eqSetupOneColumn) {
		t.Errorf("panel letters: want no tagsOnLeft")
	}
	if !tagsOnLeft([]LayoutPage{left}, eqSetupOneColumn) {
		t.Errorf("three left-edge tags alone on their lines: want tagsOnLeft")
	}
	// Fewer than three left-edge tags is not enough evidence: one display's tag (or one
	// with two list labels) keeps the right side.
	one := eqPage(eqWord("(2.1)", 86, 104.5, 100, 1), eqWord("x", 250, 260, 100, 11))
	if tagsOnLeft([]LayoutPage{one}, eqSetupOneColumn) {
		t.Errorf("one left-edge tag beside its display: want no tagsOnLeft")
	}
	// Tags alone at the edge with nothing on their baseline are list labels, not displays.
	two := eqPage(eqWord("(2.1)", 86, 104.5, 100, 1), eqWord("(3.1)", 86, 104.5, 150, 2))
	if tagsOnLeft([]LayoutPage{two}, eqSetupOneColumn) {
		t.Errorf("left-edge list labels with no display baseline: want no tagsOnLeft")
	}
	// A right-tag document with one "(1)" list label at the left edge (alone with no
	// display on its baseline) stays right: one label is not a leqno document.
	listLabel := eqPage(
		eqWord("(1)", 86, 98, 100, 1), eqWord("Item", 110, 140, 100, 11),
		eqWord("(2)", 492, 510.5, 150, 2), eqWord("x", 300, 310, 150, 12),
		eqWord("(3)", 492, 510.5, 200, 3), eqWord("y", 300, 310, 200, 13),
	)
	if tagsOnLeft([]LayoutPage{listLabel}, eqSetupOneColumn) {
		t.Errorf("right-tag document with one left list label: want no tagsOnLeft")
	}
	// Tags over several pages of the first part count together.
	page1 := eqPage(eqWord("(2.1)", 86, 104.5, 100, 1), eqWord("x", 250, 260, 100, 11))
	page2 := eqPage(
		eqWord("(2.2)", 86, 104.5, 150, 2), eqWord("y", 250, 260, 150, 12),
		eqWord("(2.3)", 86, 104.5, 200, 3), eqWord("z", 250, 260, 200, 13),
	)
	if !tagsOnLeft([]LayoutPage{page1, page2}, eqSetupOneColumn) {
		t.Errorf("three left-edge tags over two pages: want tagsOnLeft")
	}
	// TagsLeftInPages reads a short page off the most common line start, over all pages.
	shortPages := []LayoutPage{
		eqPage(eqWord("The", 134, 150, 100, 1), eqWord("(2.1)", 134.5, 150, 120, 2), eqWord("x", 250, 260, 120, 3)),
		eqPage(
			eqWord("(2.2)", 134.5, 150, 150, 4), eqWord("y", 250, 260, 150, 14),
			eqWord("(2.3)", 134.5, 150, 200, 5), eqWord("z", 250, 260, 200, 15),
		),
	}
	if !TagsLeftInPages(shortPages) {
		t.Errorf("short pages with left-edge tags: want TagsLeftInPages")
	}
	if TagsLeftInPages([]LayoutPage{eqPage(eqWord("The", 134, 150, 100, 1))}) {
		t.Errorf("page without a tag: want no TagsLeftInPages")
	}
	// A margin note further left than the block does not become the tag edge: the
	// block's line starts are the common left x.
	marginNote := eqPage(
		eqWord("note", 40, 60, 80, 1),
		eqWord("The", 134, 150, 100, 2), eqWord("text", 152, 170, 100, 3),
		eqWord("(2.1)", 134.5, 150, 120, 4), eqWord("x", 250, 260, 120, 5),
		eqWord("(2.2)", 134.5, 150, 150, 6), eqWord("y", 250, 260, 150, 7),
		eqWord("(2.3)", 134.5, 150, 200, 8), eqWord("z", 250, 260, 200, 9),
	)
	if !TagsLeftInPages([]LayoutPage{marginNote}) {
		t.Errorf("left-edge tags with a margin note further left: want TagsLeftInPages")
	}
	// Right-edge tags stay right even when a margin note is the leftmost ink.
	rightWithNote := eqPage(
		eqWord("note", 40, 60, 80, 1),
		eqWord("The", 134, 150, 100, 2), eqWord("text", 152, 170, 100, 10),
		eqWord("goes", 134, 150, 130, 11), eqWord("on", 152, 170, 130, 12),
		eqWord("here", 134, 150, 160, 13), eqWord("too", 152, 170, 160, 14),
		eqWord("(2.1)", 492, 510.5, 120, 3), eqWord("x", 250, 260, 120, 15),
		eqWord("(2.2)", 492, 510.5, 150, 4), eqWord("y", 250, 260, 150, 16),
		eqWord("(2.3)", 492, 510.5, 200, 5), eqWord("z", 250, 260, 200, 17),
	)
	if TagsLeftInPages([]LayoutPage{rightWithNote}) {
		t.Errorf("right-edge tags with a margin note: want no TagsLeftInPages")
	}
	// The same tags at the right edge are reqno, whatever their line holds.
	right := eqPage(
		eqWord("(2.1)", 492, 510.5, 100, 1),
		eqWord("(3.1)", 492, 510.5, 150, 2),
		eqWord("(3.4)", 492, 510.5, 200, 3),
	)
	if tagsOnLeft([]LayoutPage{right}, eqSetupOneColumn) {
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
	if tagsOnLeft([]LayoutPage{inline}, eqSetupOneColumn) {
		t.Errorf("line-start references followed by their sentence: want no tagsOnLeft")
	}
	gapped := eqPage(
		eqWord("(3.2)", 86, 104.5, 100, 1), eqWord("x", 200, 210, 100, 1),
		eqWord("(3.3)", 86, 104.5, 150, 2), eqWord("y", 200, 210, 150, 2),
		eqWord("(3.4)", 86, 104.5, 200, 3), eqWord("z", 200, 210, 200, 3),
	)
	if !tagsOnLeft([]LayoutPage{gapped}, eqSetupOneColumn) {
		t.Errorf("left tags far from their line's next word: want tagsOnLeft")
	}
	// Parenthetical prose at the left edge is not a tag shape.
	prose := eqPage(
		eqWord("(see", 86, 110, 100, 1),
		eqWord("(3.2),", 86, 112, 150, 2),
		eqWord("(Smith", 86, 115, 200, 3),
	)
	if tagsOnLeft([]LayoutPage{prose}, eqSetupOneColumn) {
		t.Errorf("prose parentheses: want no tagsOnLeft")
	}
	// Two columns: a tag at the second column's left edge counts (papers4/1159's shape).
	twoCol := PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Columns: 2, Gutter: 18}
	second := 49 + twoCol.ColumnWidthPt() + 18
	col2 := eqPage(
		eqWord("(1)", second+1, second+20, 100, 1), eqWord("x", second+90, second+100, 100, 11),
		eqWord("(2)", second+1, second+20, 150, 2), eqWord("y", second+90, second+100, 150, 12),
		eqWord("(3)", 50, 69, 200, 3), eqWord("z", 150, 160, 200, 13),
	)
	if !tagsOnLeft([]LayoutPage{col2}, twoCol) {
		t.Errorf("tags at both columns' left edges: want tagsOnLeft")
	}
	// No words at all (a layout without text, a typed document): the right side stands.
	if tagsOnLeft([]LayoutPage{{Width: 612, Height: 792}}, eqSetupOneColumn) {
		t.Errorf("wordless pages: want no tagsOnLeft")
	}
	if tagsOnLeft(nil, PageSetup{}) {
		t.Errorf("no pages and no setup: want no tagsOnLeft")
	}
}

// The pages decide the side of the numbers, not TeX's switch, which says nothing of a number set by hand with \eqno or
// \leqno; too few numbers leave the switch's side.
func TestPrintedTagSide(t *testing.T) {
	page := func(from, to float64, count int) LayoutData {
		words := []LayoutWord{}
		for line := 1; line <= count; line++ {
			y := float64(100 + 50*line)
			words = append(words, eqWord("(1."+string(rune('0'+line))+")", from, to, y, line), eqWord("x", 250, 260, y, 10+line))
		}
		return LayoutData{First: []LayoutPage{eqPage(words...)}}
	}
	atLeft, atRight := eqSetupOneColumn, eqSetupOneColumn
	atLeft.TagsLeft = true
	for name, test := range map[string]struct {
		data  LayoutData
		setup PageSetup
		want  bool
	}{
		"numbers at the right edge": {page(491, 509.5, 3), atLeft, false},
		"numbers at the left edge":  {page(86, 104.5, 3), atRight, true},
		"numbers in the text":       {page(300, 318.5, 3), atLeft, true},
		"two at the right edge":     {page(491, 509.5, 2), atLeft, true},
	} {
		if got := test.data.withPrintedTagSide(test.setup, 0).TagsLeft; got != test.want {
			t.Errorf("%s: numbers on the left = %v, want %v", name, got, test.want)
		}
	}
}
