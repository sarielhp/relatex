package pagesetup

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// Line metrics (task T18, item 4): Typst's defaults (leading 0.65em, paragraph spacing
// 1.2em, no first-line indent) set a page of body text about 15% taller than LaTeX's
// (baselineskip 1.2em, no paragraph spacing, an indent). The layout records every word's
// box, so the baseline pitch and the paragraph indent are measured on the same full body
// pages that give the text block, and set as Typst's `#set par`.

const (
	// typstLineAscent is the part of a Typst line's height above the leading, in em: for
	// the default font, the baseline-to-baseline pitch is leading + 0.658em (measured: 10pt
	// text with 6.5pt leading sets 13.08pt lines).
	typstLineAscent  = 0.658
	minPitchPeaks    = 8   // fewest line-to-line gaps a pitch is read from
	baselineMergePt  = 3.5 // baselines closer than this are one line (descenders, sub- and superscripts move a box's bottom)
	minBaselineWords = 3   // a baseline needs this many word boxes to count as a line
	minIndentPt      = 6.0
	maxIndentPt      = 45.0
)

// baselines are the sorted y positions (a box's bottom, to 0.2pt) at which at least three
// word boxes end, merged within baselineMergePt to the better supported one.
func baselines(boxes [][4]float64) []float64 {
	counts := map[int]int{}
	for _, box := range boxes {
		counts[int(math.Round(box[3]*5))]++
	}
	bins := []int{}
	for bin, count := range counts {
		if count >= minBaselineWords {
			bins = append(bins, bin)
		}
	}
	sort.Ints(bins)
	out := []float64{}
	best := 0
	for _, bin := range bins {
		y := float64(bin) / 5
		if len(out) > 0 && y-out[len(out)-1] < baselineMergePt {
			if counts[bin] > best {
				out[len(out)-1], best = y, counts[bin]
			}
			continue
		}
		out = append(out, y)
		best = counts[bin]
	}
	return out
}

// LinePitch is the body text's baseline-to-baseline distance: the mode (0.1pt bins) of the
// gaps between neighbouring baselines on the sample pages, between one and two times the
// font size (a display equation or a heading makes a larger gap, a footnote a smaller one).
// 0 when fewer than minPitchPeaks gaps are seen.
func LinePitch(body []LayoutPage, size float64) float64 {
	counts := map[int]int{}
	total := 0
	for _, page := range body {
		lines := baselines(page.Boxes)
		for index := 1; index < len(lines); index++ {
			gap := lines[index] - lines[index-1]
			if gap >= size && gap <= 2*size {
				counts[int(math.Round(gap*10))]++
				total++
			}
		}
	}
	if total < minPitchPeaks {
		return 0
	}
	bestBin, bestCount := 0, 0
	for bin := range counts {
		support := counts[bin-1] + counts[bin] + counts[bin+1]
		if support > bestCount || (support == bestCount && bin < bestBin) {
			bestBin, bestCount = bin, support
		}
	}
	return float64(bestBin) / 10
}

// paragraphIndent is the first-line indent: the offset from the column's left edge at which
// word boxes start most often, within 6-45pt (a paragraph's first word; mid-line words are
// spread over the column, list items are fewer). 0 when no offset is a clear peak against
// the number of lines that start at the edge itself.
func paragraphIndent(body []LayoutPage, setup PageSetup) float64 {
	edge := 0
	counts := map[int]int{}
	for index, page := range body {
		lefts := setup.columnLeftsFor(pageNumberOf(page, index))
		for _, box := range page.Boxes {
			offset := box[0] - columnLeftOf(lefts, box[0])
			switch {
			case offset >= -1.5 && offset < 1.5:
				edge++
			case offset >= minIndentPt && offset < maxIndentPt:
				counts[int(math.Round(offset*2))]++
			}
		}
	}
	bestBin, bestCount := indentPeak(counts)
	if bestCount < 4 || float64(bestCount) < 0.05*float64(edge) {
		return 0
	}
	return float64(bestBin) / 2
}

