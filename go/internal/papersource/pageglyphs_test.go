package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// A line "ab-" of the text with the hyphen TeX made, a picture's own letter, a letter at a place TeX does not know, a page
// number in the furniture, and a letter the records tell nothing of.
func TestNeighbourGlyphsAreTheTextsAndTheFurnitures(t *testing.T) {
	const pt = 65_536
	page := glyphMapPage{Page: 3, Metrics: map[string][]int64{"1:97": {5 * pt, 7 * pt, 2 * pt}}, Matrices: map[string]any{"2": []any{}}}
	g := &page.Glyphs
	g.Text = []string{"a", "b", "-", "p", "u", "9", "x"}
	g.DX, g.DY = []int64{100 * pt, 5 * pt, 5 * pt, 5 * pt, 5 * pt, 5 * pt, 5 * pt}, []int64{200 * pt, 0, 0, 0, 0, 100 * pt, 0}
	g.Owner, g.Slot = []int64{4, 4, 0, 5, 4, 8, 0}, []int64{1, 2, 0, 1, 2, 1, 0}
	g.Flags, g.Picture = []int64{0, 0, 2, 0, unknownPosition, 0, 0}, []int64{0, 0, 0, 1, 0, 0, 0}
	g.Font, g.Char, g.EX = slices.Repeat([]int64{1}, 7), slices.Repeat([]int64{97}, 7), make([]int64, 7)
	g.BoxEntity = []int64{1, 1, 1, 1, 1, 2, 1}
	s := &Source{slotBlocks: map[reading.SlotKey]string{{Owner: 4, Slot: 1, Page: 3}: "b1", {Owner: 4, Slot: 2, Page: 3}: "b1",
		{Owner: 5, Slot: 1, Page: 3}: "b1"}}
	glyphs := s.neighbourGlyphs(page, furnitureBoxes([]printtree.Entity{{ID: 1, Type: "caption"}, {ID: 2, Type: "furniture"}}))
	var neighbours []string
	for at, glyph := range glyphs {
		if glyph.Neighbour {
			neighbours = append(neighbours, g.Text[at])
		}
	}
	if want := []string{"a", "b", "-", "9"}; !slices.Equal(neighbours, want) {
		t.Errorf("neighbours = %v, want %v", neighbours, want)
	}
	if box := glyphs[0].Box; box != [4]float64{99.63, 192.28, 104.61, 201.25} {
		t.Errorf("box = %v", box)
	}
	if box := glyphs[1].Box; box[2]-box[0] < 13 || box[3]-box[1] < 13 {
		t.Errorf("a glyph under a transform reaches %v", box)
	}
}
