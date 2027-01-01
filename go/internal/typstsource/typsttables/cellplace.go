package typsttables

import (
	"math"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
)

const (
	// atEdgeSP is how far from its row's baseline a text that stands on it is recorded at most (a point).
	atEdgeSP = 65_536.0
	// middleShare is how far above its baseline the middle of a line stands, as a share of the type size.
	middleShare = 0.25
	// nearMiddle is how far from the middle of its rows a text in the middle is recorded at most, in rows: lines that fill their
	// rows stand there too, since Typst may set them in fewer.
	nearMiddle = 0.35
)

// rowBand is a printed row: its edges and its baseline, in scaled points down the page.
type rowBand struct{ top, base, bottom float64 }

// recordedPlaces is where the text of a native cell stands down its rows, as Typst names it: "top", "horizon" or "bottom". Only
// a cell of several rows and one with turned text are told, the others stand on their row's baseline.
func recordedPlaces(grid *paperdoc.Grid, turns map[int64]int) map[int64]string {
	places := map[int64]string{}
	fragments, _ := grid.Extra["native_fragments"].([]any)
	for _, raw := range fragments {
		fragment, _ := raw.(map[string]any)
		bands, glyphs := rowBands(fragment), fragmentGlyphs(fragment)
		for _, cell := range grid.Cells {
			if cell == nil || cell.Extra["source_cell"] == nil {
				continue
			}
			id := int64(rubynum.Float(cell.Extra["source_cell"]))
			first, last := ReqInt(cell.Row, "row"), ReqInt(cell.Row, "row")+ReqInt(cell.Rowspan, "rowspan")-1
			from, starts := bands[first]
			to, ends := bands[last]
			if places[id] != "" || !starts || !ends || len(glyphs[id]) == 0 || first == last && turns[id] == 0 {
				continue
			}
			if turns[id] == 0 {
				places[id] = levelPlace(glyphs[id], from, to, last-first+1)
			} else {
				places[id] = turnedPlace(turnedExtent(fragment, id), from, to)
			}
		}
	}
	return places
}

func rowBands(fragment map[string]any) map[int]rowBand {
	bands := map[int]rowBand{}
	rows, _ := fragment["rows"].([]any)
	for _, raw := range rows {
		row, _ := raw.(map[string]any)
		origin, _ := row["origin_sp"].([]any)
		if len(origin) < 2 || row["row"] == nil {
			continue
		}
		top := spNumber(origin[1])
		base := top + spNumber(row["height"])
		bands[int(rubynum.Float(row["row"]))] = rowBand{top: top, base: base, bottom: base + spNumber(row["depth"])}
	}
	return bands
}

// levelPlace is the place of level lines: on the first row's baseline, on the last's, or in the middle of the rows,
// whichever is nearest.
func levelPlace(glyphs []cellGlyph, from, to rowBand, rows int) string {
	upper, lower, size := math.Inf(1), math.Inf(-1), 0.0
	for _, glyph := range glyphs {
		upper, lower, size = min(upper, glyph.y), max(lower, glyph.y), max(size, glyph.size)
	}
	above, below := math.Abs(upper-from.base), math.Abs(lower-to.base)
	middle := math.Abs(float64((upper+lower-from.top-to.bottom)/2) - float64(middleShare*size))
	switch {
	case middle <= float64(nearMiddle*(to.bottom-from.top))/float64(rows):
		return "horizon"
	case above <= atEdgeSP || above < min(middle, below):
		return "top"
	case middle <= below:
		return "horizon"
	}
	return "bottom"
}

// turnedPlace is the place of a turned text, which begins on its last row's baseline unless it is nearer to the middle of its
// rows or to their top.
func turnedPlace(extent nativeBox, from, to rowBand) string {
	above, below := math.Abs(extent.top-from.top), math.Abs(extent.bottom-to.base)
	middle := math.Abs((extent.top + extent.bottom - from.top - to.bottom) / 2)
	switch {
	case below <= atEdgeSP || below <= min(middle, above):
		return "bottom"
	case middle <= above:
		return "horizon"
	}
	return "top"
}

// turnedExtent is how far up and down the page the baseline of a cell's turned text reaches. A glyph's place is recorded before the
// turn, whose matrix has the point it turns about.
func turnedExtent(fragment map[string]any, id int64) nativeBox {
	extent := nativeBox{top: math.Inf(1), bottom: math.Inf(-1)}
	glyphs, _ := fragment["glyphs"].([]any)
	for _, raw := range glyphs {
		glyph, _ := raw.(map[string]any)
		at, _ := glyph["baseline_sp"].([]any)
		if glyph["cell"] == nil || int64(rubynum.Float(glyph["cell"])) != id || len(at) < 2 {
			continue
		}
		x, y := spNumber(at[0]), spNumber(at[1])
		for _, along := range []float64{x, x + spNumber(glyph["width_sp"])} {
			down := y
			if matrix := turnOf(glyph["transform"]); matrix != nil {
				down = matrix[5] - float64((along-matrix[4])*matrix[1]) + float64((y-matrix[5])*matrix[3])
			}
			extent.top, extent.bottom = min(extent.top, down), max(extent.bottom, down)
		}
	}
	return extent
}
