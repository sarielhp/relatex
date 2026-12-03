package svgoutline

import (
	"fmt"
	"testing"
)

const (
	gapLetter = `<path id="font_5_1" d="M0 0H1V1H0Z"/>`
	gapMark   = `<path id="font_6_1" d="M0 0H1V4H0Z"/>`
)

func gapUse(font, text string, x, y float64) string {
	return fmt.Sprintf(`<use data-text="%s" xlink:href="#%s" transform="matrix(4,0,0,-4,%v,%v)"/>`, text, font, x, y)
}

func gapPaint(index int64, font, glyph, text string, x, y float64) map[string]any {
	return map[string]any{"font": font, "glyph": glyph, "text": text, "operation": "fill_text",
		"matrix": []any{4.0, 0.0, 0.0, -4.0, x, y}, "baseline": []any{x, y}, "advance": []any{3.0, 0.0}, "index": index}
}

func gapGlyph(number int, font, text string, x, y float64, mark bool) map[string]any { //nolint:unparam // the baseline is part of the glyph; layout_causes_test.go also sets y to 20
	right := x + 3
	if mark {
		right = x
	}
	return map[string]any{"id": fmt.Sprintf("p1-g%d", number), "line": int64(1), "text": text, "font": font,
		"baseline": []any{x, y}, "metric_quad": []any{x, y - 3, right, y - 3, x, y + 1, right, y + 1}}
}

// A bold letter set by overprinting (three paints 0.2 pt apart, one structured glyph) is followed by the
// extension pieces of a stretched accent: the pieces are marks at the letter's pen, and the letter's two
// extra paints lie between its paint and the first piece (2406.00941, \lambda with a double bar).
func TestMarkFollowsOverprintedLetter(t *testing.T) {
	svg := markerSVG(gapLetter+gapMark, gapUse("font_5_1", "L", 10, 20), gapUse("font_5_1", "L", 10.2, 20),
		gapUse("font_5_1", "L", 10.4, 20), gapUse("font_6_1", "⃦", 13.5, 15), gapUse("font_6_1", "⃦", 13.5, 20))
	painted := []map[string]any{gapPaint(0, "ZZ+Italic", "L", "L", 10, 20), gapPaint(1, "ZZ+Italic", "L", "L", 10.2, 20),
		gapPaint(2, "ZZ+Italic", "L", "L", 10.4, 20), gapPaint(3, "ZZ+Ext", "bar", "⃦", 13.5, 15),
		gapPaint(4, "ZZ+Ext", "bar", "⃦", 13.5, 20)}
	glyphs := []map[string]any{gapGlyph(1, "Italic", "L", 10, 20, false), gapGlyph(2, "Ext", "⃦", 13, 20, true),
		gapGlyph(3, "Ext", "⃦", 13, 20, true)}
	var bound []map[string]any
	if message := bindFailure(func() { bound = Bind(svg, painted, glyphs) }); message != "" {
		t.Fatalf("Bind failed: %s", message)
	}
	values := []any{bound[0], bound[1], bound[2]}
	if message := bindFailure(func() { Validate(svg, values) }); message != "" {
		t.Fatalf("Validate failed: %s", message)
	}
	for position, want := range []int64{0, 3, 4} {
		if got := bound[position]["outline_binding"].(map[string]any)["paint"].(map[string]any)["index"].(int64); got != want {
			t.Errorf("glyph %d bound to paint %d, want %d", position, got, want)
		}
	}
}

// Paints between a letter and its mark that are no overprint copies of the letter stay refused.
func TestMarkAfterUnrelatedPaintStaysUnbound(t *testing.T) {
	svg := markerSVG(gapLetter+gapMark, gapUse("font_5_1", "L", 10, 20), gapUse("font_5_1", "M", 40, 20), gapUse("font_6_1", "⃦", 13.5, 15))
	painted := []map[string]any{gapPaint(0, "ZZ+Italic", "L", "L", 10, 20), gapPaint(1, "ZZ+Italic", "M", "M", 40, 20),
		gapPaint(2, "ZZ+Ext", "bar", "⃦", 13.5, 15)}
	glyphs := []map[string]any{gapGlyph(1, "Italic", "L", 10, 20, false), gapGlyph(2, "Ext", "⃦", 13, 20, true)}
	if message := bindFailure(func() { Bind(svg, painted, glyphs) }); message == "" {
		t.Fatal("a mark after an unrelated paint bound")
	}
}

