package pdftag

import (
	"slices"
	"testing"
)

func noticeTagger(glyphs ...string) *tagger {
	t := &tagger{painted: map[int][]paintedGlyph{}, binding: &binding{leafOf: map[glyphRef]string{}}}
	for _, text := range glyphs {
		t.painted[noticePage] = append(t.painted[noticePage], paintedGlyph{text: text})
	}
	return t
}

func TestANoticeTakesItsGlyphsWithItsHyphens(t *testing.T) {
	tagger := noticeTagger("x", "A", "-", "1", "\u00a9", "fi", "7")
	if got := tagger.openGlyphs(foldNotice("a-1")); !slices.Equal(got, []int{1, 2, 3}) {
		t.Errorf("glyphs %v", got)
	}
	if got := tagger.openGlyphs(foldNotice("\u00a9 fi")); !slices.Equal(got, []int{4, 5}) {
		t.Errorf("glyphs %v", got)
	}
}

// The glyphs of the text are not a notice's, and a notice that other words interrupt is not read in part.
func TestANoticeTakesNoGlyphsOfTheText(t *testing.T) {
	tagger := noticeTagger("A", "1", "A", "x", "1")
	tagger.binding.leafOf[glyphRef{noticePage, 0}] = "title"
	if got := tagger.openGlyphs(foldNotice("A1")); got != nil {
		t.Errorf("glyphs %v", got)
	}
}

func TestANoticeKeepsThePrintedCase(t *testing.T) {
	tagger := noticeTagger("s", "e", "t", "-", "L", "A", "T", "E", "X")
	if got := tagger.printedCase("set - LaTeX", []int{0, 1, 2, 3, 4, 5, 6, 7, 8}); got != "set - LATEX" {
		t.Errorf("notice %q", got)
	}
}
