package pagesetup

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/frontpage"
)

// Small capitals in furniture (W12, test/cases/20261216-head-small-caps): arxiv.sty sets its
// running head's right part in \scshape\footnotesize, "A PREPRINT" printed as an 8.97pt
// capital and 7.17pt small capitals beside 9.96pt head text. Two readings took those small
// glyphs for something else:
//
//   - furnScripted read every glyph under furnScriptShare of the line's size as a script
//     (a formula's sub- or superscript) and reduced the line to its folio;
//   - the recorded row holds the source's letters ("A Preprint", font shape sc), so the
//     line's text "APREPRINT" matched no row and the head was not recorded furniture.
//
// What tells a small capital from a script is its baseline: TeX sets a script shifted off
// the line's baseline (TeXbook Appendix G rules 18a-18c: a subscript lowered by at least
// sub1, a superscript raised by at least sup3, never zero; the stores' heads show 0.996pt
// for SO_{2n+1} in papers3/0765 and 1.0pt to 3.0pt in papers6/0499), while a small capital
// is a glyph of a smaller font on the line's own baseline. A small glyph counts as text
// only when every glyph of its word stands on the line's baseline (furnLineBaseline); a
// glyph without a recorded baseline is no text (the line stays reduced, as before).
//
// A row matches a printed word upper-cased only where the row records that word in a
// small-capitals run (font shape sc) and the word's glyphs, on the baseline, are at most the
// run's size, differing only in glyphs set smaller (capitalsMatch). A row stored without
// runs falls back to the word's largest glyph as the capitals' size.

// furnCoordinateStep is the recorded layout's coordinate step: TeX places a glyph in sp, the
// PDF writes the position in bp rounded to 0.001bp, and the layout record reads it back (the
// stores' baselines show three decimals: 51.171 and 52.167 in papers3/0765,
// 103.137 in papers6/0499). furnCoordinateTolerance, one and a half steps, reads two values
// as one: two glyphs TeX set on one baseline, or a glyph at a run's recorded size, differ by
// at most one rounding step, and a TeX script shift (at least 0.99pt in the stores) is
// hundreds of steps.
const (
	furnCoordinateStep      = 0.001
	furnCoordinateTolerance = 1.5 * furnCoordinateStep
)

// furnLineBaseline is the line's baseline: the recorded baseline shared (within
// furnCoordinateTolerance) by the most glyphs, ties going to the one holding the larger
// glyph, then to the first. The largest glyph alone can stand off the line's baseline: a
// \big delimiter is a box shifted to the axis. False when no glyph records a baseline.
func furnLineBaseline(line []furnWord) (float64, bool) {
	glyphs := []layoutGlyphLink{}
	for _, word := range line {
		for _, glyph := range word.glyphs {
			if glyph.baselineOK {
				glyphs = append(glyphs, glyph)
			}
		}
	}
	best, count, size := 0.0, 0, 0.0
	for _, glyph := range glyphs {
		shared := 0
		for _, other := range glyphs {
			if absFloat(other.baseline-glyph.baseline) <= furnCoordinateTolerance {
				shared++
			}
		}
		if shared > count || (shared == count && glyph.size > size) {
			best, count, size = glyph.baseline, shared, glyph.size
		}
	}
	return best, count > 0
}

// furnOnBaseline reports whether every glyph of the word has a recorded baseline within
// furnCoordinateTolerance of baseline; false for a word without glyphs.
func furnOnBaseline(word furnWord, baseline float64) bool {
	if len(word.glyphs) == 0 {
		return false
	}
	for _, glyph := range word.glyphs {
		if !glyph.baselineOK || absFloat(glyph.baseline-baseline) > furnCoordinateTolerance {
			return false
		}
	}
	return true
}

// furnText is a line's compact text (furnCompact) as matched against recorded rows. owner
// holds, per byte, the index in spans of the word on the line's baseline the byte belongs
// to (-1 for any other), size its glyph's recorded size, and largest per span its word's
// largest glyph size; all nil when no word of the line stands on its baseline.
type furnText struct {
	text    string
	owner   []int
	size    []float64
	spans   [][2]int
	largest []float64
}

