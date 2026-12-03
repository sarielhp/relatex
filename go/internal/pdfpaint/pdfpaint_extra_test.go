package pdfpaint

import (
	"math"
	"testing"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paintmodel"
)

// bp is a length in bp as sp for the native inputs.
func bpSP(value float64) float64 { return float64(geometry.BPToSP(value)) }

// richFragment is a one-glyph, one-rule native fragment matching the paint inkTrace draws on
// page 5: glyph "t" at (10, 80) of size 10 and a 0.5-wide rule from (10, 70) to (90, 70) in bp.
func richFragment() richFragmentEntry {
	return richFragmentEntry{
		id: "t1",
		fragment: NativeFragment{
			Page: 5,
			Glyphs: []paintmodel.NativeGlyphInput{{
				Text:       "t",
				Font:       "FiraSans-Light",
				BaselineSP: [2]float64{bpSP(10), bpSP(80)},
				WidthSP:    bpSP(3.5),
				SizeSP:     bpSP(10),
			}},
			Rules: []NativeRuleInput{{
				RectSP: [4]float64{bpSP(10), bpSP(69.75), bpSP(80), bpSP(0.5)},
			}},
			Rows: []NativeRowInput{{
				OriginSP: [2]float64{bpSP(0), bpSP(60)},
				Height:   bpSP(30),
				Cells:    []NativeCellBox{{Left: 0, Width: bpSP(100)}},
			}},
		},
	}
}

// A single fragment binds its glyph and rule to the one PDF atom each, records the zero
// origin, and proves exclusive coverage of the table's rows.
func TestRichGeometryBindsOneTable(t *testing.T) {
	paint := newInventory(inkTrace(`colorspace="DeviceGray" color="0"`, false), 5)
	inks := map[string]*paintmodel.Inks{"t1": {}}
	g, err := newRichGeometry([]richFragmentEntry{richFragment()}, paint, paintmodel.FontProof{}, inks)
	if err != nil {
		t.Fatal(err)
	}
	found := g.verify()
	match, ok := found["t1"]
	if !ok {
		t.Fatalf("no match for t1: %v", found)
	}
	if match.Glyphs != 1 || match.Rules != 1 {
		t.Fatalf("matched %d glyphs, %d rules", match.Glyphs, match.Rules)
	}
	if math.Abs(match.OriginBP[0]) > 1e-4 || math.Abs(match.OriginBP[1]) > 1e-4 {
		t.Fatalf("origin %v, want the zero origin", match.OriginBP)
	}
}

// A native rule with no PDF counterpart leaves the fragment unbound: verify refuses rather
// than borrowing another table's ink.
func TestRichGeometryRefusesMissingInk(t *testing.T) {
	fragment := richFragment()
	fragment.fragment.Rules = append(fragment.fragment.Rules, NativeRuleInput{
		RectSP: [4]float64{bpSP(10), bpSP(40), bpSP(80), bpSP(0.5)},
	})
	paint := newInventory(inkTrace(`colorspace="DeviceGray" color="0"`, false), 5)
	g, err := newRichGeometry([]richFragmentEntry{fragment}, paint, paintmodel.FontProof{}, map[string]*paintmodel.Inks{"t1": {}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if recovered := recover(); recovered == nil {
			t.Fatal("verify accepted a fragment with no PDF rule")
		}
	}()
	g.verify()
}
