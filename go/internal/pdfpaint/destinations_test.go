package pdfpaint

import (
	"maps"
	"testing"
)

func TestNamedPDFDestinationsRequireUniquePlacedXYZPoints(t *testing.T) {
	key := func(value any) map[string]any { return map[string]any{"value": value} }
	point := []any{"2 0 R", "/XYZ", 186.479, 480.936, nil}
	objects := destinationObjects{
		"trailer":   key(map[string]any{"/Root": "1 0 R"}),
		"obj:1 0 R": key(map[string]any{"/Names": map[string]any{"/Dests": "3 0 R"}}),
		"obj:2 0 R": key(map[string]any{"/MediaBox": []any{int64(0), int64(0), int64(612), int64(792)}}),
		"obj:3 0 R": key(map[string]any{"/Kids": []any{"4 0 R"}}),
		"obj:4 0 R": key(map[string]any{"/Names": []any{
			"u:section*.5", "5 0 R",
			"u:duplicate", point,
			"u:duplicate", point,
			"u:missing-point", []any{"2 0 R", "/XYZ", nil, 480.936, nil},
			"u:wrong-page", []any{"7 0 R", "/XYZ", 186.479, 480.936, nil},
		}}),
		"obj:5 0 R": key(map[string]any{"/D": point}),
	}
	wanted := map[string]bool{"section*.5": true, "duplicate": true, "missing-point": true, "wrong-page": true, "absent": true}
	pages := []any{map[string]any{"object": "2 0 R"}}
	want := map[string]Destination{"section*.5": {Page: 1, X: 186.479, Y: 792.0 - point[3].(float64)}}
	if got := objects.named(pages, wanted); !maps.Equal(got, want) {
		t.Fatalf("destinations = %v, want %v", got, want)
	}
}

func TestDestinationInheritsMediaBoxFromPageTree(t *testing.T) {
	objects := destinationObjects{
		"obj:2 0 R": map[string]any{"value": map[string]any{"/Parent": "3 0 R"}},
		"obj:3 0 R": map[string]any{"value": map[string]any{"/Parent": "4 0 R"}},
		"obj:4 0 R": map[string]any{"value": map[string]any{"/MediaBox": "5 0 R"}},
		"obj:5 0 R": map[string]any{"value": []any{int64(10), int64(20), int64(610), int64(820)}},
	}
	point := []any{"2 0 R", "/XYZ", int64(100), int64(600), nil}
	want := Destination{Page: 1, X: 90, Y: 220}
	if got, ok := objects.point(point, map[any]int{"2 0 R": 1}); !ok || got != want {
		t.Fatalf("destination = %+v (%t), want %+v", got, ok, want)
	}
}
