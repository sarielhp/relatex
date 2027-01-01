package papersource

import (
	"fmt"
	"strconv"

	"github.com/sarielhp/relatex/internal/assets"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// brokenLineHyphen is the glyph map's flag for the hyphen TeX made where it broke a line; it has no flow item.
const brokenLineHyphen = 2

// pageGlyphs reads the glyphs of the pages asked for, for the pictures cut out of them: a glyph is a neighbour of the
// pictures when TeX set it outside every picture and it went into a block of the reading or is the page's furniture.
// A glyph the records tell nothing of stays with the picture it is painted in. nil when the build has no glyph map.
func (s *Source) pageGlyphs(pages map[int64]bool) (map[int64][]assets.PageGlyph, error) {
	if _, inventoried := s.manifest[s.streamPath+".glyphs.jsonl"]; !inventoried || s.slotBlocks == nil {
		return nil, nil
	}
	entities, err := s.printTree()
	if err != nil {
		return nil, err
	}
	furniture := furnitureBoxes(entities)
	glyphs := map[int64][]assets.PageGlyph{}
	_, err = s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		if number := int64(page.Page); pages[number] && len(page.Glyphs.Picture) == len(page.Glyphs.Text) {
			glyphs[number] = s.neighbourGlyphs(page, furniture)
		}
		return len(glyphs) < len(pages), nil
	})
	return glyphs, err
}

// furnitureBoxes are the print tree's boxes of page furniture (running heads and feet, page numbers).
func furnitureBoxes(entities []printtree.Entity) map[int64]bool {
	boxes := map[int64]bool{}
	for index := range entities {
		if entities[index].Type == "furniture" {
			boxes[entities[index].ID] = true
		}
	}
	return boxes
}

// neighbourGlyphs are a page's glyphs with their places, each told apart from the pictures' own.
func (s *Source) neighbourGlyphs(page glyphMapPage, furniture map[int64]bool) []assets.PageGlyph {
	g, boxes := page.Glyphs, boxColumn(page)
	glyphs := make([]assets.PageGlyph, len(g.Text))
	x, y := int64(0), int64(0)
	for at := range glyphs {
		x, y = x+g.DX[at], y+g.DY[at]
		_, read := s.slotBlocks[reading.SlotKey{Owner: g.Owner[at], Slot: g.Slot[at], Page: int64(page.Page)}]
		glyphs[at] = assets.PageGlyph{X: bigPoints(x), Y: bigPoints(y), Box: glyphBox(page, at, x, y),
			Neighbour: g.Picture[at] == 0 && g.Flags[at]&unknownPosition == 0 && (read || furniture[boxes[at]])}
		if at > 0 && glyphs[at-1].Neighbour && g.Owner[at] == 0 && g.Picture[at] == 0 && g.Flags[at]&brokenLineHyphen != 0 {
			glyphs[at].Neighbour = true
		}
	}
	return glyphs
}

// glyphBox is a glyph's box (left, top, right, bottom in bp from the top-left corner) by its font's metrics; a glyph under
// a transform has the square around its origin that its size reaches.
func glyphBox(page glyphMapPage, at int, x, y int64) [4]float64 {
	g := page.Glyphs
	metric := page.Metrics[fmt.Sprintf("%d:%d", g.Font[at], g.Char[at])]
	if len(metric) != 3 {
		metric = []int64{0, 0, 0}
	}
	left, top, right, bottom := x, y-metric[1], x+metric[0], y+metric[2]
	if _, transformed := page.Matrices[strconv.Itoa(at+1)]; transformed {
		reach := max(metric[0], metric[1], metric[2])
		left, top, right, bottom = x-reach, y-reach, x+reach, y+reach
	}
	return [4]float64{bigPoints(left), bigPoints(top), bigPoints(right), bigPoints(bottom)}
}
