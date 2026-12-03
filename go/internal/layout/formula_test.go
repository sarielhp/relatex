package layout

import (
	"testing"

	"github.com/sarielhp/relatex/internal/nativetrace"
)

// A formula's ActualText over three glyphs (its TeX source, papers6/0571): MuPDF's structured text puts
// one character at each glyph and the rest after the last one. The glyphs keep their own Unicode, the
// leftover characters leave the records, and the first glyph carries the whole text, so the last glyph
// binds no long string (the bundle bounds a glyph's components).
func TestWholeFormulaActualTextIsOneSpansText(t *testing.T) {
	source := `x^2 + \frac {1}{y} = \sum _{m=1}^{M} z_m \mathrm {mean}\big (\mathrm {conf}_D^m\big ), \qquad r^P = \frac {1}{M}`
	trace := nativetrace.Parse([]byte(`<document><page>` +
		`<metatext type="actualtext" txt="` + source + `"><fill_text transform="1 0 0 1 0 0">` +
		`<span font="F" wmode="0" trm="10 0 0 10"><g unicode="x" glyph="1" x="40" y="30" adv=".5"/>` +
		`<g unicode="2" glyph="2" x="45" y="30" adv=".5"/><g unicode="y" glyph="3" x="50" y="30" adv=".5"/></span>` +
		`</fill_text></metatext></page></document>`)).Descendants("page")[0]
	paint := newUnicodeGlyphs(trace)
	records := []*Glyph{}
	for index, character := range []rune(source) {
		x := 40.0 + 5*float64(min(index, 2))
		records = append(records, &Glyph{ID: "g", Text: string(character), Font: "F", HasFont: true, Line: 1, Size: 10,
			Baseline: [2]float64{x, 30}, MetricQuad: [8]float64{x, 22, x, 22, x, 31, x, 31}})
	}
	got := paint.respell(measuredGlyphs{records, make([]int64, len(records))}, 1, nil)
	records, flags := got.glyphs, got.flags
	if len(records) != 3 || len(flags) != 3 {
		t.Fatalf("%d records kept, want the 3 glyphs", len(records))
	}
	for index, want := range []string{"x", "2", "y"} {
		if records[index].Text != want {
			t.Errorf("glyph %d reads %q, want %q", index, records[index].Text, want)
		}
	}
	if !records[0].HasActualText || records[0].ActualText != source || records[1].HasActualText {
		t.Errorf("the whole text belongs to the first glyph alone: %q", records[0].ActualText)
	}
	for _, bound := range paint.bind(records) {
		if len(bound.UnicodeComponents) != 0 {
			t.Errorf("glyph %q binds components", bound.Text)
		}
	}
}

// Structured text that keeps the glyphs' own characters leaves the formula alone.
func TestWholeFormulaWithoutASpreadIsLeftAlone(t *testing.T) {
	trace := nativetrace.Parse([]byte(`<document><page>` +
		`<metatext type="actualtext" txt="x2y"><fill_text transform="1 0 0 1 0 0">` +
		`<span font="F" wmode="0" trm="10 0 0 10"><g unicode="a" glyph="1" x="40" y="30" adv=".5"/>` +
		`<g unicode="b" glyph="2" x="45" y="30" adv=".5"/></span></fill_text></metatext></page></document>`)).Descendants("page")[0]
	paint := newUnicodeGlyphs(trace)
	records := []*Glyph{
		{Text: "a", Font: "F", HasFont: true, Baseline: [2]float64{40, 30}},
		{Text: "b", Font: "F", HasFont: true, Baseline: [2]float64{45, 30}},
	}
	kept := paint.respell(measuredGlyphs{records, []int64{0, 0}}, 1, nil).glyphs
	if len(kept) != 2 || kept[0].Text != "a" || kept[0].HasActualText {
		t.Fatalf("records changed: %+v", kept)
	}
}
