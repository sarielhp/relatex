package bundle

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// validLayout is a one-page layout-1.0 as ValidateLayout checks it: a measured glyph, a
// synthetic zero-size space and one word bound to the measured glyph.
func validLayout(t *testing.T) map[string]any {
	t.Helper()
	svg := []byte(codecSVG)
	quad := []any{0.0, 0.0, 8.0, 0.0, 0.0, 12.0, 8.0, 12.0}
	space := []any{30.0, 20.0, 30.0, 20.0, 30.0, 20.0, 30.0, 20.0}
	return object{"schema_version": "layout-1.0", "pdf_sha256": strings.Repeat("a", 64),
		"helper_sha256": strings.Repeat("b", 64),
		"coordinates":   object{"unit": "bp", "origin": "top-left", "source": "MuPDF page coordinates"},
		"pages": []any{object{"number": int64(1), "width": 612.0, "height": 792.0,
			"svg": base64.StdEncoding.EncodeToString(svg), "svg_sha256": hexSum(svg),
			"glyphs": []any{
				object{"id": "p1-g1", "text": "f", "size": 10.0,
					"baseline": []any{0.0, 12.0}, "metric_quad": quad, "ink_quad": quad},
				object{"id": "p1-g2", "text": " ", "size": 0.0,
					"baseline": []any{30.0, 20.0}, "metric_quad": space, "ink_quad": space},
			},
			"words": []any{validWord()},
		}},
	}
}

func validWord() object {
	return object{"id": "w1", "page": int64(1), "text": "f", "normalized_text": "f", "box_kind": "ink",
		"boxes":                []any{[]any{0.0, 0.0, 8.0, 12.0}},
		"characters_to_glyphs": []any{object{"glyph": "p1-g1", "characters": []any{int64(0), int64(1)}}}}
}

func TestValidateAcceptsAValidLayout(t *testing.T) {
	layout := validLayout(t)
	ValidateLayout(layout)
	page := asMap(fetchList(layout, "pages")[0])
	if !bytes.Equal(PageSVG(page), []byte(codecSVG)) {
		t.Fatal("PageSVG decoded another page")
	}
	receipt := Validate("../../..", object{"document": bundleDocument(t), "layout": layout})
	if receipt["status"] != "verified" || receipt["nodes"] != int64(1) {
		t.Fatalf("receipt %v", receipt)
	}
}

func TestValidateRefusesBrokenLayouts(t *testing.T) {
	cases := []struct {
		name, want string
		change     func(map[string]any)
	}{
		{"schema", "Unsupported layout schema", func(l map[string]any) { l["schema_version"] = "layout-9.9" }},
		{"coordinates", "Unsupported layout coordinates", func(l map[string]any) { fetchMap(l, "coordinates")["origin"] = "bottom-left" }},
		{"inventory", "Layout physical page inventory differs", func(l map[string]any) { l["pages"] = []any{} }},
		{"number", "Layout physical page inventory differs", func(l map[string]any) { asMap(fetchList(l, "pages")[0])["number"] = int64(2) }},
		{"dimensions", "Invalid layout dimensions", func(l map[string]any) { asMap(fetchList(l, "pages")[0])["width"] = 0.0 }},
		{"svg", "Layout SVG hash differs", func(l map[string]any) { asMap(fetchList(l, "pages")[0])["svg_sha256"] = strings.Repeat("c", 64) }},
		{"glyph", "Duplicate layout glyphs", func(l map[string]any) { pageAppend(l, "glyphs", validGlyph()) }},
		{"geometry", "Invalid native glyph geometry", func(l map[string]any) { asMap(firstGlyph(l))["metric_quad"] = []any{0.0} }},
		{"size", "Invalid native glyph size", func(l map[string]any) { asMap(firstGlyph(l))["size"] = 0.0 }},
		{"word", "Duplicate layout words", func(l map[string]any) { pageAppend(l, "words", validWord()) }},
		{"wordpage", "Word belongs to another page", func(l map[string]any) { asMap(firstWord(l))["page"] = int64(2) }},
		{"dangling", "Word glyph relationship is dangling or repeated", func(l map[string]any) { asMap(firstRelation(l))["glyph"] = "p1-g9" }},
		{"offset", "Word character-to-glyph offsets differ", func(l map[string]any) { asMap(firstRelation(l))["characters"] = []any{int64(0), int64(2)} }},
		{"text", "Word text differs from native glyphs", func(l map[string]any) { asMap(firstWord(l))["text"] = "x" }},
		{"box", "Invalid word box", func(l map[string]any) { asMap(firstWord(l))["boxes"] = []any{[]any{1.0, 0.0, 0.0, 1.0}} }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			payload := throughJSON(t, object{"document": bundleDocument(t), "layout": validLayout(t)})
			test.change(asMap(payload["layout"]))
			expectBundleFailure(t, test.want, func() { Validate("../../..", payload) })
		})
	}
}

