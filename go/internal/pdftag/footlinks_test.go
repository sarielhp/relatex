package pdftag

import (
	"slices"
	"testing"
)

// brokenLink is a tagger with "see Table" at the end of one line and "1 now" on another at (10, 112), all of one paragraph,
// and the Link over "Table".
func brokenLink(t *testing.T) (*tagger, *selem, []paintedGlyph) {
	t.Helper()
	glyphs := slices.Concat(linkLine("see Table", 100, 100), linkLine("1 now", 10, 112))
	tagger := linkTagger(glyphs, sameLeaves(glyphs, "p"), map[string]string{"p": "P"})
	link := tagger.bindLink(1, []bounds{box(glyphs, 4, 5)})
	if link == nil {
		t.Fatal("no Link over the first line")
	}
	return tagger, link, glyphs
}

// TeX's piece over the whole foot of a page adds no words to the link; a piece with words behind the link does.
func TestPieceOverTheWholeLine(t *testing.T) {
	tagger, link, glyphs := brokenLink(t)
	if !tagger.liesOver(1, []bounds{box(glyphs, 0, 9)}, link) {
		t.Fatal("the piece over the line is not the link's")
	}
	if tagger.binding.leafOf[glyphRef{1, 0}] != "p" {
		t.Fatal("the words before the link are in it")
	}
	if tagger.liesOver(1, []bounds{box(glyphs, 9, 1)}, link) {
		t.Fatal("a piece on another line lies over the link")
	}
}

// Brackets at the ends of a slanted run are left to the text where the document's link has none.
func TestSlantedLinkWithoutBrackets(t *testing.T) {
	glyphs := linkLine("[12]", 10, 100)
	if glyphs[0].slanted() {
		t.Fatal("a line along the page is slanted")
	}
	glyphs[0].fall = -2
	if !glyphs[0].slanted() {
		t.Fatal("a glyph that rises is not slanted")
	}
	run := []int{0, 1, 2}
	if got := bareRun(glyphs, run, []string{"12"}); !slices.Equal(got, []int{1, 2}) {
		t.Fatalf("the link's glyphs %v", got)
	}
	for _, words := range [][]string{{"[12"}, {"7"}, nil} {
		if got := bareRun(glyphs, run, words); !slices.Equal(got, run) {
			t.Fatalf("the document's links %q: glyphs %v", words, got)
		}
	}
}