// A letter MuPDF merges a second, slightly offset copy of (fake bold: a doubled MnSymbol bracket
// [\!\![, 0.9 pt apart at ten points, beyond the overprint tolerance) is followed by a mark at its pen:
// the merged copy's paint lies between them (papers6/1008).
func TestMarkFollowsFakeBoldMergedLetter(t *testing.T) {
	big := func(x float64) string {
		return fmt.Sprintf(`<use data-text="L" xlink:href="#font_5_1" transform="matrix(10,0,0,-10,%v,20)"/>`, x)
	}
	paint := func(index int64, x float64) map[string]any {
		return map[string]any{"font": "ZZ+Italic", "glyph": "L", "text": "L", "operation": "fill_text",
			"matrix": []any{10.0, 0.0, 0.0, -10.0, x, 20.0}, "baseline": []any{x, 20.0}, "advance": []any{3.0, 0.0}, "index": index}
	}
	svg := markerSVG(gapLetter+gapMark, big(10), big(10.9), gapUse("font_6_1", "⃦", 14, 15))
	painted := []map[string]any{paint(0, 10), paint(1, 10.9), gapPaint(2, "ZZ+Ext", "bar", "⃦", 14, 15)}
	glyphs := []map[string]any{gapGlyph(1, "Italic", "L", 10, 20, false), gapGlyph(2, "Ext", "⃦", 13, 20, true)}
	var bound []map[string]any
	if message := bindFailure(func() { bound = Bind(svg, painted, glyphs) }); message != "" {
		t.Fatalf("Bind failed: %s", message)
	}
	if message := bindFailure(func() { Validate(svg, []any{bound[0], bound[1]}) }); message != "" {
		t.Fatalf("Validate failed: %s", message)
	}
	if got := bound[1]["outline_binding"].(map[string]any)["paint"].(map[string]any)["index"].(int64); got != 2 {
		t.Errorf("mark bound to paint %d, want 2", got)
	}
}

// The extension pieces of a stretched delimiter (\bigg\| in a display, testmath's \left.\right|) are
// marks MuPDF all places at the pen before the first piece, while the pieces paint at different
// places, some of them a fake-bold copy of an earlier one: after the first piece, the pieces left are
// several paints within reach of the next mark. Structured text keeps one character per paint in paint
// order, so each mark takes the first paint left (books/0002).
func TestStackedMarksTakePaintsInOrder(t *testing.T) {
	svg := markerSVG(gapLetter+gapMark, gapUse("font_5_1", "y", 10, 20), gapUse("font_6_1", "⃓", 13.5, 15),
		gapUse("font_6_1", "⃓", 13.5, 20), gapUse("font_6_1", "⃓", 13.7, 15))
	painted := []map[string]any{gapPaint(0, "ZZ+Italic", "y", "y", 10, 20), gapPaint(1, "ZZ+Ext", "bar", "⃓", 13.5, 15),
		gapPaint(2, "ZZ+Ext", "bar", "⃓", 13.5, 20), gapPaint(3, "ZZ+Ext", "bar", "⃓", 13.7, 15)}
	glyphs := []map[string]any{gapGlyph(1, "Italic", "y", 10, 20, false), gapGlyph(2, "Ext", "⃓", 13, 20, true),
		gapGlyph(3, "Ext", "⃓", 13, 20, true), gapGlyph(4, "Ext", "⃓", 13, 20, true)}
	var bound []map[string]any
	if message := bindFailure(func() { bound = Bind(svg, painted, glyphs) }); message != "" {
		t.Fatalf("Bind failed: %s", message)
	}
	values := []any{bound[0], bound[1], bound[2], bound[3]}
	if message := bindFailure(func() { Validate(svg, values) }); message != "" {
		t.Fatalf("Validate failed: %s", message)
	}
	for position, want := range []int64{0, 1, 2, 3} {
		if got := bound[position]["outline_binding"].(map[string]any)["paint"].(map[string]any)["index"].(int64); got != want {
			t.Errorf("glyph %d bound to paint %d, want %d", position, got, want)
		}
	}
}