// furnLineText is the line's furnText. A word is spanned when it stands on the line's
// baseline (furnLineBaseline, furnOnBaseline) and its glyphs' texts spell the word.
func furnLineText(line []furnWord) furnText {
	var builder strings.Builder
	for _, word := range line {
		builder.WriteString(word.text)
	}
	out := furnText{text: furnCompact(builder.String())}
	baseline, ok := furnLineBaseline(line)
	if !ok {
		return out
	}
	owner, sizes, spans, largest := []int{}, []float64{}, [][2]int{}, []float64{}
	for _, word := range line {
		compact := furnCompact(word.text)
		glyphSizes, top, spelled := furnGlyphSizes(word, baseline, compact)
		at := -1
		if spelled {
			at = len(spans)
			spans = append(spans, [2]int{len(owner), len(owner) + len(compact)})
			largest = append(largest, top)
		}
		for index := range len(compact) {
			owner = append(owner, at)
			size := 0.0
			if spelled {
				size = glyphSizes[index]
			}
			sizes = append(sizes, size)
		}
	}
	if len(spans) == 0 || len(owner) != len(out.text) {
		return out
	}
	out.owner, out.size, out.spans, out.largest = owner, sizes, spans, largest
	return out
}

// furnGlyphSizes is, per byte of the word's compact text, its glyph's recorded size, the
// word's largest glyph size, and whether the word stands on the baseline with its glyphs'
// texts spelling it (false: no sizes).
func furnGlyphSizes(word furnWord, baseline float64, compact string) ([]float64, float64, bool) {
	if !furnOnBaseline(word, baseline) {
		return nil, 0, false
	}
	sizes, largest := []float64{}, 0.0
	var spelled strings.Builder
	for _, glyph := range word.glyphs {
		text := furnCompact(glyph.text)
		largest = max(largest, glyph.size)
		spelled.WriteString(text)
		for range len(text) {
			sizes = append(sizes, glyph.size)
		}
	}
	return sizes, largest, spelled.String() == compact
}

// furnRow is a recorded row as matched: its compact text, per byte (and at its end)
// whether a word of the row starts (ends) there, and its recorded run styles.
type furnRow struct {
	text   string
	bounds []bool
	// styled is true when the row records its runs; caps is then, per byte, the recorded
	// size in bp of a small-capitals run the byte stands in (0 for another shape). A row
	// whose runs do not spell its text records no small capitals.
	styled bool
	caps   []float64
	style  furnStyle
}

// furnStyle is the dominant recorded run's style: generic family (never a raw NFSS name),
// NFSS series, size in bp, and whether its row held that one run only (a multi-run row's
// size is not the layout line's size).
type furnStyle struct {
	family, series string
	size           float64
	single         bool
}

// furnRowRuns is one decoration row's recorded runs as furniture reads them: each run's
// text and, for a small-capitals shape, its size in bp (0 otherwise); recorded is false
// for a row stored without runs (older stores).
type furnRowRuns struct {
	recorded bool
	texts    []string
	caps     []float64
	style    furnStyle
}

// furnRowRunsOf is the row's runs. A shape is small capitals when its NFSS name starts
// with "sc" (sc, scit, scsl: fontaxes and the LaTeX kernel's shapes); a run's size is its
// recorded size_sp in bp (65536sp = 1pt, 72.27pt = 72bp). The row's style comes from the
// run holding the most characters; a single-run row also carries its size, while a
// multi-run row's differing run sizes leave the line's layout size alone.
func furnRowRunsOf(row frontpage.Decoration) furnRowRuns {
	out := furnRowRuns{recorded: row.HasRuns}
	longest := 0
	for _, run := range row.Runs {
		size := 0.0
		if run.Style != nil && strings.HasPrefix(run.Style.Shape, "sc") && !run.Math {
			size = float64(run.Style.SizeSP) / 65536 * 72 / 72.27
		}
		out.texts = append(out.texts, run.Text)
		out.caps = append(out.caps, size)
		if run.Style != nil && !run.Math {
			if length := len(furnCompact(run.Text)); length > longest {
				longest = length
				out.style = furnStyle{family: run.Style.Generic, series: run.Style.Series,
					size: float64(run.Style.SizeSP) / 65536 * 72 / 72.27, single: len(row.Runs) == 1}
			}
		}
	}
	return out
}

