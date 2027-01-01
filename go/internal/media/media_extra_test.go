package media

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func panics(t *testing.T, want string, fn func()) {
	t.Helper()
	defer func() {
		failure, ok := recover().(stagefail.Failure)
		if !ok || failure.Message != want {
			t.Fatalf("failure = %v, want %q", failure, want)
		}
	}()
	fn()
}

func testSHA() string { return strings.Repeat("a", 64) }

func TestValidateSources(t *testing.T) {
	good := LegacySourceSpec{Filename: "figures/a.png", SHA256: testSHA(), IsStringSHA: true,
		Bytes: 100, PixelWidth: 10, PixelHeight: 10, NaturalDepth0: true, AllPositive: true}
	if err := ValidateLegacySource(good); err != nil {
		t.Fatalf("valid legacy source rejected: %v", err)
	}
	bad := []struct {
		change func(*LegacySourceSpec)
		want   string
	}{
		{func(s *LegacySourceSpec) { s.AllPositive = false }, "Invalid PNG source geometry or digest"},
		{func(s *LegacySourceSpec) { s.Bytes = 32 }, "Invalid PNG source geometry or digest"},
		{func(s *LegacySourceSpec) { s.Bytes = 67_108_865 }, "Invalid PNG source geometry or digest"},
		{func(s *LegacySourceSpec) { s.PixelWidth, s.PixelHeight = 20_000, 20_000 }, "Invalid PNG source geometry or digest"},
		{func(s *LegacySourceSpec) { s.IsStringSHA = false }, "Invalid PNG source geometry or digest"},
		{func(s *LegacySourceSpec) { s.SHA256 = "A" + testSHA()[1:] }, "Invalid PNG source geometry or digest"},
		{func(s *LegacySourceSpec) { s.Filename = "../a.png" }, "Unsafe graphic source path"},
	}
	for _, tc := range bad {
		spec := good
		tc.change(&spec)
		if err := ValidateLegacySource(spec); err == nil || err.Error() != tc.want {
			t.Errorf("ValidateLegacySource = %v, want %q", err, tc.want)
		}
	}
	if got := mediaError("boom").Error(); got != "boom" {
		t.Errorf("mediaError.Error = %q", got)
	}

	media := SourceSpec{Filename: "figures/a.pdf", SHA256: testSHA(), IsStringSHA: true,
		MimeType: "application/pdf", Bytes: 1000, NaturalDepth0: true, AllPositive: true}
	if err := ValidateMediaSource(media); err != nil {
		t.Fatalf("valid media source rejected: %v", err)
	}
	badMedia := []struct {
		change func(*SourceSpec)
		want   string
	}{
		{func(s *SourceSpec) { s.Filename = "/a.pdf" }, "Unsafe media source path"},
		{func(s *SourceSpec) { s.MimeType = "text/plain" }, "Invalid media source geometry or identity"},
		{func(s *SourceSpec) { s.AllPositive = false }, "Invalid media source geometry or identity"},
		{func(s *SourceSpec) { s.Bytes = 67_108_865 }, "Invalid media source geometry or identity"},
		{func(s *SourceSpec) { s.SHA256 = "b" }, "Invalid media source geometry or identity"},
	}
	for _, tc := range badMedia {
		spec := media
		tc.change(&spec)
		if err := ValidateMediaSource(spec); err == nil || err.Error() != tc.want {
			t.Errorf("ValidateMediaSource = %v, want %q", err, tc.want)
		}
	}
}

func TestComputePlacement(t *testing.T) {
	base := PlacementInput{NaturalWidth: 65536, NaturalHeight: 65536, Width: 65536, Height: 65536,
		Viewport: []float64{0, 0, 100, 100}}
	cases := []struct {
		name string
		in   PlacementInput
		want string
	}{
		{"identity", base, ""},
		{"empty viewport", withViewport(base, []float64{0, 0, 0, 0}), "Empty graphic viewport"},
		{"reversed viewport", withViewport(base, []float64{100, 0, 0, 100}), "Empty graphic viewport"},
		{"rotate", withOps(base, TransformOp{Kind: "rotate", Cos: 1, Width: 65536, Height: 65536}), ""},
		{"bad rotation", withOps(base, TransformOp{Kind: "rotate", Cos: 1, Sin: 1}), "Invalid native rotation"},
		{"scale", withOps(base, TransformOp{Kind: "scale", X: 2, Y: 2}), ""},
		{"negative scale", withOps(base, TransformOp{Kind: "scale", X: 1, Y: -2}), ""},
		{"unknown", withOps(base, TransformOp{Kind: "shear"}), "Unknown native graphic transformation"},
	}
	for _, tc := range cases {
		out, err := ComputePlacement(tc.in)
		if tc.want == "" {
			if err != nil || len(out.Matrix) != 6 || out.WidthSP <= 0 {
				t.Errorf("%s: ComputePlacement = %+v, %v", tc.name, out, err)
			}
			continue
		}
		if err == nil || err.Error() != tc.want {
			t.Errorf("%s: ComputePlacement = %v, want %q", tc.name, err, tc.want)
		}
	}
}

