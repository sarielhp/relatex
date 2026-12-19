package pdfpaint

import (
	"encoding/json"
	"maps"
	"testing"
)

func TestNamedPDFDestinationsRequireUniquePlacedXYZPoints(t *testing.T) {
	objects := destinationObjects{
		"trailer":   json.RawMessage(`{"value":{"/Root":"1 0 R"}}`),
		"obj:1 0 R": json.RawMessage(`{"value":{"/Names":{"/Dests":"3 0 R"}}}`),
		"obj:2 0 R": json.RawMessage(`{"value":{"/MediaBox":[0,0,612,792]}}`),
		"obj:3 0 R": json.RawMessage(`{"value":{"/Kids":["4 0 R"]}}`),
		"obj:4 0 R": json.RawMessage(`{"value":{"/Names":["u:section*.5","5 0 R","u:duplicate",["2 0 R","/XYZ",186.479,480.936,null],"u:duplicate",["2 0 R","/XYZ",186.479,480.936,null],"u:missing-point",["2 0 R","/XYZ",null,480.936,null],"u:wrong-page",["7 0 R","/XYZ",186.479,480.936,null]]}}`),
		"obj:5 0 R": json.RawMessage(`{"value":{"/D":["2 0 R","/XYZ",186.479,480.936,null]}}`),
	}
	wanted := map[string]bool{"section*.5": true, "duplicate": true, "missing-point": true, "wrong-page": true, "absent": true}
	pages := []qpdfPageEntry{{Object: "2 0 R"}}
	want := map[string]Destination{"section*.5": {Page: 1, X: 186.479, Y: 792.0 - 480.936}}
	if got := objects.named(pages, wanted); !maps.Equal(got, want) {
		t.Fatalf("destinations = %v, want %v", got, want)
	}
}

func TestDestinationInheritsMediaBoxFromPageTree(t *testing.T) {
	objects := destinationObjects{
		"obj:2 0 R": json.RawMessage(`{"value":{"/Parent":"3 0 R"}}`),
		"obj:3 0 R": json.RawMessage(`{"value":{"/Parent":"4 0 R"}}`),
		"obj:4 0 R": json.RawMessage(`{"value":{"/MediaBox":"5 0 R"}}`),
		"obj:5 0 R": json.RawMessage(`{"value":[10,20,610,820]}`),
	}
	point := json.RawMessage(`["2 0 R","/XYZ",100,600,null]`)
	want := Destination{Page: 1, X: 90, Y: 220}
	if got, ok := objects.point(point, map[string]int{"2 0 R": 1}); !ok || got != want {
		t.Fatalf("destination = %+v (%t), want %+v", got, ok, want)
	}
}
