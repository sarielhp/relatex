package layout

import (
	"fmt"
	"math"
	"strconv"

	"github.com/sarielhp/relatex/internal/nativetrace"
)

// MuPDF can flush all remaining ActualText at a matching suffix of an intermediate
// font span. It then emits no structured characters for later paints of the formula
// (papers6/1423). Measure those glyphs with ActualText disabled on this page only.
func (c *capture) drawNativeGlyphs(number int64) measuredGlyphs {
	page := strconv.FormatInt(number, 10)
	draw := func(name, options string) *nativetrace.Node {
		base := "native-" + name + "-" + page
		run := extraction{base, "stext", []string{"-KK", "-O", options + ",ignore-actualtext"}, base + ".xml"}
		c.extraction(run, page)
		pages := nativetrace.Parse(c.readFile(run.destination)).Descendants("page")
		if len(pages) != 1 {
			fail("Expected one native formula page")
		}
		return pages[0]
	}
	return measureGlyphs(draw("metric", metricOptions), draw("ink", inkOptions), number)
}

func (m measuredGlyphs) skipSpaces(i int) int {
	for i < len(m.glyphs) && m.flags[i]&syntheticFlag != 0 && m.glyphs[i].Text == " " {
		i++
	}
	return i
}

func atPaint(glyph *Glyph, paint *PaintGlyph) bool {
	return glyph.HasFont && glyph.Font == paintFont(paint.Font) && withinPair(glyph.Baseline, paint.Baseline)
}

// index finds a unique real character at the paint's origin. Native records
// must also have the paint's metrics, even when several paints are collocated.
func (m measuredGlyphs) index(text string, paint *PaintGlyph, native bool) int {
	found := -1
	for i, g := range m.glyphs {
		if g.Text != text || m.flags[i]&syntheticFlag != 0 || !atPaint(g, paint) || native && !metricMatches(g, paint) {
			continue
		}
		if found >= 0 {
			return -1
		}
		found = i
	}
	return found
}

// flushedRange requires the entire replacement in order. One rune falls on each
// successive paint until the remaining runes have zero width at the last origin.
// The final rune is the matching suffix drawn by the next paint.
func (f formula) flushedRange(m measuredGlyphs) (int, int, bool) {
	start := m.index(firstCharacter(f.text), f.paints[0], false)
	if start < 0 {
		return 0, 0, false
	}
	next, drawn := start, 0
	flushed := false
	for offset, ch := range f.text {
		next = m.skipSpaces(next)
		if next == len(m.glyphs) || drawn >= len(f.paints)-1 {
			return 0, 0, false
		}
		g := m.glyphs[next]
		if g.Text != string(ch) {
			return 0, 0, false
		}
		next++
		if !flushed && atPaint(g, f.paints[drawn]) {
			drawn++
			continue
		}
		if flushed && offset+len(g.Text) == len(f.text) {
			return start, next, atPaint(g, f.paints[drawn]) && ownText(f.paints[drawn]) == g.Text
		}
		if drawn == 0 || !atPaint(g, f.paints[drawn-1]) || !zeroWidth(g) {
			return 0, 0, false
		}
		flushed = true
	}
	return 0, 0, false
}

// Both sides of a native quad follow the paint's advance. Its leading edge
// passes through the baseline origin, including for rotated text.
func metricMatches(g *Glyph, p *PaintGlyph) bool {
	q := g.MetricQuad
	dx, dy := q[4]-q[0], q[5]-q[1]
	t := 0.0
	if length := float64(dx*dx) + float64(dy*dy); length > 0 {
		t = max(0, min(1, (float64((p.Baseline[0]-q[0])*dx)+float64((p.Baseline[1]-q[1])*dy))/length))
	}
	a := p.Matrix
	// The font determines the edge length, while the matrix determines its up direction.
	up := math.Hypot(a[2], a[3])
	if up == 0 || float64(dx*a[2])+float64(dy*a[3]) >= 0 || abs(float64(dx*a[3])-float64(dy*a[2])) > tolerance*up {
		return false
	}
	size := math.Sqrt(math.Abs(float64(a[0]*a[3]) - float64(a[1]*a[2])))
	return abs(g.Size-size) <= tolerance && withinPair([2]float64{q[0] + float64(t*dx), q[1] + float64(t*dy)}, p.Baseline) &&
		withinPair([2]float64{q[2] - q[0], q[3] - q[1]}, p.Advance) && withinPair([2]float64{q[6] - q[4], q[7] - q[5]}, p.Advance)
}

