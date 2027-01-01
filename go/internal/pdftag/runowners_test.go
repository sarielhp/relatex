package pdftag

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/glyphowner"
)

// A box with a literal (a Beamer block's background) flags all its glyphs as of unknown position,
// though nothing moved them: a glyph the font spells otherwise than TeX (slides 0027's ℕ, painted
// as U+FFFD) is still TeX's glyph where it lies at TeX's position (a11y-102). One elsewhere with
// another text is not.
func TestOwnerMatcherUnknownPositionAtTeXsPosition(t *testing.T) {
	page := glyphowner.Page{Number: 1, X: []float64{10, 20, 30}, Y: []float64{40, 40, 40}, Text: []string{"t", "ℕ", "("},
		Leaf: []int{1, 2, 1}}
	painted := []paintedGlyph{{text: "t", baseline: [2]float64{10, 40}}, {text: "�", baseline: [2]float64{20.2, 40}},
		{text: "(", baseline: [2]float64{30, 40}}}
	unknown := map[int]bool{0: true, 1: true, 2: true}
	pairs := (&ownerMatcher{page: page, painted: painted, unknown: unknown}).match()
	if len(pairs) != 3 || pairs[1] != 1 {
		t.Fatalf("pairs %v", pairs)
	}
	moved := &ownerMatcher{page: page, painted: []paintedGlyph{{text: "�", baseline: [2]float64{80, 90}}}, unknown: unknown}
	if moved.matches(1, 0) {
		t.Fatal("a glyph away from TeX's position with another text matched")
	}
}

// A drawn picture's box takes the glyphs painted in it, but not one TeX set outside every
// literal-drawn box that the owners give another leaf than the picture's host: papers 0097's caption,
// pulled up into its TikZ picture's box by \vspace{-20pt}, read back as part of the Figure (a11y-106).
func TestDrawnPictureLeavesTheGlyphsOwnedElsewhere(t *testing.T) {
	owners := &glyphowner.Owners{Pictures: []glyphowner.Picture{{Node: "fig", Page: 1, Box: [4]float64{100, 662, 150, 692}}}}
	inside := [2]float64{110, 680}
	tagger := &tagger{owners: owners,
		builder:      &builder{leaves: map[string]*selem{"fig": {role: "Figure", leaf: "fig"}}, hosts: map[string]string{"fig": "host"}},
		painted:      map[int][]paintedGlyph{1: {{text: "a", baseline: inside}, {text: "b", baseline: inside}, {text: "c", baseline: inside}}},
		placedOwners: map[glyphRef]string{{1, 1}: "caption", {1, 2}: "host"}}
	frame := pageFrame{box: [4]float64{0, 0, 612, 792}}
	pictures := tagger.pagePictures(1, frame)
	page := &prepared{number: 1, mapper: &glyphMapper{mapping: []int{0, 1, 2}, frame: frame}}
	for ordinal, want := range []string{"fig", "", "fig"} {
		if got := tagger.glyphPicture(page, pictures, ordinal); got != want {
			t.Errorf("glyph %d: picture %q, want %q", ordinal, got, want)
		}
	}
}

// The owners name a block cut at its tables, not its runs (papers5 1333's panel labels between four
// tables): the glyphs no cell took are shared out to the text runs in TeX's order, each to the run it
// continues; a hyphen continues the current run, and a glyph that continues none stays open.
func TestShareRunsInTeXOrder(t *testing.T) {
	tagger := &tagger{builder: &builder{textRuns: map[string][]string{"b": {"b#r0", "b#r2"}}},
		leafText: map[string]expectedText{"b#r0": {text: "(a)Ov"}, "b#r2": {text: "(b)Pa"}}}
	texts := []string{"(", "b", ")", "P", "a", "(", "a", ")", "O", "v", "-", "Z", "1"}
	painted := make([]paintedGlyph, len(texts))
	pairs := map[int]int{}
	blocks := make([]string, len(texts))
	for index, text := range texts {
		painted[index] = paintedGlyph{text: text}
		blocks[index] = "b"
		// The second label is painted first; TeX shipped it second.
		pairs[index] = (index + 6) % 11
	}
	pairs[11], pairs[12] = 11, 12
	blocks[12] = ""
	leaves, decided := make([]string, len(texts)), make([]bool, len(texts))
	leaves[12], decided[12] = "cell", true
	tagger.shareRuns(map[string]*runCursor{}, painted, pairs, blocks, leaves, decided)
	want := []string{"b#r2", "b#r2", "b#r2", "b#r2", "b#r2", "b#r0", "b#r0", "b#r0", "b#r0", "b#r0", "b#r0", "", "cell"}
	if !slices.Equal(leaves, want) {
		t.Fatalf("leaves %v, want %v", leaves, want)
	}
	if decided[11] {
		t.Fatal("a glyph that continues no run was decided")
	}
}