func withViewport(in PlacementInput, viewport []float64) PlacementInput {
	in.Viewport = viewport
	return in
}

// A saved drawing printed twice on a page has two places there, and one more on the next page.
func TestASavedDrawingIsRenderedEachTime(t *testing.T) {
	at := func(page, x int64) PositionRecord {
		return PositionRecord{Context: "badge", Page: page, Box: "hlist", XSP: x, YSP: 100, WidthSP: 20, HeightSP: 20}
	}
	r := NewRenderedTyped([]PositionRecord{at(1, 0), at(1, 50), at(2, 0)})
	for _, want := range []struct{ page, left int64 }{{1, 0}, {1, 50}, {2, 0}} {
		if span, _ := r.SpanTyped("badge", want.page, nil); span == nil || span.RegionSP != [4]int64{want.left, 100, want.left + 20, 120} {
			t.Errorf("page %d: %+v, want one at %d", want.page, span, want.left)
		}
	}
	if span, inside := r.SpanTyped("badge", int64(1), nil); span != nil || !inside {
		t.Errorf("a third place on page 1: %+v", span)
	}
}

func TestRenderedTyped(t *testing.T) {
	r := NewRenderedTyped([]PositionRecord{
		{Context: "tikz1", Page: int64(1), Box: "hlist", XSP: 10, YSP: 100, WidthSP: 20, HeightSP: 5, DepthSP: 1},
		{Context: "tikz1", Page: int64(1), Box: "vlist", XSP: 5, YSP: 50, WidthSP: 40, HeightSP: 10, DepthSP: 2},
		{Context: "tikz1", Page: int64(2), Box: "hlist", XSP: 0, YSP: 0, WidthSP: 1, HeightSP: 1, DepthSP: 0},
	})
	if !r.PendingTyped("tikz1", int64(1)) || !r.PendingTyped("tikz1", int64(2)) || r.PendingTyped("missing", int64(1)) {
		t.Fatal("PendingTyped is wrong before rendering")
	}
	span, inside := r.SpanTyped("tikz1", int64(1), int64(0))
	if span == nil || inside || span.ID != "r1" || span.RegionSP != [4]int64{5, 38, 45, 105} {
		t.Fatalf("first span = %+v, inside %v", span, inside)
	}
	if r.PendingTyped("tikz1", int64(1)) || !r.PendingTyped("tikz1", int64(2)) {
		t.Fatal("PendingTyped is wrong after rendering")
	}
	if again, inside := r.SpanTyped("tikz1", int64(1), nil); again != nil || !inside {
		t.Fatalf("repeated span = %+v, inside %v", again, inside)
	}
	if _, ok := r.SpanTyped("missing", int64(1), nil); ok {
		t.Fatal("unknown picture is inside")
	}
	if !r.ResolvedTyped("unsupported_graphic_source", "tikz", "tikz1") ||
		r.ResolvedTyped("other", "tikz", "tikz1") ||
		r.ResolvedTyped("unsupported_graphic_source", "pgf", "tikz1") ||
		r.ResolvedTyped("unsupported_graphic_source", "tikz", "missing") {
		t.Fatal("ResolvedTyped is wrong")
	}
}