// furnRowOf is the row's furnRow: NFKC, white space removed, its words' bounds and its
// runs' small-capitals sizes kept.
func furnRowOf(row string, runs furnRowRuns) furnRow {
	out := furnRow{styled: runs.recorded, style: runs.style}
	var builder strings.Builder
	gap := true
	for _, char := range norm.NFKC.String(row) {
		if unicode.IsSpace(char) {
			gap = true
			continue
		}
		for range utf8.RuneLen(char) {
			out.bounds = append(out.bounds, gap)
			gap = false
		}
		builder.WriteRune(char)
	}
	out.text = builder.String()
	out.bounds = append(out.bounds, true)
	caps := []float64{}
	for index, text := range runs.texts {
		for range len(furnCompact(text)) {
			caps = append(caps, runs.caps[index])
		}
	}
	if len(caps) == len(out.text) {
		out.caps = caps
	}
	return out
}

// prefixAt reports whether the row's text stands in the line's text at byte at. It
// matches exactly, except across a whole printed word set in small capitals
// (capitalsMatch). A full-size word never matches upper-cased, nor does part of a word.
func (t furnText) prefixAt(at int, row furnRow) bool {
	end := at + len(row.text)
	if end > len(t.text) {
		return false
	}
	if t.text[at:end] == row.text {
		return true
	}
	if t.owner == nil {
		return false
	}
	for offset := 0; offset < len(row.text); {
		position := at + offset
		if t.text[position] == row.text[offset] {
			offset++
			continue
		}
		span := t.owner[position]
		if span < 0 || !t.capitalsMatch(span, at, row) {
			return false
		}
		offset = t.spans[span][1] - at
	}
	return true
}

// capitalsMatch reports whether the printed word spans[span], on the line's baseline, is a
// whole word of the row placed at byte at, set in small capitals: the row's word
// upper-cased is the printed word, and the two differ only in glyphs smaller than the
// word's capitals' size. That size is the recorded size of the small-capitals run the
// row's word stands in ("A preprint" in \scshape at 10pt printed "A PREPRINT", PREPRINT
// all 7.97pt: papers/0060), every printed glyph at most that size. A row recording its runs
// in another shape never matches upper-cased; a row stored without runs reads the size
// from the word's largest glyph ("A Preprint" printed with a 8.97pt P and 7.17pt
// REPRINT), so the word must hold a capital at full size.
func (t furnText) capitalsMatch(span, at int, row furnRow) bool {
	start, end := t.spans[span][0]-at, t.spans[span][1]-at
	if start < 0 || end > len(row.text) || !row.bounds[start] || !row.bounds[end] || slices.Contains(row.bounds[start+1:end], true) {
		return false
	}
	written := row.text[start:end]
	printed := t.text[t.spans[span][0]:t.spans[span][1]]
	if strings.ToUpper(written) != printed {
		return false
	}
	capitals, ok := row.capitalsSize(start, end, t.largest[span])
	if !ok {
		return false
	}
	for index := range len(written) {
		size := t.size[t.spans[span][0]+index]
		if size > capitals+furnCoordinateTolerance {
			return false
		}
		if written[index] != printed[index] && size >= capitals-furnCoordinateTolerance {
			return false
		}
	}
	return true
}

// capitalsSize is the size of the capitals of the row's bytes start to end: the recorded
// size of the one small-capitals run they all stand in, or, for a row stored without runs,
// largest (the printed word's largest glyph); false when the row records its runs and
// these bytes are not all in one small-capitals size.
func (r furnRow) capitalsSize(start, end int, largest float64) (float64, bool) {
	if !r.styled {
		return largest, true
	}
	if r.caps == nil || r.caps[start] <= 0 {
		return 0, false
	}
	for _, size := range r.caps[start:end] {
		if absFloat(size-r.caps[start]) > furnCoordinateTolerance {
			return 0, false
		}
	}
	return r.caps[start], true
}