// runinTagger is a tagger whose builder knows p as a bare run-in paragraph (title span, then
// body), with the given model texts for its title and body runs: shareRuns then arms the
// title-to-body hand-on for p, and for no other block.
func runinTagger(title, body string) *tagger {
	paragraph := node{ID: "p", Type: "paragraph", Content: []contentItem{{Type: "text"}, {Type: "text"}}}
	paragraph.Semantics.Runin, paragraph.Semantics.TitleSpans = true, 1
	b := newBuilder(&document{Root: "p", Nodes: map[string]node{"p": paragraph}})
	b.textRuns["p"] = []string{"p#r0", "p#r1"}
	return &tagger{builder: b, leafText: map[string]expectedText{"p#r0": {text: title}, "p#r1": {text: body}}}
}

// shareGlyphs shares texts, painted in the given order, among block's runs and returns the leaves.
func shareGlyphs(t *testing.T, tagger *tagger, block string, texts []string) ([]string, []bool) {
	t.Helper()
	painted := make([]paintedGlyph, len(texts))
	blocks := make([]string, len(texts))
	pairs := map[int]int{}
	for index, text := range texts {
		painted[index] = paintedGlyph{text: text}
		blocks[index] = block
		pairs[index] = index
	}
	leaves, decided := make([]string, len(texts)), make([]bool, len(texts))
	tagger.shareRuns(map[string]*runCursor{}, painted, pairs, blocks, leaves, decided)
	return leaves, decided
}

// A run-in paragraph's bare-owner glyphs (papers6 0485, 0584) are shared between its title run
// and its body run in TeX's order: the title read whole hands on to the body's first glyph, a
// hyphen at the end of the title continues the title, and a glyph that continues neither run is
// refused (left open), never given to a run it does not spell.
func TestShareRunsRuninTitleThenBody(t *testing.T) {
	tagger := runinTagger("Title:", "Bodytext")
	texts := []string{"T", "i", "t", "l", "e", ":", "-", "B", "o", "d", "y", "Z"}
	painted := make([]paintedGlyph, len(texts))
	blocks := make([]string, len(texts))
	pairs := map[int]int{}
	for index, text := range texts {
		painted[index] = paintedGlyph{text: text}
		blocks[index] = "p"
		pairs[index] = index
	}
	leaves, decided := make([]string, len(texts)), make([]bool, len(texts))
	tagger.shareRuns(map[string]*runCursor{}, painted, pairs, blocks, leaves, decided)
	want := []string{"p#r0", "p#r0", "p#r0", "p#r0", "p#r0", "p#r0", "p#r0", "p#r1", "p#r1", "p#r1", "p#r1", ""}
	if !slices.Equal(leaves, want) {
		t.Fatalf("leaves %v, want %v", leaves, want)
	}
	if decided[len(texts)-1] {
		t.Fatal("a glyph that continues no run was decided")
	}
}

// The hand-on is offset 0 only, even for a bare run-in block: a stray "b" after the title reads
// whole does not skip the body's "(" to bind into "(b)Body"; it stays open, and the "(" that
// follows takes the body at offset 0.
func TestShareRunsRuninHandOnOnlyAtOffsetZero(t *testing.T) {
	leaves, decided := shareGlyphs(t, runinTagger("Title:", "(b)Body"), "p",
		[]string{"T", "i", "t", "l", "e", ":", "b", "(", "b", ")", "B", "o", "d", "y"})
	want := []string{"p#r0", "p#r0", "p#r0", "p#r0", "p#r0", "p#r0", "", "p#r1", "p#r1", "p#r1", "p#r1", "p#r1", "p#r1", "p#r1"}
	if !slices.Equal(leaves, want) {
		t.Fatalf("leaves %v, want %v", leaves, want)
	}
	if decided[6] {
		t.Fatal("the stray glyph after the title was bound into the body past its first character")
	}
}