func TestImageSpanRecord(t *testing.T) {
	raw := map[string]any{"use": int64(1), "resource": int64(2), "index": int64(3), "width": int64(4),
		"height": int64(5), "depth": int64(6), "form": true}
	item := DecodeImageItem(raw)
	if !item.hasUse || !item.hasResource || !item.hasIndex || !item.hasWidth || !item.hasHeight ||
		!item.hasDepth || !item.hasForm {
		t.Fatalf("decoded item = %+v", item)
	}
	if !hasField(raw, "use") || hasField(raw, "nope") || imageField(item.width, true, "width") != int64(4) {
		t.Fatal("field helpers are wrong")
	}
	panics(t, `key not found: "width"`, func() { imageField(nil, false, "width") })

	legacy := (&ImageSpan{ID: "g1", Use: int64(1), Filename: "f", SHA256: "s", Bytes: int64(2),
		PixelWidth: int64(3), PixelHeight: int64(4), WidthSP: int64(5), HeightSP: int64(6)}).Record()
	if legacy["placement"] != nil || legacy["filename"] != "f" || legacy["pixel_height"] != int64(4) {
		t.Fatalf("legacy record = %v", legacy)
	}
	placed := (&ImageSpan{ID: "g2", Use: int64(1), Placement: map[string]any{"id": "p"},
		HasFilename: true, Filename: "f2", HasSHA256: true, SHA256: "s2", HasBytes: true, Bytes: int64(9),
		HasMIMEType: true, MIMEType: "image/png", WidthSP: int64(5), HeightSP: int64(6), DepthSP: int64(7)}).Record()
	if placed["placement"] == nil || placed["depth_sp"] != int64(7) || placed["filename"] != "f2" ||
		placed["mime_type"] != "image/png" || placed["bytes"] != int64(9) {
		t.Fatalf("placed record = %v", placed)
	}
	empty := (&ImageSpan{ID: "g3", Placement: map[string]any{}}).Record()
	if _, ok := empty["filename"]; ok {
		t.Fatalf("absent fields were emitted: %v", empty)
	}
}

func TestRenderedRecords(t *testing.T) {
	r := NewRendered([]map[string]any{
		{"kind": "graphic", "type": "position", "context": "tikz1", "page": int64(1), "box": "hlist",
			"x_sp": int64(10), "y_sp": int64(100), "width_sp": int64(20), "height_sp": int64(5), "depth_sp": int64(1)},
		{"kind": "other"},
	})
	item := map[string]any{"graphic": "tikz1", "depth": int64(3)}
	if !r.Pending(item, int64(1)) || r.Pending(item, int64(2)) {
		t.Fatal("Pending is wrong")
	}
	span, inside := r.Span(item, int64(1))
	if span == nil || inside || span["type"] != "rendered_graphic" || span["id"] != "r1" ||
		span["depth_sp"] != int64(3) || span["region_sp"].([]any)[3] != int64(105) {
		t.Fatalf("rendered span = %v, inside %v", span, inside)
	}
	if r.Pending(item, int64(1)) {
		t.Fatal("rendered picture is still pending")
	}
	if again, inside := r.Span(item, int64(1)); again != nil || !inside {
		t.Fatalf("repeated rendered span = %v, inside %v", again, inside)
	}
	if !r.Resolved(map[string]any{"code": "unsupported_graphic_source", "feature": "tikz", "context": "tikz1"}) ||
		r.Resolved(map[string]any{"code": "unsupported_graphic_source", "feature": "tikz", "context": "nope"}) {
		t.Fatal("Resolved is wrong")
	}
}

func extensionHeader(extension string) map[string]any {
	return map[string]any{"kind": "header", "protocol": "0.6", "adapter": "bridge", "extensions": []any{extension}}
}

func legacyGraphicsRecords() []map[string]any {
	return []map[string]any{
		extensionHeader("graphics-0.1"),
		{"seq": int64(1), "kind": "diagnostic", "code": "graphic_source", "source": "graphics-def-luatex-png",
			"filename": "figures/a.png", "sha256": testSHA(), "bytes": int64(100), "pixel_width": int64(10),
			"pixel_height": int64(10), "resource": int64(1), "index": int64(1), "natural_width": int64(100),
			"natural_height": int64(100), "natural_depth": int64(0)},
		{"seq": int64(2), "kind": "diagnostic", "code": "graphic_use", "source": "graphics-def-luatex-png",
			"use": int64(1), "resource": int64(1), "width": int64(100), "height": int64(100)},
	}
}

