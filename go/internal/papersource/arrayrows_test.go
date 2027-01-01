package papersource

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/mathml"
)

// A formula's characters come with their places, also those of a cell with a number of its own, and none of a picture or of
// another formula. One whose place is not known says so.
func TestAddPrintedGlyphs(t *testing.T) {
	var page glyphMapPage
	err := json.Unmarshal([]byte(`{"page":3,"fonts":{"1":{"name":"cmr10","size":655360}},"metrics":{"1:97":[327680,262144,65536]},
		"glyphs":{"text":["a","b","c","d","e","f"],"font":[1,1,1,1,1,1],"char":[97,97,97,97,97,97],"dx":[0,0,0,0,0,0],"dy":[0,786432,0,65536,0,0],
		"formula":[4,5,5,9,0,5],"picture":[0,0,1,0,0,0],"flags":[0,0,0,0,0,8]}}`), &page)
	if err != nil {
		t.Fatal(err)
	}
	glyphs := map[int64][]mathml.PrintedGlyph{}
	addPrintedGlyphs(page, func(formula int64) (int64, bool) { return 5, formula <= 5 }, glyphs)
	found := glyphs[5]
	if len(glyphs) != 1 || len(found) != 3 || found[0].Text != "a" || found[1].Text != "b" || found[1].Page != 3 ||
		found[1].Unplaced || !found[2].Unplaced {
		t.Fatalf("%+v", glyphs)
	}
	if distance := found[1].Y - found[0].Y; math.Abs(distance/found[0].Size-1.2) > 1e-9 || found[0].Height <= found[0].Depth {
		t.Errorf("%+v", found)
	}
}

// A table in \resizebox has its places on the page, and its letters are printed smaller than their font (papers4/1066).
func TestPrintedGlyphsOfAScaledTable(t *testing.T) {
	for matrices, want := range map[string][2]float64{`{"1":[0.5,0,0,0.8]}`: {0.5, 0.8}, `{"1":[0,1,-1,0]}`: {1, 1}, `{}`: {1, 1}} {
		var page glyphMapPage
		err := json.Unmarshal([]byte(`{"page":3,"fonts":{"1":{"name":"cmr10","size":655360}},"metrics":{"1:97":[327680,262144,65536]},"matrices":`+matrices+`,
			"glyphs":{"text":["a"],"font":[1],"char":[97],"dx":[0],"dy":[0],"formula":[5],"picture":[0],"flags":[0]}}`), &page)
		if err != nil {
			t.Fatal(err)
		}
		glyphs := map[int64][]mathml.PrintedGlyph{}
		addPrintedGlyphs(page, func(formula int64) (int64, bool) { return formula, true }, glyphs)
		one, size := glyphs[5][0], geometry.SPToBP(655360)
		got := [2]float64{(one.Right - one.Left) / size / 0.5, one.Size / size}
		if math.Abs(got[0]-want[0])+math.Abs(got[1]-want[1])+math.Abs(one.Height/size/0.4-want[1]) > 1e-9 || one.SizeSP != 655360 {
			t.Errorf("%s: %v, want %v: %+v", matrices, got, want, one)
		}
	}
}
