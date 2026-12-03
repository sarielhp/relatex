package svgoutline

import (
	"fmt"
	"testing"
)

// arrowSVG is an extensible arrow accent (U+20D7) assembled from two pieces, its left piece
// starting exactly at the pen after the comma before it: books/0003 page 500.
const arrowSVG = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink">` +
	`<defs><path id="font_5_6094" d="M0 0C0 2 2 2 2 0Z"/><path id="font_5_6095" d="M0 0L1 0L1 1Z"/></defs>` +
	`<use data-text="&#x20d7;" xlink:href="#font_5_6094" transform="matrix(10,0,0,-10,10,20)"/>` +
	`<use data-text="&#x20d7;" xlink:href="#font_5_6095" transform="matrix(10,0,0,-10,12,20)"/></svg>`

func arrowPiece(index int64, glyph string, x float64) map[string]any {
	return map[string]any{"font": "ABCDEF+Math", "glyph": glyph, "text": "⃗", "operation": "fill_text",
		"matrix": []any{10.0, 0.0, 0.0, -10.0, x, 20.0}, "baseline": []any{x, 20.0}, "advance": []any{2.0, 0.0}, "index": index}
}

// arrowMark is a piece as MuPDF's structured text places it: every piece at the pen before the first.
func arrowMark(number int) map[string]any {
	return map[string]any{"id": fmt.Sprintf("p1-g%d", number), "line": int64(1), "text": "⃗", "font": "Math",
		"baseline": []any{10.0, 20.0}, "metric_quad": []any{10.0, 15.0, 10.0, 15.0, 10.0, 20.0, 10.0, 20.0}}
}

func TestArrowPiecesAfterAPieceAtItsOwnOrigin(t *testing.T) {
	svg := []byte(arrowSVG)
	painted := []map[string]any{arrowPiece(0, "6094", 10), arrowPiece(1, "6095", 12)}
	var bound []map[string]any
	if message := bindFailure(func() { bound = Bind(svg, painted, []map[string]any{arrowMark(1), arrowMark(2)}) }); message != "" {
		t.Fatalf("Bind failed: %s", message)
	}
	origins := []any{}
	values := []any{}
	for _, glyph := range bound {
		binding := glyph["outline_binding"].(map[string]any)
		origins = append(origins, binding["origin_binding"], binding["use"].(int64))
		values = append(values, glyph)
	}
	if fmt.Sprint(origins) != "[paint_origin 0 previous_paint_pen 1]" {
		t.Fatalf("bindings %v", origins)
	}
	if message := bindFailure(func() { Validate(svg, values) }); message != "" {
		t.Fatalf("Validate failed: %s", message)
	}
}

// A mark after a mark elsewhere than the shared pen still needs a paint of its own there.
func TestArrowPieceAwayFromThePenIsUnbound(t *testing.T) {
	svg := []byte(arrowSVG)
	painted := []map[string]any{arrowPiece(0, "6094", 10), arrowPiece(1, "6095", 12)}
	moved := arrowMark(2)
	moved["baseline"] = []any{11.0, 20.0}
	moved["metric_quad"] = []any{11.0, 15.0, 11.0, 15.0, 11.0, 20.0, 11.0, 20.0}
	message := bindFailure(func() { Bind(svg, painted, []map[string]any{arrowMark(1), moved}) })
	if message != "Missing or ambiguous native glyph paint: p1-g2 (0 matches)" {
		t.Fatalf("got %q", message)
	}
}

// longArrowSVG is a wider arrow accent (books/0003 page 497): a left end, three extension pieces of one
// outline less than a tenth of the size apart (MuPDF's fake-bold distance, so each reads as an overprint
// copy of its neighbours), and the arrowhead.
const longArrowSVG = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink">` +
	`<defs><path id="font_5_6094" d="M0 0C0 2 2 2 2 0Z"/><path id="font_5_6095" d="M0 0L1 0L1 1Z"/>` +
	`<path id="font_5_6096" d="M0 0L2 1L0 2Z"/></defs>` +
	`<use data-text="&#x20d7;" xlink:href="#font_5_6094" transform="matrix(10,0,0,-10,10,20)"/>` +
	`<use data-text="&#x20d7;" xlink:href="#font_5_6095" transform="matrix(10,0,0,-10,12,20)"/>` +
	`<use data-text="&#x20d7;" xlink:href="#font_5_6095" transform="matrix(10,0,0,-10,12.9,20)"/>` +
	`<use data-text="&#x20d7;" xlink:href="#font_5_6095" transform="matrix(10,0,0,-10,13.8,20)"/>` +
	`<use data-text="&#x20d7;" xlink:href="#font_5_6096" transform="matrix(10,0,0,-10,15,20)"/></svg>`

func longArrow() ([]map[string]any, []map[string]any) {
	xs := []float64{10, 12, 12.9, 13.8, 15}
	glyphs := []string{"6094", "6095", "6095", "6095", "6096"}
	painted := []map[string]any{}
	marks := []map[string]any{}
	for index, x := range xs {
		painted = append(painted, arrowPiece(int64(index), glyphs[index], x))
		marks = append(marks, arrowMark(index+1))
	}
	return painted, marks
}

// Each piece takes the paint right after the previous piece's: the overprint allowance of the last
// extension piece also reaches the arrowhead, and the next paint in paint order decides between them.
func TestLongArrowPiecesBindInPaintOrder(t *testing.T) {
	svg := []byte(longArrowSVG)
	painted, marks := longArrow()
	var bound []map[string]any
	if message := bindFailure(func() { bound = Bind(svg, painted, marks) }); message != "" {
		t.Fatalf("Bind failed: %s", message)
	}
	uses := []any{}
	values := []any{}
	for _, glyph := range bound {
		uses = append(uses, glyph["outline_binding"].(map[string]any)["use"].(int64))
		values = append(values, glyph)
	}
	if fmt.Sprint(uses) != "[0 1 2 3 4]" {
		t.Fatalf("uses %v", uses)
	}
	if message := bindFailure(func() { Validate(svg, values) }); message != "" {
		t.Fatalf("Validate failed: %s", message)
	}
}