func TestWriteLayoutHTMLWritesPagesAndViewerData(t *testing.T) {
	directory := t.TempDir()
	WriteLayoutHTML(validLayout(t), nil, directory, "../../..")
	html, err := os.ReadFile(filepath.Join(directory, "layout.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`aria-label="Page 1"`, `width:612.0pt;height:792.0pt`, `data-word="w1"`,
		`data-fragment="w1"`, `width:8.0pt;height:12.0pt`, `aria-label="f"`} {
		if !strings.Contains(string(html), want) {
			t.Errorf("layout.html lacks %q", want)
		}
	}
	data, err := os.ReadFile(filepath.Join(directory, "viewer-data.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "window.RelatexData=") || !strings.Contains(string(data), `"id":"w1"`) ||
		!strings.Contains(string(data), `"origins":[]`) {
		t.Fatalf("viewer data %s", data)
	}
	if _, err := os.Stat(filepath.Join(directory, "viewer.js")); err != nil {
		t.Fatal(err)
	}
}

// legacySourceMap binds a source-map-1.0 to the layout's words, with one line-precision origin and
// one inferred span.
func legacySourceMap(t *testing.T, layout map[string]any, word object) map[string]any {
	t.Helper()
	digest := strings.Repeat("d", 64)
	return object{"schema_version": "source-map-1.0", "pdf_sha256": fetch(layout, "pdf_sha256"),
		"coordinates": fetch(layout, "coordinates"), "synctex_sha256": digest,
		"source_files": object{"doc.tex": digest},
		"words": []any{object{"id": word["id"], "page": word["page"], "text": word["text"],
			"normalized_text": word["normalized_text"], "box_kind": word["box_kind"],
			"boxes": word["boxes"], "characters_to_glyphs": word["characters_to_glyphs"],
			"origins": []any{
				object{"file": "doc.tex", "precision": "line", "source_sha256": digest, "line": int64(3)},
				object{"file": "doc.tex", "precision": "inferred_span", "source_sha256": digest,
					"line": int64(3), "characters": []any{int64(0), int64(1)},
					"span_units": "Unicode scalar offsets, zero-based half-open"},
			}}},
	}
}

func TestValidateBindsALegacySourceMapToTheLayoutWords(t *testing.T) {
	layout := validLayout(t)
	word := validWord()
	source := legacySourceMap(t, layout, word)
	document := bundleDocument(t)
	validateSourceBinding(sourceFromRecord(source), readField[object](object{"layout": layout}, "layout"), document)
	Validate("../../..", object{"document": document, "layout": layout, "source_map": source})
}

func TestValidateRefusesBrokenSourceMaps(t *testing.T) {
	layout := validLayout(t)
	cases := []struct {
		name, want string
		change     func(map[string]any)
	}{
		{"layout", "Source map has no bound layout", func(s map[string]any) { s["pdf_sha256"] = "other" }},
		{"version", "Unsupported source map schema", func(s map[string]any) { s["schema_version"] = "source-map-9.9" }},
		{"coordinates", "Source map coordinates differ", func(s map[string]any) { s["coordinates"] = object{} }},
		{"escape", "Source map path escapes snapshot", func(s map[string]any) { s["source_files"] = object{"../doc.tex": strings.Repeat("d", 64)} }},
		{"coverage", "Source map word coverage differs from layout", func(s map[string]any) { s["words"] = []any{} }},
		{"geometry", "Source map changed native word geometry", func(s map[string]any) { asMap(fetchList(s, "words")[0])["text"] = "x" }},
		{"precision", "Source map origin identity/precision differs", func(s map[string]any) { asMap(firstOrigin(s))["precision"] = "exact" }},
		{"span", "Invalid inferred source span", func(s map[string]any) {
			asMap(fetchList(s, "words")[0])["origins"] = []any{object{"file": "doc.tex", "precision": "inferred_span", "source_sha256": strings.Repeat("d", 64), "line": int64(3), "characters": []any{int64(0), int64(0)}}}
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			source := throughJSON(t, legacySourceMap(t, layout, validWord()))
			test.change(source)
			field := readField[object](object{"layout": layout}, "layout")
			expectBundleFailure(t, test.want, func() { validateSourceBinding(sourceFromRecord(source), field, bundleDocument(t)) })
		})
	}
}

func firstOrigin(s map[string]any) any {
	return fetchList(asMap(fetchList(s, "words")[0]), "origins")[0]
}

func validGlyph() object {
	return object{"id": "p1-g1", "text": "f", "size": 10.0, "baseline": []any{0.0, 12.0},
		"metric_quad": []any{0.0, 0.0, 8.0, 0.0, 0.0, 12.0, 8.0, 12.0},
		"ink_quad":    []any{0.0, 0.0, 8.0, 0.0, 0.0, 12.0, 8.0, 12.0}}
}

func firstGlyph(l map[string]any) any {
	return fetchList(asMap(fetchList(l, "pages")[0]), "glyphs")[0]
}

func firstWord(l map[string]any) any {
	return fetchList(asMap(fetchList(l, "pages")[0]), "words")[0]
}

func firstRelation(l map[string]any) any {
	return fetchList(asMap(firstWord(l)), "characters_to_glyphs")[0]
}

func pageAppend(l map[string]any, key string, value any) {
	page := asMap(fetchList(l, "pages")[0])
	page[key] = append(fetchList(page, key), value)
}
