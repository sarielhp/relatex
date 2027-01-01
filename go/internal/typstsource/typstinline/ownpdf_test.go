package typstinline

import (
	"testing"

	"github.com/sarielhp/relatex/internal/mediamodel"
)

// A text-layer SVG of an uncropped first page is set from the picture's PDF; a cropped, turned or later page, an
// outline SVG and a raster original keep what is shown.
func TestOwnPDF(t *testing.T) {
	box := []any{0.0, 0.0, 10.0, 10.0}
	whole := func(change func(map[string]any)) map[string]any {
		placement := map[string]any{"clip": false, "operations": []any{}, "page": int64(1), "matrix": []any{1.0, 0.0, 0.0, 1.0, 0.0, 0.0},
			"source_box_bp": box, "viewport_bp": box, "id": "p", "pagebox": "mediabox"}
		change(placement)
		return placement
	}
	text := mediamodel.EncodedTyped([]byte(`<svg><text x="1">bushel</text></svg>`), "image/svg+xml")
	outline := mediamodel.EncodedTyped([]byte(`<svg><path d="M0 0"/></svg>`), "image/svg+xml")
	pdf := mediamodel.EncodedTyped([]byte("%PDF-1.5"), "application/pdf")
	png := mediamodel.EncodedTyped([]byte("png"), "image/png")
	for _, c := range []struct {
		name            string
		shown, original mediamodel.Representation
		placement       map[string]any
		want            bool
	}{
		{"text layer", text, pdf, whole(func(map[string]any) {}), true},
		{"outlines", outline, pdf, whole(func(map[string]any) {}), false},
		{"raster original", text, png, whole(func(map[string]any) {}), false},
		{"clipped", text, pdf, whole(func(p map[string]any) { p["clip"] = true }), false},
		{"cropped", text, pdf, whole(func(p map[string]any) { p["viewport_bp"] = []any{0.0, 0.0, 5.0, 10.0} }), false},
		{"turned", text, pdf, whole(func(p map[string]any) { p["matrix"] = []any{0.0, 1.0, -1.0, 0.0, 0.0, 0.0} }), false},
		{"second page", text, pdf, whole(func(p map[string]any) { p["page"] = int64(2) }), false},
		{"no placement", text, pdf, nil, false},
	} {
		figure := &mediamodel.MediaAsset{Typed: &mediamodel.Asset{Representations: map[string]mediamodel.Representation{"original": c.original}}}
		got, ok := ownPDF(figure, c.shown, c.placement)
		if ok != c.want || ok && got.MIMEType != "application/pdf" {
			t.Errorf("%s: ownPDF = %v %v, want %v", c.name, got.MIMEType, ok, c.want)
		}
	}
}
