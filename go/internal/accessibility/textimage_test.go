package accessibility

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// textImageDocument: one float per form of decision 080 amendment 1, each with its caption.
func textImageDocument() map[string]any {
	image := func(id string) map[string]any {
		return map[string]any{"type": "image", "id": id, "asset": id, "alt": id}
	}
	text := func(value string) map[string]any { return map[string]any{"type": "text", "text": value} }
	paragraph := func(id string, content ...any) map[string]any {
		return map[string]any{"id": id, "type": "paragraph", "children": []any{}, "content": content}
	}
	float := func(id, body string) map[string]any {
		return map[string]any{"id": id, "type": "table_float", "children": []any{id + "c", body}}
	}
	caption := func(id string) map[string]any {
		return map[string]any{"id": id, "type": "float_caption", "children": []any{}, "content": []any{text("Table 1: results")}}
	}
	grid := func(id string, content ...any) map[string]any {
		return map[string]any{"type": "table_grid", "id": id, "grid": map[string]any{"cells": []any{
			map[string]any{"row": int64(0), "column": int64(0), "content": content}}}}
	}
	nodes := map[string]any{
		"root": map[string]any{"id": "root", "type": "document", "children": []any{"plot", "picture", "raster", "beside", "wrapped", "formula"}},
		// A plot with few words, the whole body of a table float (a blank run beside it).
		"plot": float("plot", "plotp"), "plotc": caption("plotc"), "plotp": paragraph("plotp", text(" "), image("plotimage")),
		// A picture of a table: many words, the whole body.
		"picture": float("picture", "picturep"), "picturec": caption("picturec"), "picturep": paragraph("picturep", image("pictureimage")),
		// A raster whose words cannot be counted, the whole body.
		"raster": float("raster", "rasterp"), "rasterc": caption("rasterc"), "rasterp": paragraph("rasterp", image("rasterimage")),
		// A picture of many words beside a real tabular in the same float.
		"beside": float("beside", "besidep"), "besidec": caption("besidec"),
		"besidep": paragraph("besidep", image("besideimage"), grid("besidegrid", text("value"))),
		// A tabular that only wraps a raster is no table: the raster is still the whole body.
		"wrapped": float("wrapped", "wrappedp"), "wrappedc": caption("wrappedc"),
		"wrappedp": paragraph("wrappedp", grid("wrappedgrid", image("wrappedimage"))),
		// An image in display math, whatever its words.
		"formula": map[string]any{"id": "formula", "type": "display_math", "children": []any{}, "content": []any{image("formulaimage")}},
	}
	return map[string]any{
		"block_order": []any{"plotc", "plotp", "picturec", "picturep", "rasterc", "rasterp", "besidec", "besidep", "wrappedc", "wrappedp", "formula"},
		"nodes":       nodes,
	}
}

func TestImagesOfTextInTableFloats(t *testing.T) {
	w := fixtureWalk(t, textImageDocument(), nil)
	counts := map[string]int64{"plotimage": 6, "pictureimage": 196, "rasterimage": -1, "besideimage": 196, "formulaimage": 0}
	words := func(span *paperdoc.Span) int64 {
		count, known := counts[*span.ID]
		if !known {
			panic("unknown figure") // an unidentifiable figure counts as unknown words
		}
		return count
	}
	got := map[string]Item{}
	for _, item := range textImages(w, w.images, words) {
		got[*item.ID] = item
	}
	want := map[string]string{"pictureimage": "table", "rasterimage": "table", "wrappedimage": "table", "formulaimage": "math"}
	for id, kind := range want {
		if item, flagged := got[id]; !flagged || item.ImageKind != kind {
			t.Errorf("%s: %+v, want kind %s", id, item, kind)
		}
	}
	for _, id := range []string{"plotimage", "besideimage"} {
		if item, flagged := got[id]; flagged {
			t.Errorf("%s flagged: %+v", id, item)
		}
	}
	if len(got) != len(want) {
		t.Errorf("items %v", got)
	}
	if picture := got["pictureimage"]; !picture.HasWords || picture.Words != 196 {
		t.Errorf("a counted picture of a table names its words: %+v", picture)
	}
	if raster := got["rasterimage"]; raster.HasWords {
		t.Errorf("an uncounted raster names no words: %+v", raster)
	}
}