// indentPeak is the first-line indent bin: among the offsets that are local peaks of the
// histogram (0.5pt bins, summed over three bins) and have at least 60% of the best support,
// the smallest, since list and theorem indents are deeper than a paragraph's. Its support
// is returned with it.
func indentPeak(counts map[int]int) (bin, support int) {
	supports := map[int]int{}
	best := 0
	for key := range counts {
		supports[key] = counts[key-1] + counts[key] + counts[key+1]
		best = max(best, supports[key])
	}
	chosen := 0
	for key, value := range supports {
		peak := counts[key] >= counts[key-1] && counts[key] >= counts[key+1]
		if peak && float64(value) >= 0.6*float64(best) && (chosen == 0 || key < chosen) {
			chosen = key
		}
	}
	return chosen, supports[chosen]
}

// columnLeftOf is the left edge of the column x falls in: the last edge at or before x.
func columnLeftOf(lefts []float64, x float64) float64 {
	left := lefts[0]
	for _, edge := range lefts {
		if edge <= x+1 {
			left = edge
		}
	}
	return left
}

// columnLeftsFor are the columns' left edges on one page: even pages of a two-sided
// setup have the outside margin on the left and odd pages the inside margin.
func (s PageSetup) columnLeftsFor(number int) []float64 {
	left := s.Left
	if s.TwoSided && number%2 == 0 {
		left = s.Right
	}
	lefts := []float64{left}
	if s.Columns > 1 {
		step := s.ColumnWidthPt() + s.Gutter
		for index := 1; index < s.Columns; index++ {
			lefts = append(lefts, left+float64(float64(index)*step))
		}
	}
	return lefts
}

// Leading is the pitch less the line's own height in points, 0 when none was measured.
func (s PageSetup) Leading() float64 {
	if s.Pitch <= 0 || s.TextSize <= 0 {
		return 0
	}
	return math.Max(s.Pitch-float64(typstLineAscent*s.TextSize), 0.1*s.TextSize)
}

// blockRoom defines the room above and below displays, theorems and figures (typst_source_preamble.typ); it is that of lines as far
// apart as TeX sets them by itself.
const (
	blockRoom   = "#let ltd-room = 1.2em"
	blockRoomEm = 1.2
	blockSkipEm = 0.65
)

// RoomIn is the preamble with the room of its blocks in a document with its lines further apart: the leading, and what TeX's skips
// add to it. With the usual room a formula stood as close to the line above it as the next line (papers5/1415).
func (s PageSetup) RoomIn(preamble string) string {
	leading := s.Leading()
	if leading <= 0 || leading/s.TextSize+blockSkipEm <= blockRoomEm {
		return preamble
	}
	room := strconv.FormatFloat(math.Round(100*(leading/s.TextSize+blockSkipEm))/100, 'f', -1, 64)
	return strings.Replace(preamble, blockRoom, "#let ltd-room = "+room+"em", 1)
}

// ParLine is the `#set par` the measured metrics give; "" when none was measured. Paragraphs are separated by the leading and
// the room TeX adds between them, or, where none is recorded, by the leading only when an indent marks them.
func (s PageSetup) ParLine() string {
	args := []string{}
	if leading := s.Leading(); leading > 0 {
		args = append(args, "leading: "+text.FormatPoints(leading))
		if s.ParSkip != nil {
			args = append(args, "spacing: "+text.FormatPoints(leading+*s.ParSkip))
		} else if s.Indent > 0 {
			args = append(args, "spacing: "+text.FormatPoints(leading))
		}
		if s.Indent > 0 {
			args = append(args, "first-line-indent: "+text.FormatPoints(s.Indent))
		}
	}
	if len(args) == 0 {
		return ""
	}
	return "#set par(" + strings.Join(args, ", ") + ")"
}