func TestGraphicsLegacy(t *testing.T) {
	g := NewGraphics(legacyGraphicsRecords())
	item := map[string]any{"use": int64(1), "resource": int64(1), "index": int64(1),
		"width": int64(100), "height": int64(100), "depth": int64(0)}
	owner := map[string]any{"seq": int64(3)}
	span := g.Span(item, owner)
	if span["type"] != "image" || span["id"] != "g1" || span["filename"] != "figures/a.png" ||
		span["width_sp"] != int64(100) || span["pixel_width"] != int64(10) || span["placement"] != nil {
		t.Fatalf("legacy span = %v", span)
	}
	if _, err := g.Image(DecodeImageItem(item), int64(4), true); err != nil {
		t.Fatalf("second image rejected: %v", err)
	}
	if _, err := g.Image(DecodeImageItem(map[string]any{"use": int64(9)}), int64(4), true); err == nil ||
		err.Error() != "Dangling graphic use" {
		t.Fatalf("dangling use error = %v", err)
	}
	panics(t, "Incomplete graphic evidence: key not found: \"width\"", func() {
		g.Span(map[string]any{"use": int64(1)}, owner)
	})
}

func modernGraphicsRecords() []map[string]any {
	return []map[string]any{
		extensionHeader("graphics-0.2"),
		{"seq": int64(1), "kind": "diagnostic", "code": "graphic_source", "source": "graphics-def-luatex-media",
			"filename": "figures/a.pdf", "sha256": testSHA(), "bytes": int64(1000), "mime_type": "application/pdf",
			"resource": int64(1), "index": int64(1), "natural_width": int64(1000), "natural_height": int64(500),
			"natural_depth": int64(0), "page": int64(1), "pagebox": "mediabox"},
		{"seq": int64(2), "kind": "diagnostic", "code": "graphic_use", "source": "graphics-def-luatex-media",
			"use": int64(1), "resource": int64(1), "width": int64(1000), "height": int64(500), "clip": false,
			"viewport": []any{int64(0), int64(0), int64(1000), int64(500)}},
		{"seq": int64(3), "kind": "diagnostic", "code": "graphic_placement", "source": "graphics-def-luatex-media",
			"use": int64(1), "transforms": []any{}},
	}
}

func TestGraphicsModern(t *testing.T) {
	g := NewGraphics(modernGraphicsRecords())
	item := map[string]any{"use": int64(1), "resource": int64(1), "index": int64(1),
		"width": int64(1000), "height": int64(500), "depth": int64(0)}
	span := g.Span(item, map[string]any{"seq": int64(4)})
	placement, ok := span["placement"].(map[string]any)
	if !ok || placement["id"] == "" || placement["width_sp"] != int64(1000) || placement["height_sp"] != int64(500) {
		t.Fatalf("modern placement = %v", placement)
	}
	if span["filename"] != "figures/a.pdf" || span["sha256"] != testSHA() || span["bytes"] != int64(1000) ||
		span["mime_type"] != "application/pdf" || span["depth_sp"] != int64(0) || span["width_sp"] != int64(1000) {
		t.Fatalf("modern span = %v", span)
	}
	if _, err := g.Image(DecodeImageItem(item), int64(4), true); err != nil {
		t.Fatalf("second media image rejected: %v", err)
	}
	if _, err := g.Image(DecodeImageItem(map[string]any{"use": int64(9)}), int64(4), true); err == nil ||
		err.Error() != "Dangling media use" {
		t.Fatalf("dangling media use error = %v", err)
	}
	panics(t, "Retained media differs from its bound native resource", func() {
		g.Span(map[string]any{"use": int64(1), "resource": int64(1), "index": int64(1),
			"width": int64(1000), "height": int64(500), "depth": int64(1)}, map[string]any{"seq": int64(4)})
	})
}

func TestGraphicsForm(t *testing.T) {
	records := modernGraphicsRecords()
	records[3]["form"] = map[string]any{"depth": int64(0), "height": int64(500), "index": int64(2), "width": int64(1000)}
	g := NewGraphics(records)
	item := map[string]any{"use": int64(1), "resource": int64(1), "index": int64(2), "form": true,
		"width": int64(1000), "height": int64(500), "depth": int64(0)}
	if span := g.Span(item, map[string]any{"seq": int64(4)}); span["placement"] == nil {
		t.Fatalf("form span = %v", span)
	}
}

func withOps(in PlacementInput, ops ...TransformOp) PlacementInput {
	in.Operations = ops
	return in
}