func (f formula) nativeRange(m measuredGlyphs) (int, int, bool) {
	first, next := -1, -1
	for _, p := range f.paints {
		index := m.index(ownText(p), p, true)
		if index < 0 || (first >= 0 && index != m.skipSpaces(next)) {
			return 0, 0, false
		}
		if first < 0 {
			first = index
		}
		next = index + 1
	}
	return first, next, true
}

// A formula's edits own original record ranges. A flushed edit also owns a
// range in the native extraction and can restore line breaks absent in stext.
type glyphEdit struct {
	start, end             int
	replacement            measuredGlyphs
	nativeStart, nativeEnd int
}

func (f formula) match(m measuredGlyphs, native func() measuredGlyphs) []glyphEdit {
	start, end, flushed := f.flushedRange(m)
	if !flushed {
		return f.spreadMatch(m)
	}
	own := native()
	first, last, ok := f.nativeRange(own)
	if !ok {
		return nil
	}
	shift := m.glyphs[start].Line - own.glyphs[first].Line
	r := measuredGlyphs{flags: own.flags[first:last]}
	for _, g := range own.glyphs[first:last] {
		glyph := copyGlyph(g)
		glyph.Line += shift
		r.glyphs = append(r.glyphs, glyph)
	}
	r.glyphs[0].ActualText, r.glyphs[0].HasActualText = f.text, true
	return []glyphEdit{{start, end, r, first, last}}
}

// respell matches every formula against the original extractions. Multiple
// claims on either extraction invalidate every formula involved.
func (u *unicodeGlyphs) respell(m measuredGlyphs, number int64, native func() measuredGlyphs) measuredGlyphs {
	type match struct {
		edits    []glyphEdit
		conflict bool
	}
	var matches []*match
	claimed, nativeClaims := map[int]*match{}, map[int]*match{}
	claim := func(owners map[int]*match, start, end int, current *match) {
		for i := start; i < end; i++ {
			if previous := owners[i]; previous != nil {
				previous.conflict, current.conflict = true, true
			}
			owners[i] = current
		}
	}
	for _, f := range u.formulas {
		current := &match{edits: f.match(m, native)}
		for _, e := range current.edits {
			claim(claimed, e.start, e.end, current)
			claim(nativeClaims, e.nativeStart, e.nativeEnd, current)
		}
		matches = append(matches, current)
	}
	accepted := map[int]glyphEdit{}
	for _, found := range matches {
		if found.conflict {
			continue
		}
		for _, e := range found.edits {
			accepted[e.start] = e
		}
	}
	return m.splice(accepted, number)
}

func (m measuredGlyphs) splice(edits map[int]glyphEdit, number int64) measuredGlyphs {
	if len(edits) == 0 {
		return m
	}
	var result measuredGlyphs
	var shift int64
	renumber := false
	for i := 0; i < len(m.glyphs); {
		e, ok := edits[i]
		if !ok {
			m.glyphs[i].Line += shift
			result.glyphs = append(result.glyphs, m.glyphs[i])
			result.flags = append(result.flags, m.flags[i])
			i++
			continue
		}
		for _, g := range e.replacement.glyphs {
			g.Line += shift
		}
		result.glyphs = append(result.glyphs, e.replacement.glyphs...)
		result.flags = append(result.flags, e.replacement.flags...)
		if e.nativeEnd > e.nativeStart {
			shift = result.glyphs[len(result.glyphs)-1].Line - m.glyphs[e.end-1].Line
			renumber = true
		}
		i = e.end
	}
	if renumber {
		for i, g := range result.glyphs {
			g.ID = fmt.Sprintf("p%d-g%d", number, i+1)
		}
	}
	return result
}
