package typstinline

import (
	"testing"

	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// papers6/0519: a set broken with \linebreak is two formulas, split at the printed comma.
func TestBrokenAsPrintedSplitsAtThePrintedLineEnd(t *testing.T) {
	at := func(x, y float64, text string) pagesetup.Glyph {
		return pagesetup.Glyph{Page: 1, X: x, Y: y, Text: text}
	}
	glyphs := []pagesetup.Glyph{at(300, 100, "{"), at(400, 100, "a"), at(405, 100, ","), at(450, 100, "b"),
		at(455, 100, ","), at(100, 112, "c"), at(110, 112, "}")}
	got := brokenAsPrinted(glyphs, "{ a , b , c }")
	if want := "${ a , b ,$ $c }$"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := brokenAsPrinted(glyphs[:5], "{ a , b , c }"); got != "${ a , b , c }$" {
		t.Errorf("one printed line: %q", got)
	}
	if got := brokenAsPrinted(glyphs, "a , b , c"); got != "$a , b , c$" {
		t.Errorf("outside braces Typst breaks by itself: %q", got)
	}
}
