package typsttables

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
)

// cellBaselines are the baselines of the level glyphs of each native cell, in points and sorted.
func cellBaselines(grid *paperdoc.Grid) map[int64][]float64 {
	lines := map[int64][]float64{}
	fragments, _ := grid.Extra["native_fragments"].([]any)
	for _, raw := range fragments {
		fragment, _ := raw.(map[string]any)
		glyphs, _ := fragment["glyphs"].([]any)
		for _, item := range glyphs {
			glyph, _ := item.(map[string]any)
			baseline, _ := glyph["baseline_sp"].([]any)
			if len(baseline) != 2 || glyph["transform"] != nil || glyph["cell"] == nil {
				continue
			}
			cell := int64(rubynum.Float(glyph["cell"]))
			lines[cell] = append(lines[cell], spPoints(baseline[1]))
		}
	}
	for _, heights := range lines {
		slices.Sort(heights)
	}
	return lines
}

// linePitchOf is the commonest distance from one line to the next inside the cells of a table, in points, by the
// baselines of their glyphs; 0 when no cell has two lines. Scripts stand less than minPitchPT off their line.
func linePitchOf(lines map[int64][]float64) float64 {
	counts := map[int]int{}
	for _, heights := range lines {
		for index := 1; index < len(heights); index++ {
			if pitch := heights[index] - heights[index-1]; pitch >= minPitchPT {
				counts[int(math.Round(pitch*100))]++
			}
		}
	}
	return float64(commonest(counts)) / 100
}

// printedOnLines reports a cell of a fixed-width column that LaTeX broke into lines: two of its baselines are one strut
// apart, and it is as high as two lines or spans rows, whose cell records one line's height. The recorded height and
// depth do not tell it of an m column, whose lines stand half above and half below the baseline, nor does the length of
// its text where a formula is a part of it: such a cell was held on one line, over the next column or out of the table
// (papers3/0776 Table 5).
func (geometry *tableGeometry) printedOnLines(cell *paperdoc.Cell) bool {
	strut := geometry.strutHeight + geometry.strutDepth
	if wrap, _ := cell.Extra["wrap"].(bool); !wrap || strut <= 0 || cell.Extra["source_cell"] == nil {
		return false
	}
	tall := spPoints(cell.Extra["height_sp"])+spPoints(cell.Extra["depth_sp"]) >= severalLines*strut
	if !tall && ReqInt(cell.Rowspan, "rowspan") < 2 {
		return false
	}
	heights := geometry.baselines[int64(rubynum.Float(cell.Extra["source_cell"]))]
	return slices.ContainsFunc(heights, func(first float64) bool {
		return slices.ContainsFunc(heights, func(second float64) bool { return math.Abs(second-first-strut) <= strutSlack*strut })
	})
}

// strutSlack is how far, as a share of the strut, the distance of two lines may be from it.
const strutSlack = 0.03

// minPitchPT is the least distance of two baselines that are two lines.
const minPitchPT = 5.0

// strutOfLines is the strut of a table all of whose rows hold several lines, so that no row shows it alone
// (tableStrut): the least height of a row above its first baseline, and below it the rest of the distance to the next
// line. Without it such a table was set at Typst's own leading, half as tall again (papers5/1480 Table IV).
func strutOfLines(rows map[int]rowMetrics, pitch float64) (height, depth float64, ok bool) {
	for _, metrics := range rows {
		if metrics.height > 0 && (height == 0 || metrics.height < height) {
			height = metrics.height
		}
	}
	depth = pitch - height
	return height, depth, height > 0 && depth >= 0 && depth <= height
}

// strutHeightShare is how much of the distance of two lines TeX's \strut stands over the baseline; the rest is under it.
const strutHeightShare = 0.7

// severalLines is how many lines high a row is from which on its height is no single line's.
const severalLines = 1.8

// rowsOfLines are the rows about two lines high or more by the table's line distance: a row centred on several lines
// (an m column) or one of turned heads looks like a single line of that height, and every line of the table was set as
// far apart (papers4/1086 Table 1, heads turned over rows of two lines).
func rowsOfLines(rows map[int]rowMetrics, pitch float64) map[int]bool {
	tall := map[int]bool{}
	for row, metrics := range rows {
		if pitch > 0 && metrics.total >= severalLines*pitch {
			tall[row] = true
		}
	}
	return tall
}
