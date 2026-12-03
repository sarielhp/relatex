package svgoutline

import (
	"fmt"
	"testing"
)

// A glyph shown filled and then in text render mode 2 (fill and stroke) is three paints at one place:
// two fills and the stroke of the second; the glyph binds to the first fill (papers6/1469).
func TestFillThenFilledAndStrokedGlyphBindsTheFirstFill(t *testing.T) {
	svg := markerSVG("", markerUse(""), markerUse(""), markerUse(strokeAttributes))
	painted := []map[string]any{markerPaint(0, "fill_text", 20), markerPaint(1, "fill_text", 20), markerPaint(2, "stroke_text", 20)}
	if binding := bindOne(t, svg, painted, markerGlyph(20)); binding["use"] != int64(0) {
		t.Fatalf("bound %v, want the first fill", binding)
	}
	// A stroke that does not follow a fill is no such paint.
	apart := []map[string]any{markerPaint(0, "stroke_text", 20), markerPaint(1, "fill_text", 20), markerPaint(2, "fill_text", 20)}
	if message := bindFailure(func() { Bind(svg, apart, []map[string]any{markerGlyph(20)}) }); message == "" {
		t.Fatal("a leading stroke bound")
	}
}

func tipUse(font string) string {
	return `<use data-text="T" xlink:href="#` + font + `" transform="matrix(4,0,0,-4,10,20)"/>`
}

func tipPaint(index int64, font string) map[string]any {
	return map[string]any{"font": font, "glyph": "tip", "text": "T", "operation": "fill_text",
		"matrix": []any{4.0, 0.0, 0.0, -4.0, 10.0, 20.0}, "baseline": []any{10.0, 20.0}, "advance": []any{0.0, 0.0}, "index": index}
}

// An arrow tip drawn twice at one point (xy-pic: xyatip, xybtip, xyatip, xybtip) has four paints and four
// uses of two SVG fonts in the same order; the first paint binds the first use (papers6/1404).
func TestArrowTipDrawnTwiceBindsByPaintOrder(t *testing.T) {
	targets := `<path id="font_5_1" d="M0 0H1V1H0Z"/><path id="font_6_1" d="M0 0H2V1H0Z"/>`
	svg := markerSVG(targets, tipUse("font_5_1"), tipUse("font_6_1"), tipUse("font_5_1"), tipUse("font_6_1"))
	painted := []map[string]any{tipPaint(0, "ZZ+TipA"), tipPaint(1, "ZZ+TipB"), tipPaint(2, "ZZ+TipA"), tipPaint(3, "ZZ+TipB")}
	glyph := map[string]any{"id": "p1-g1", "line": int64(1), "text": "T", "font": "TipA", "baseline": []any{10.0, 20.0},
		"metric_quad": []any{10.0, 20.0, 10.0, 20.0, 10.0, 20.0, 10.0, 20.0}}
	if binding := bindOne(t, svg, painted, glyph); binding["use"] != int64(0) {
		t.Fatalf("bound %v, want the first use", binding)
	}
	// The fonts must repeat in the same places in the paints and in the uses.
	crossed := markerSVG(targets, tipUse("font_5_1"), tipUse("font_5_1"), tipUse("font_6_1"), tipUse("font_6_1"))
	if message := bindFailure(func() { Bind(crossed, painted, []map[string]any{glyph}) }); message == "" {
		t.Fatal("uses in another order bound")
	}
}

// A space outline of the SVG at the origin of a glyph bound as a synthetic space is that space: the
// paint trace draws it in another font than the structured text names (papers6/0741).
func TestSpaceUseAtSyntheticSpaceIsCovered(t *testing.T) {
	space := func(x float64) string {
		return fmt.Sprintf(`<use data-text=" " xlink:href="#font_5_1" transform="matrix(4,0,0,-4,%v,20)"/>`, x)
	}
	svg := markerSVG(`<path id="font_5_1" d=""/>`, space(10))
	painted := []map[string]any{{"font": "ZZ+Helvetica", "glyph": "space", "text": " ", "operation": "fill_text",
		"matrix": []any{4.0, 0.0, 0.0, -4.0, 10.0, 20.0}, "baseline": []any{10.0, 20.0}, "advance": []any{2.0, 0.0}, "index": int64(0)}}
	glyph := gapGlyph(1, "Times", " ", 10, 20, false)
	var bound []map[string]any
	if message := bindFailure(func() { bound = Bind(svg, painted, []map[string]any{glyph}) }); message != "" {
		t.Fatalf("Bind failed: %s", message)
	}
	if message := bindFailure(func() { Validate(svg, []any{bound[0]}) }); message != "" {
		t.Fatalf("Validate failed: %s", message)
	}
	// A space use elsewhere is uncovered.
	apart := markerSVG(`<path id="font_5_1" d=""/>`, space(30))
	if message := bindFailure(func() { Bind(apart, painted, []map[string]any{glyph}) }); message != "SVG glyph placement coverage differs" {
		t.Fatalf("apart: %q", message)
	}
}
