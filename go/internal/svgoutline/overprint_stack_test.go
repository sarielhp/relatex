package svgoutline

import (
	"fmt"
	"testing"
)

func shiftedMarkerUse(y float64, extra string) string {
	return fmt.Sprintf(`<use data-text="G" xlink:href="#font_5_77" transform="matrix(4,0,0,-4,10,%v)"%s/>`, y, extra)
}

func shiftedMarkerPaint(index int64, y float64, fill string) map[string]any {
	paint := markerPaint(index, "fill_text", y)
	paint["fill"] = fill
	return paint
}

// Three plot series mark one point 0.0005 pt apart, in three colors (1912.02959, 2012.06517): the
// outermost copies lie 0.001 pt apart, more than the tolerance, and the glyph binds to the copy that
// shows, the last, with the earlier ones hidden under it as a chain.
func TestThreeColoredCopiesBindTheTopmost(t *testing.T) {
	svg := markerSVG("", shiftedMarkerUse(20, ` fill="#00ff00"`), shiftedMarkerUse(20.0005, ` fill="#ff0000"`),
		shiftedMarkerUse(20.001, ` fill="#0000ff"`))
	painted := []map[string]any{shiftedMarkerPaint(0, 20, "#00ff00"), shiftedMarkerPaint(1, 20.0005, "#ff0000"),
		shiftedMarkerPaint(2, 20.001, "#0000ff")}
	binding := bindOne(t, svg, painted, markerGlyph(20.0005))
	if binding["use"] != int64(2) {
		t.Fatalf("bound %v, want the topmost copy", binding["use"])
	}
}

// A glyph in text render mode 4 (fill, then clip) is two records of the trace and one use of the SVG.
func TestFillThenClipIsOnePaint(t *testing.T) {
	svg := markerSVG("", markerUse(""))
	painted := []map[string]any{markerPaint(0, "fill_text", 20), markerPaint(1, "clip_text", 20)}
	if binding := bindOne(t, svg, painted, markerGlyph(20)); binding["use"] != int64(0) {
		t.Fatalf("bound %v, want the fill", binding["use"])
	}
	// A clip before its fill, or a clip under a stroke, is not a fill and clip of one glyph.
	reversed := []map[string]any{markerPaint(0, "clip_text", 20), markerPaint(1, "fill_text", 20)}
	if message := bindFailure(func() { Bind(svg, reversed, []map[string]any{markerGlyph(20)}) }); message == "" {
		t.Fatal("a clip before its fill bound")
	}
}

// A fully transparent copy of a visible glyph, with nothing stroked, adds no ink: it is covered by
// the visible use; a transparent copy that strokes, or one away from any bound use, is not.
func TestTransparentCopyAddsNoInk(t *testing.T) {
	svg := markerSVG("", markerUse(""), markerUse(` fill-opacity="0"`))
	if binding := bindOne(t, svg, []map[string]any{markerPaint(0, "fill_text", 20)}, markerGlyph(20)); binding["use"] != int64(0) {
		t.Fatalf("bound %v, want the visible use", binding["use"])
	}
	stroked := markerSVG("", markerUse(""), markerUse(` fill-opacity="0" stroke="#000000"`))
	message := bindFailure(func() {
		Bind(stroked, []map[string]any{markerPaint(0, "fill_text", 20)}, []map[string]any{markerGlyph(20)})
	})
	if message == "" {
		t.Fatal("a transparent but stroked copy was ignored")
	}
}
