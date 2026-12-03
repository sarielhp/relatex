package layout

import (
	"slices"
	"strings"
	"testing"
)

// The middle font span ends in a comma, also the suffix of the ActualText. MuPDF
// flushes "qy" at the preceding glyph's origin, emits the comma and omits "[".
func TestFormulaFlushedBeforeTheLastPaint(t *testing.T) {
	const source = "x_qy,"
	paint := &unicodeGlyphs{formulas: []formula{{text: source, spread: []string{"x", "_", "q", "y,"}}}}
	for i, ch := range "X=,[" {
		paint.formulas[0].paints = append(paint.formulas[0].paints,
			&PaintGlyph{Matrix: [6]float64{1, 0, 0, -1}, Text: string(ch), Font: "subset+F", Advance: [2]float64{1, 0}, Baseline: [2]float64{float64(i), 1}})
	}
	measure := func(text string, xs []float64) measuredGlyphs {
		m := measuredGlyphs{flags: make([]int64, len(xs))}
		for i, ch := range text {
			m.glyphs = append(m.glyphs, &Glyph{Size: 1, Text: string(ch), Line: 1, Font: "F", HasFont: true, Baseline: [2]float64{xs[i], 1}})
		}
		return m
	}
	for _, defect := range []string{"", "source character", "source origin", "flush width", "wrong final paint", "ambiguous start", "native character", "native origin", "native font"} {
		t.Run("recover/"+defect, func(t *testing.T) {
			// A synthetic space is allowed between measured paints.
			ordinary := measure(":x _qy,!", []float64{-1, 0, .5, 1, 1, 1, 2, 4})
			ordinary.flags[2] = syntheticFlag
			native := measure(":X=, [!", []float64{-1, 0, 1, 2, 2.5, 3, 4})
			for _, g := range native.glyphs {
				x := g.Baseline[0]
				g.MetricQuad = [8]float64{x, 0, x + 1, 0, x, 2, x + 1, 2}
			}
			native.flags[4] = syntheticFlag
			native.glyphs[5].Line, native.glyphs[6].Line = 2, 2
			switch defect {
			case "source character":
				ordinary.glyphs[4].Text = "z"
			case "source origin":
				ordinary.glyphs[3].Baseline[0]++
			case "flush width":
				ordinary.glyphs[5].MetricQuad[2] = 1
			case "wrong final paint":
				ordinary.glyphs[6].Baseline[0]++
			case "ambiguous start":
				ordinary.glyphs[0] = copyGlyph(ordinary.glyphs[1])
			case "native character":
				native.glyphs[5].Text = "]"
			case "native origin":
				native.glyphs[5].Baseline[0]++
			case "native font":
				native.glyphs[5].Font = "other"
			}
			before := slices.Clone(ordinary.glyphs)
			got := paint.respell(ordinary, 4, func() measuredGlyphs { return native })
			if defect != "" {
				if !slices.Equal(got.glyphs, before) || got.glyphs[1].HasActualText {
					t.Fatal("mismatch changed the original records")
				}
				return
			}
			var text strings.Builder
			for i, g := range got.glyphs {
				text.WriteString(g.Text)
				if g.HasActualText != (i == 1) {
					t.Fatalf("unexpected ActualText at index %d", i)
				}
			}
			if text.String() != ":X=, [!" || got.glyphs[1].ActualText != source || !slices.Equal(got.flags, native.flags) ||
				got.glyphs[6].ID != "p4-g7" || got.glyphs[6].Line != 2 || got.glyphs[6] != before[7] {
				t.Fatalf("recovered %q with flags %v, final record %+v", text.String(), got.flags, got.glyphs[6])
			}
		})
	}
}

