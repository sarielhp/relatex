package papersource

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// markArrayRows records how far apart TeX printed the rows of the arrays in the document's formulas (mathml.ReadArrayRows), and in
// what size it printed their framed boxes (mathml.ReadFrameSizes), from the glyph map: the collector's MathML does not say it.
func (s *Source) markArrayRows(document *paperdoc.Document) error {
	if _, ok := s.manifest[s.streamPath+".glyphs.jsonl"]; !ok {
		return nil
	}
	if _, ok := s.manifest[artifacts.Canonical(s.streamPath)]; !ok {
		return nil
	}
	owners := formulaNodes(document, s.retention)
	read := map[int64]bool{}
	for formula, nodes := range owners.nodes {
		read[formula] = slices.ContainsFunc(nodes, func(node *paperdoc.Node) bool { return mathml.HasArray(*node.MathML) || mathml.HasFrame(*node.MathML) })
	}
	glyphs := map[int64][]mathml.PrintedGlyph{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		addPrintedGlyphs(page, func(formula int64) (int64, bool) {
			owner, ok := owners.of(formula)
			return owner, ok && read[owner]
		}, glyphs)
		return true, nil
	})
	if err != nil || len(glyphs) == 0 {
		return err
	}
	body := stylemodel.BaseSize(document.Map())
	for formula, printed := range glyphs {
		for _, node := range owners.nodes[formula] {
			if rows := mathml.ReadArrayRows(mathml.ParsePaper(*node.MathML), printed); len(rows) > 0 {
				node.ArrayRows = rows
			}
			if frames := mathml.ReadFrameSizes(mathml.ParsePaper(*node.MathML), printed, body); len(frames) > 0 {
				node.FrameSizes = frames
			}
		}
	}
	return nil
}

// addPrintedGlyphs adds a page's characters to the formulas that own them, in shipout order, those inside a picture left out. The
// glyph map has the places on the page, and the sizes of the font: a table in \resizebox prints them smaller (papers4/1066). SizeSP stays the font's.
func addPrintedGlyphs(page glyphMapPage, owner func(formula int64) (int64, bool), glyphs map[int64][]mathml.PrintedGlyph) {
	g := page.Glyphs
	var x, y int64
	for at := range min(len(g.Font), len(g.Char), len(g.Text), len(g.DX), len(g.DY), len(g.Formula), len(g.Flags)) {
		x, y = x+g.DX[at], y+g.DY[at]
		if g.Formula[at] == 0 || at < len(g.Picture) && g.Picture[at] != 0 {
			continue
		}
		formula, wanted := owner(g.Formula[at])
		if !wanted {
			continue
		}
		font := page.Fonts[strconv.FormatInt(g.Font[at], 10)]
		size := page.Metrics[fmt.Sprintf("%d:%d", g.Font[at], g.Char[at])]
		if len(size) != 3 || font.Size <= 0 {
			continue
		}
		across, down := page.drawnScale(at)
		glyphs[formula] = append(glyphs[formula], mathml.PrintedGlyph{Text: g.Text[at], Page: int64(page.Page), Y: geometry.SPToBP(float64(y)),
			Height: geometry.SPToBP(down * float64(size[1])), Depth: geometry.SPToBP(down * float64(size[2])), Size: geometry.SPToBP(down * float64(font.Size)), SizeSP: font.Size,
			Left: geometry.SPToBP(float64(x)), Right: geometry.SPToBP(float64(x) + float64(across*float64(size[0]))),
			Unplaced: g.Flags[at]&unknownPosition != 0})
	}
}

// drawnScale is how much wider and higher a glyph is printed than its font has it: 1 and 1 for one that is turned, slanted or mirrored.
func (p *glyphMapPage) drawnScale(at int) (across, down float64) {
	matrix, ok := p.matrix(at)
	if !ok || matrix[1] != 0 || matrix[2] != 0 || matrix[0] <= 0 || matrix[3] <= 0 {
		return 1, 1
	}
	return matrix[0], matrix[3]
}
