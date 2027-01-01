package assets

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestPlotDotsAreTheStopsOfADrawingFace(t *testing.T) {
	line := func(text, font string, size, y float64) []pictureGlyph {
		glyphs := []pictureGlyph{}
		for at, character := range strings.Split(text, "") {
			matrix := [6]float64{size, 0, 0, -size, float64(at), y}
			glyphs = append(glyphs, pictureGlyph{node: &rxNode{}, text: character, font: font, matrix: matrix})
		}
		return glyphs
	}
	// The run makes the 5 pt stop a drawing one; a lone 10 pt stop is a drawing's too, "B." prints.
	glyphs := slices.Concat(line("....", "cmr5", 5, 0), line("B.", "cmr10", 10, 1), line(".", "cmr10", 10, 2))
	got := slices.Sorted(maps.Keys(plotDots(glyphs)))
	if want := []int{0, 1, 2, 3, 6}; !slices.Equal(got, want) {
		t.Fatalf("plot dots %v, want %v", got, want)
	}
	if ellipsis := plotDots(line("A...", "cmr10", 10, 0)); len(ellipsis) != 0 {
		t.Fatalf("an ellipsis prints, got %v", ellipsis)
	}
}
