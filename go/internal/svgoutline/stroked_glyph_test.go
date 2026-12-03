package svgoutline

import (
	"testing"
)

// The same symbol plotted again at one point is one stroked glyph; one set off the page has no use.
func TestStrokedGlyphRepeatedAndOffPage(t *testing.T) {
	painted := []map[string]any{markerPaint(0, "stroke_text", 20), markerPaint(1, "stroke_text", 20)}
	svg := markerSVG("", markerUse(strokeAttributes), markerUse(strokeAttributes))
	if binding := bindOne(t, svg, painted, markerGlyph(20)); binding["use"] != int64(0) {
		t.Fatalf("bound %v, want the first stroke use", binding["use"])
	}
	off := []map[string]any{markerPaint(0, "stroke_text", 150)}
	if binding := bindOne(t, markerSVG(""), off, markerGlyph(150)); binding["status"] != "outside_page" {
		t.Fatalf("off-page stroked glyph: %v", binding)
	}
}

// A glyph in text render mode 1 (R plot symbols set as stroked ZapfDingbats outlines, 1608.03302) is one
// stroke_text paint and one stroke-only use: it binds to the use when the line adds no more than the
// overprint tolerance of ink; a wider line, or a filled use only, is refused.
func TestStrokedGlyphBindsItsStrokeUse(t *testing.T) {
	painted := []map[string]any{markerPaint(0, "stroke_text", 20)}
	svg := markerSVG("", markerUse(strokeAttributes))
	if binding := bindOne(t, svg, painted, markerGlyph(20)); binding["use"] != int64(0) {
		t.Fatalf("bound %v, want the stroke use", binding["use"])
	}
	wide := markerSVG("", markerUse(` stroke-width="2" fill="none" stroke="#000000"`))
	if message := bindFailure(func() { Bind(wide, painted, []map[string]any{markerGlyph(20)}) }); message == "" {
		t.Fatal("a wide stroke bound")
	}
	filled := markerSVG("", markerUse(""))
	if message := bindFailure(func() { Bind(filled, painted, []map[string]any{markerGlyph(20)}) }); message == "" {
		t.Fatal("a filled use bound to a stroked glyph")
	}
}
