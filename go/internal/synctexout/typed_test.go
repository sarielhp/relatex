package synctexout

import (
	"maps"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/bundle"
	"github.com/sarielhp/relatex/internal/sourcemap"
	"github.com/sarielhp/relatex/internal/stagefail"
)

const testDigest = "0000000000000000000000000000000000000000000000000000000000000000"

// testMap is a one-word source map on page 1 of main.tex; origin overrides the word's origin fields.
func testMap(origin map[string]any, pages bool) map[string]any {
	base := map[string]any{"file": "main.tex", "line": int64(3), "precision": "line", "source_sha256": testDigest}
	maps.Copy(base, origin)
	m := map[string]any{"pdf_sha256": testDigest, "source_files": map[string]any{"main.tex": testDigest},
		"words": []any{map[string]any{"id": "w1", "page": int64(1), "text": "Word", "boxes": []any{[]any{10.0, 20.0, 30.0, 32.0}},
			"baseline": []any{10.0, 30.0}, "origins": []any{base}}}}
	if pages {
		m["pages"] = []any{map[string]any{"number": int64(1), "width": 612.0, "height": 792.0}}
	}
	return m
}

func wordText(t *testing.T, layout *bundle.PageGeometry, m map[string]any) string {
	t.Helper()
	decoded, err := sourcemap.Decode(m)
	if err != nil {
		panic(err)
	}
	writer := newWordSynctex(layout, decoded)
	return string(joinLines(writer.generate()))
}

func joinLines(file *SynctexFile) []byte {
	out := []byte{}
	for _, line := range file.lines {
		out = append(out, line...)
	}
	return out
}

func failure(body func()) (message string, lookup bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			f, _ := recovered.(stagefail.Failure)
			message, lookup = f.Message, f.Lookup
		}
	}()
	body()
	return "", false
}

func TestWordLinkColumnPrecedence(t *testing.T) {
	cases := []struct {
		name   string
		origin map[string]any
		link   string
	}{
		{"line precision has no column", nil, "(1,3:"},
		{"a placed precision takes its first character", map[string]any{"precision": "exact", "characters": []any{int64(4), int64(8)}}, "(1,3,5:"},
		{"the native hint's column and line win", map[string]any{"precision": "exact", "characters": []any{int64(4), int64(8)},
			"native_hint": map[string]any{"line": int64(9), "column": int64(7)}}, "(1,9,7:"},
		{"a null hint column falls back to native_column", map[string]any{"native_hint": map[string]any{"line": int64(9), "column": nil},
			"native_column": int64(2)}, "(1,9,2:"},
		{"a zero column is placed", map[string]any{"precision": "math", "characters": []any{int64(0), int64(1)},
			"native_hint": map[string]any{"column": int64(0)}}, "(1,3,1:"},
		{"a hint that is no object is ignored", map[string]any{"native_hint": "7"}, "(1,3:"},
	}
	for _, c := range cases {
		text := wordText(t, nil, testMap(c.origin, true))
		if !strings.Contains(text, c.link) {
			t.Errorf("%s: no %q in\n%s", c.name, c.link, text)
		}
	}
}

func TestWordReadsTheLayoutPagesWhenTheMapHasNone(t *testing.T) {
	layout := &bundle.PageGeometry{PDFSHA256: testDigest, HasPages: true, Pages: []sourcemap.Page{{Number: 1, Width: 100, Height: 200}}}
	text := wordText(t, layout, testMap(nil, false))
	if !strings.Contains(text, "{1\n[1,1:0,13156352:6578176,13156352,0\n") {
		t.Fatalf("page record from the layout's size missing:\n%s", text)
	}
	if message, lookup := failure(func() { wordText(t, &bundle.PageGeometry{PDFSHA256: testDigest}, testMap(nil, false)) }); message != `key not found: "pages"` || !lookup {
		t.Fatalf("a layout decoded without pages: %q %v", message, lookup)
	}
	if message, _ := failure(func() { wordText(t, nil, testMap(nil, false)) }); message != "Word SyncTeX has no pages" {
		t.Fatalf("no pages at all: %q", message)
	}
}

func TestWordRefusesAnotherPDFsLayout(t *testing.T) {
	other := &bundle.PageGeometry{PDFSHA256: strings.Repeat("1", 64)}
	if message, _ := failure(func() { wordText(t, other, testMap(nil, true)) }); message != "Word SyncTeX PDF bindings differ" {
		t.Fatalf("got %q", message)
	}
}

func TestWordFailuresWhereTheMapReadersFailed(t *testing.T) {
	cases := []struct {
		name    string
		origin  map[string]any
		message string
	}{
		{"placed without characters", map[string]any{"precision": "exact"}, `key not found: "characters"`},
		{"placed with no characters", map[string]any{"precision": "exact", "characters": []any{}}, "index 0 outside of array bounds: 0...0"},
	}
	for _, c := range cases {
		if message, lookup := failure(func() { wordText(t, nil, testMap(c.origin, true)) }); message != c.message || !lookup {
			t.Errorf("%s: %q %v", c.name, message, lookup)
		}
	}
	reversed := testMap(nil, true)
	reversed["words"].([]any)[0].(map[string]any)["boxes"] = []any{[]any{30.0, 20.0, 10.0, 32.0}}
	if message, _ := failure(func() { wordText(t, nil, reversed) }); message != "Reversed geometry box" {
		t.Errorf("reversed box: %q", message)
	}
	baseless := testMap(nil, true)
	delete(baseless["words"].([]any)[0].(map[string]any), "baseline")
	if message, lookup := failure(func() { wordText(t, nil, baseless) }); message != `key not found: "baseline"` || !lookup {
		t.Errorf("no baseline: %q %v", message, lookup)
	}
}

func TestWordCountsAWordWithoutAKnownSourceAsUnmapped(t *testing.T) {
	m := testMap(nil, true)
	words := m["words"].([]any)
	other := map[string]any{"id": "w2", "page": int64(1), "text": "x", "boxes": []any{[]any{1.0, 2.0, 3.0, 4.0}},
		"origins": []any{map[string]any{"file": "other.tex", "line": int64(1), "precision": "line"}}}
	m["words"] = append(words, other)
	decoded, err := sourcemap.Decode(m)
	if err != nil {
		t.Fatal(err)
	}
	writer := newWordSynctex(nil, decoded)
	writer.generate()
	if writer.mapped != 1 || writer.unmapped != 1 || writer.boxCount != 1 {
		t.Fatalf("mapped %d unmapped %d boxes %d", writer.mapped, writer.unmapped, writer.boxCount)
	}
}