// An ordinary block cut at its tables (no run-in title) binds exactly as before: a stray "b"
// after the first run reads whole stays open instead of skipping "(" into the next run
// "(b)Pa", and the label that follows binds to that run from its first character.
func TestShareRunsTableCutStrayGlyphStaysOpen(t *testing.T) {
	tagger := &tagger{builder: &builder{textRuns: map[string][]string{"b": {"b#r0", "b#r2"}}},
		leafText: map[string]expectedText{"b#r0": {text: "(a)Ov"}, "b#r2": {text: "(b)Pa"}}}
	leaves, decided := shareGlyphs(t, tagger, "b",
		[]string{"(", "a", ")", "O", "v", "b", "(", "b", ")", "P", "a"})
	want := []string{"b#r0", "b#r0", "b#r0", "b#r0", "b#r0", "", "b#r2", "b#r2", "b#r2", "b#r2", "b#r2"}
	if !slices.Equal(leaves, want) {
		t.Fatalf("leaves %v, want %v", leaves, want)
	}
	if decided[5] {
		t.Fatal("the stray glyph after the first run was bound into the next run past its first character")
	}
}

// A glyph that mismatches the model mid-title (model "Title:", printed "Titel:") is not read
// back as the title: the misplaced "l" continues no run and stays open, so the title's read-back
// text differs from the model and the order check reports it (pdfua.unfaithful) instead of
// passing on a title taken from the body or completed by skipping into the next run.
func TestShareRunsRuninMismatchedTitleGlyph(t *testing.T) {
	texts := []string{"T", "i", "t", "e", "l", ":", "B", "o", "d", "y"}
	leaves, decided := shareGlyphs(t, runinTagger("Title:", "Body"), "p", texts)
	want := []string{"p#r0", "p#r0", "p#r0", "p#r0", "", "p#r0", "p#r1", "p#r1", "p#r1", "p#r1"}
	if !slices.Equal(leaves, want) {
		t.Fatalf("leaves %v, want %v", leaves, want)
	}
	readBack := ""
	for index, leaf := range leaves {
		if leaf == "p#r0" {
			readBack += texts[index]
		}
	}
	if readBack == "Title:" {
		t.Fatalf("the mismatched title read back equal to the model (%q)", readBack)
	}
	if decided[4] {
		t.Fatal("the mismatching glyph was decided to a run")
	}
}

// A small capital's glyph names the capital: it continues the run's lower-case word (papers6 0369, papers5 1246).
func TestShareRunsSmallCapitals(t *testing.T) {
	cursor := &runCursor{runs: []string{"p"}, texts: [][]rune{[]rune("(enemies)but")},
		caps: [][]bool{{false, true, true, true, true, true, true, true, false, false, false, false}}}
	for _, glyph := range "(ENEMIES)but" {
		if leaf := cursor.take([]rune{glyph}); leaf != "p" {
			t.Fatalf("glyph %c at %d left open", glyph, cursor.at)
		}
	}
	if cursor.take([]rune("B")) != "" {
		t.Fatal("a capital matched outside small capitals")
	}
}

// times paints "ń" as the accent and then the letter; the run holds the one letter (papers6 1491).
func TestTakeAccented(t *testing.T) {
	painted := []paintedGlyph{
		{text: "\u00b4", baseline: [2]float64{10, 100}, advance: 3.7},
		{text: "n", baseline: [2]float64{9.1, 100}, advance: 5.6},
		{text: "s", baseline: [2]float64{14.7, 100}, advance: 4.3},
	}
	cursor := &runCursor{runs: []string{"r"}, texts: [][]rune{[]rune("ci\u0144ski")}, caps: [][]bool{nil}, at: 2}
	if leaf := cursor.takeAccented(painted, 0); leaf != "r" || cursor.at != 3 {
		t.Fatalf("took %q to %d", leaf, cursor.at)
	}
	if leaf := cursor.takeAccented(painted, 2); leaf != "" {
		t.Fatalf("a letter alone is no accent: %q", leaf)
	}
}
