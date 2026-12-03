package sourcefonts

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

func TestObservedFontRecordsOwnNestedParameters(t *testing.T) {
	inner := map[string]any{"size": int64(8)}
	row := map[string]any{"kind": "font", "type": "source", "font_name": "cmr10", "psname": nil,
		"parameters": map[string]any{"extra": []any{inner}}}
	sources := ReadSources([]map[string]any{row})
	inner["size"] = int64(9)
	wire := sources[0].evidence(true)
	wire["parameters"].(map[string]any)["extra"].([]any)[0].(map[string]any)["size"] = int64(10)
	const want = `{"font_name":"cmr10","parameters":{"extra":[{"size":8}]},"psname":null}`
	if got, err := canonjson.Marshal(sources[0].evidence(true)); err != nil || string(got) != want {
		t.Fatalf("evidence got %s, %v, want %s", got, err, want)
	}
}

func TestLinkedFontReportCanonicalRoundTrip(t *testing.T) {
	linked := LinkedFontSpec{Name: "f.otf", SHA256: "sha", Format: "opentype", Bytes: 7, Source: "path/f.otf"}
	report := &Report{pdfSHA256: "pdf", items: []fontDescriptor{
		{name: "face", origin: "file", generic: "serif", cssFamily: "", file: &linked},
	}}
	const want = `{"items":[{"css_family":"","families":[],"file":{"bytes":7,"format":"opentype","name":"f.otf","sha256":"sha","source":"path/f.otf"},"font_name":"face","generic":"serif","origin":"file"}],"pdf_sha256":"pdf","qualified":false,"status":"document-fonts-1"}`
	encoded, err := canonjson.Marshal(report.Map())
	if err != nil || string(encoded) != want {
		t.Fatalf("report got %s, %v, want %s", encoded, err, want)
	}
	decoded, err := canonjson.Decode(strings.NewReader(string(encoded)))
	if err != nil {
		t.Fatal(err)
	}
	got, err := canonjson.Marshal(decoded)
	if err != nil || string(got) != want {
		t.Fatalf("round trip got %s, %v, want %s", got, err, want)
	}
}
