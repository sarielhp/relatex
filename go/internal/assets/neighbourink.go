package assets

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

// A rendered graphic is cut out of its page, and what LaTeX painted there for the text around it would come along: the
// comma behind a circled letter, a caption pulled up into the picture's box, the foot of a slide over a drawing. The
// export shows that text at its own place, so it is taken out of the page the cut is made from. Only glyphs the
// collector's glyph map gives to the text are, and only pictures such a glyph comes near are cut from the changed page.

// PageGlyph is one glyph TeX shipped on a page, in shipping order.
type PageGlyph struct {
	X, Y float64    // the baseline origin, in bp from the page's top-left corner
	Box  [4]float64 // left, top, right, bottom by the font's metrics, in the same frame
	// Neighbour: TeX set it outside every picture, and the export shows it as text or leaves it out as page furniture.
	Neighbour bool
}

// PageGlyphs reads the glyphs of the pages asked for; nil when the build has no glyph map.
type PageGlyphs func(pages map[int64]bool) (map[int64][]PageGlyph, error)

// neighbourMargin is how far, in bp, a glyph's ink may reach beyond its metrics' box.
const neighbourMargin = 1

// cutSource is the PDF a picture is cut from and its page there.
type cutSource struct {
	pdf  string
	page int64
}

// cutSources is where each picture is cut from: the ordinary PDF, or its page without the text around the pictures
// when some of that text comes near the picture.
func cutSources(pdf string, pages []int64, boxes [][4]int64, sizes map[int64]pageBox, read PageGlyphs, directory string) []cutSource {
	sources := make([]cutSource, len(pages))
	wanted := map[int64]bool{}
	for index, page := range pages {
		sources[index], wanted[page] = cutSource{pdf, page}, true
	}
	if read == nil {
		return sources
	}
	glyphs, err := read(wanted)
	if err != nil {
		fail("%v", err)
	}
	cleaned := map[int64]string{}
	for index, page := range pages {
		if !slices.ContainsFunc(glyphs[page], func(glyph PageGlyph) bool { return glyph.near(boxes[index]) }) {
			continue
		}
		path, done := cleaned[page]
		if !done {
			path = pageWithoutNeighbours(pdf, page, glyphs[page], pageCuts(page, pages, boxes), sizes[page].height, directory)
			cleaned[page] = path
		}
		if path != "" {
			sources[index] = cutSource{path, 1}
		}
	}
	return sources
}

// near tells whether a neighbour's box comes into the cut (left, top, width and height).
func (g PageGlyph) near(cut [4]int64) bool {
	left, top := float64(cut[0])-neighbourMargin, float64(cut[1])-neighbourMargin
	right, bottom := float64(cut[0]+cut[2])+neighbourMargin, float64(cut[1]+cut[3])+neighbourMargin
	return g.Neighbour && g.Box[0] < right && g.Box[2] > left && g.Box[1] < bottom && g.Box[3] > top
}

// pageCuts are the boxes of one page's pictures.
func pageCuts(page int64, pages []int64, boxes [][4]int64) [][4]int64 {
	var cuts [][4]int64
	for index, box := range boxes {
		if pages[index] == page {
			cuts = append(cuts, box)
		}
	}
	return cuts
}

// pageWithoutNeighbours writes one page of the PDF without its neighbours' ink; "" when nothing of it was found in
// the page's own content (it stays in the pictures then).
func pageWithoutNeighbours(pdf string, page int64, glyphs []PageGlyph, cuts [][4]int64, height float64, directory string) string {
	tool := command.Resolve("qpdf")
	if tool == "" {
		fail("Rendered figures require qpdf")
	}
	number := strconv.FormatInt(page, 10)
	path := filepath.Join(directory, "page-"+number+".pdf")
	stage := decodeStage(command.Run([]string{tool, "--warning-exit-0", "--qdf", "--normalize-content=n", "--object-streams=disable",
		"--coalesce-contents", "--pages", pdf, number, "--", pdf, path}, directory, filepath.Join(directory, "page-"+number+".log"), 120*time.Second, nil))
	data, err := os.ReadFile(path)
	if !stage.exited(0) || err != nil {
		return ""
	}
	content, ok := pageContent(data)
	if !ok || !dropNeighbours(content, glyphs, cuts, height) {
		return ""
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		fail("%v", err)
	}
	return path
}

// recordPrintedCuts names, in the asset of a picture cut without its neighbours, the cut of the page as printed: a
// stored description or verdict knows the picture by the bytes of that cut, which shows the same drawing, and stays
// with it (figdesc's originalDigest).
func recordPrintedCuts(document map[string]any, crops map[string][]byte, pictures map[string][]DrawnPicture) {
	record, _ := document["assets"].(map[string]any)
	items, _ := record["items"].(map[string]any)
	for name, drawn := range pictures {
		at := slices.IndexFunc(drawn, func(picture DrawnPicture) bool { return picture.Printed != "" })
		asset, ok := items[hexDigest(crops[name])].(map[string]any)
		if at < 0 || !ok || drawn[at].Printed == asset["sha256"] {
			continue
		}
		metadata, _ := asset["metadata"].(map[string]any)
		metadata = maps.Clone(metadata)
		if metadata == nil {
			metadata = map[string]any{}
		}
		metadata[mediamodel.PrintedCut] = drawn[at].Printed
		asset["metadata"] = metadata
	}
}