func TestFlushedRecoveryLeavesAdjacentOrdinaryXC(t *testing.T) {
	f := formula{text: "ABCDXC", spread: []string{"A", "B", "C", "DXC"}}
	for i, ch := range "ABCD" {
		f.paints = append(f.paints, &PaintGlyph{Matrix: [6]float64{1, 0, 0, -1}, Text: string(ch), Font: "F", Baseline: [2]float64{float64(i), 0}, Advance: [2]float64{1, 0}})
	}
	measure := func(text string, positions []int) measuredGlyphs {
		m := measuredGlyphs{flags: make([]int64, len(positions))}
		for i, ch := range text {
			x := float64(positions[i])
			m.glyphs = append(m.glyphs, &Glyph{Size: 1, Text: string(ch), HasFont: true, Font: "F", Baseline: [2]float64{x, 0},
				MetricQuad: [8]float64{x, -1, x + 1, -1, x, 1, x + 1, 1}})
		}
		return m
	}
	native := measure("ABCDXC", []int{0, 1, 2, 3, 4, 5})
	// After B, MuPDF flushes CDX at B's origin, then shows the suffix C.
	ordinary := measure("ABCDXCXC", []int{0, 1, 1, 1, 1, 2, 4, 5})
	for _, g := range ordinary.glyphs[2:5] {
		g.MetricQuad = [8]float64{1, -1, 1, -1, 1, 1, 1, 1}
	}
	x, c := ordinary.glyphs[6], ordinary.glyphs[7]
	u := unicodeGlyphs{formulas: []formula{f}}
	got := u.respell(ordinary, 1, func() measuredGlyphs { return native })
	if len(got.glyphs) != 6 || got.glyphs[4] != x || got.glyphs[5] != c || got.glyphs[0].ActualText != f.text {
		t.Fatalf("ordinary suffix or formula lost: %+v", got.glyphs)
	}
	// An extraction that already spells the paints followed by real XC has no
	// spread continuation either.
	got = u.respell(native, 1, nil)
	if !slices.Equal(got.glyphs, native.glyphs) || got.glyphs[0].HasActualText {
		t.Fatal("ordinary XC mistaken for zero-advance continuations")
	}

	// Two separately measured ActualTexts cannot both claim the same native paints.
	second := formula{text: "PQRSTC", paints: f.paints, spread: []string{"P", "Q", "R", "STC"}}
	next := measure("PQRSTC", []int{0, 1, 1, 1, 1, 2})
	for _, g := range next.glyphs[2:5] {
		g.MetricQuad = ordinary.glyphs[2].MetricQuad
	}
	ordinary.glyphs = append(ordinary.glyphs, next.glyphs...)
	ordinary.flags = append(ordinary.flags, next.flags...)
	u.formulas = append(u.formulas, second)
	got = u.respell(ordinary, 1, func() measuredGlyphs { return native })
	if !slices.Equal(got.glyphs, ordinary.glyphs) {
		t.Fatal("reused a native range across formulas")
	}

}

func TestNativeRangeRejectsExchangedAndAmbiguousQuads(t *testing.T) {
	var f formula
	var m measuredGlyphs
	for i, x := range []float64{0, 4, 4} {
		width := float64(i + 1)
		p := &PaintGlyph{Matrix: [6]float64{1, 0, 0, -1}, Text: "x", Font: "F", Baseline: [2]float64{x, 0}, Advance: [2]float64{width, 0}}
		f.paints = append(f.paints, p)
		m.glyphs = append(m.glyphs, &Glyph{Size: 1, Text: "x", Font: "F", HasFont: true, Baseline: p.Baseline,
			MetricQuad: [8]float64{x, -1, x + width, -1, x, 1, x + width, 1}})
		m.flags = append(m.flags, 0)
	}
	if _, _, ok := f.nativeRange(m); !ok {
		t.Fatal("distinct advances did not resolve the paints")
	}
	a, b := m.glyphs[1], m.glyphs[2]
	original := a.MetricQuad
	for _, edge := range []int{0, 2, 4, 6} {
		a.MetricQuad[edge]++ // same advance, displaced quad
	}
	if _, _, ok := f.nativeRange(m); ok {
		t.Fatal("accepted a metric quad placed away from its paint")
	}
	a.MetricQuad = original
	a.MetricQuad, b.MetricQuad = b.MetricQuad, a.MetricQuad
	if _, _, ok := f.nativeRange(m); ok {
		t.Fatal("accepted exchanged advances")
	}
	a.MetricQuad = b.MetricQuad
	if _, _, ok := f.nativeRange(m); ok {
		t.Fatal("accepted ambiguous native records")
	}
	m.glyphs = m.glyphs[:2]
	f.paints[2] = f.paints[1]
	if _, _, ok := f.nativeRange(m); ok {
		t.Fatal("reused the second native record for the third paint")
	}
}

func TestNativeQuadFollowsPaintUpDirection(t *testing.T) {
	p := &PaintGlyph{Matrix: [6]float64{1, 0, 0, -1}, Advance: [2]float64{1, 0}}
	g := &Glyph{Size: 1, MetricQuad: [8]float64{-1, -1, 0, -1, 1, 1, 2, 1}}
	if metricMatches(g, p) {
		t.Fatal("accepted a sheared leading edge through the correct origin")
	}
	p.Matrix[2] = -1
	if !metricMatches(g, p) {
		t.Fatal("rejected the shear specified by the paint")
	}
}
