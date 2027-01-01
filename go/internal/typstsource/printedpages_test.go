package typstsource

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/glyphowner"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// The glyph owners give the pages each node was printed on, in page order and once a page; a
// directory without them, or none, gives no record.
func TestPrintedPagesFromGlyphOwners(t *testing.T) {
	directory := t.TempDir()
	owners := &glyphowner.Owners{SchemaVersion: glyphowner.Version, Leaves: []string{"m1", "p1"}, Pages: []glyphowner.Page{
		{Number: 3, X: []float64{1, 2, 3}, Y: []float64{1, 1, 2}, Text: []string{"a", "b", "c"}, Leaf: []int{2, 1, 1}},
		{Number: 4, X: []float64{1, 2}, Y: []float64{1, 2}, Text: []string{"d", "e"}, Leaf: []int{1, 0}},
	}, Pictures: []glyphowner.Picture{{Node: "img", Page: 3, Box: [4]float64{0, 0, 10, 4}}}}
	if err := glyphowner.Write(filepath.Join(directory, glyphowner.File), owners); err != nil {
		t.Fatal(err)
	}
	pages := printedPages(directory)
	if !slices.Equal(pages.Of("m1"), []int{3, 4}) || !slices.Equal(pages.Of("p1"), []int{3}) || pages.Of("x") != nil {
		t.Errorf("printedPages = %v, want m1 on 3 and 4, p1 on 3", pages)
	}
	// A node's top is its highest baseline on its first page: p1's glyphs stand at 1 and 2 on page 3,
	// m1's at 1 on page 3 and 4 (its page 4 glyph does not count, nor would a higher one there).
	if page, top, ok := pages.Top("p1"); !ok || page != 3 || top != 1 {
		t.Errorf("Top(p1) = %d %v %v, want page 3 at 1", page, top, ok)
	}
	if page, top, ok := pages.Top("m1"); !ok || page != 3 || top != 1 {
		t.Errorf("Top(m1) = %d %v %v, want page 3 at 1", page, top, ok)
	}
	if _, _, ok := pages.Top("x"); ok {
		t.Error("Top of an unprinted node is recorded")
	}
	if glyphs := pages.Glyphs("p1"); !slices.Equal(glyphs, []pagesetup.Glyph{{Page: 3, X: 1, Y: 1, Text: "a"}}) {
		t.Errorf("Glyphs(p1) = %v, want its glyph on page 3", glyphs)
	}
	if glyphs := pages.Glyphs("m1"); !slices.Equal(glyphs, []pagesetup.Glyph{{Page: 3, X: 2, Y: 1, Text: "b"}, {Page: 3, X: 3, Y: 2, Text: "c"}, {Page: 4, X: 1, Y: 1, Text: "d"}}) {
		t.Errorf("Glyphs(m1) = %v, want its glyphs on pages 3 and 4", glyphs)
	}
	if picture, ok := pages.Picture("img"); !ok || picture.Page != 3 || picture.Box != [4]float64{0, 0, 10, 4} {
		t.Errorf("Picture(img) = %v %v, want page 3 box 0 0 10 4", picture, ok)
	}
	if _, ok := pages.Picture("none"); ok {
		t.Error("Picture of an image without one is recorded")
	}
	if got := printedPages(t.TempDir()); got != nil {
		t.Errorf("printedPages without glyph owners = %v, want nil", got)
	}
	if got := printedPages(""); got != nil {
		t.Errorf("printedPages(\"\") = %v, want nil", got)
	}
}

// A node's dominant baseline is the one holding most of its glyphs on its first page (a formula's
// own, not its raised script's), the higher on a tie.
func TestDominantBaselines(t *testing.T) {
	got := dominantBaselines(map[string]map[float64]int{"f": {104: 1, 112: 5}, "g": {120: 2, 118: 2}})
	if got["f"] != 112 || got["g"] != 118 {
		t.Errorf("dominant baselines = %v, want f at 112 and g at 118", got)
	}
	directory := t.TempDir()
	owners := &glyphowner.Owners{SchemaVersion: glyphowner.Version, Leaves: []string{"f"}, Pages: []glyphowner.Page{
		{Number: 2, X: []float64{1, 2, 3}, Y: []float64{104, 112, 112}, Text: []string{"2", "x", "y"}, Leaf: []int{1, 1, 1}},
	}}
	if err := glyphowner.Write(filepath.Join(directory, glyphowner.File), owners); err != nil {
		t.Fatal(err)
	}
	if page, baseline, ok := printedPages(directory).Baseline("f"); !ok || page != 2 || baseline != 112 {
		t.Errorf("Baseline(f) = %d %v %v, want page 2 at 112", page, baseline, ok)
	}
}
