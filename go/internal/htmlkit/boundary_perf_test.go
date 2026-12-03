package htmlkit

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestRawDocumentWrappersAvoidFullDocumentDecode(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	// Malformed unrelated nodes would fail full-document decoding, verifying scoped access.
	nodes := map[string]any{
		"unrelated": map[string]any{"type": "paragraph", "children": "not-a-list"},
	}
	for i := range 500 {
		nodes[fmt.Sprintf("p%d", i)] = map[string]any{"id": fmt.Sprintf("p%d", i), "type": "paragraph"}
	}
	nodes["cap1"] = map[string]any{"id": "cap1", "type": "float_caption", "children": []any{"capb"}}
	nodes["capb"] = map[string]any{"id": "capb", "type": "paragraph", "content": []any{
		map[string]any{"type": "text", "text": "Table 1: Summary"},
	}}
	nodes["tblb"] = map[string]any{
		"id": "tblb", "type": "paragraph",
		"content": []any{
			map[string]any{
				"type": "table_grid",
				"id":   "t1",
				"grid": map[string]any{
					"schema_version": "table-2",
					"row_count":      int64(2),
					"column_count":   int64(2),
					"header_rows":    []any{int64(0)},
					"cells": []any{
						map[string]any{"id": "c1", "row": int64(0), "column": int64(0), "rowspan": int64(1), "colspan": int64(1), "role": "header", "children": []any{"p0"}},
						map[string]any{"id": "c2", "row": int64(0), "column": int64(1), "rowspan": int64(1), "colspan": int64(1), "role": "header", "children": []any{"p1"}},
						map[string]any{"id": "c3", "row": int64(1), "column": int64(0), "rowspan": int64(1), "colspan": int64(1), "role": "data", "children": []any{"p2"}},
						map[string]any{"id": "c4", "row": int64(1), "column": int64(1), "rowspan": int64(1), "colspan": int64(1), "role": "data", "children": []any{"p3"}},
					},
				},
			},
		},
	}
	nodes["flt1"] = map[string]any{
		"id": "flt1", "type": "table_float", "children": []any{"cap1", "tblb"},
	}

	style := map[string]any{"font_name": "cmr10"}
	doc := map[string]any{
		"nodes":       nodes,
		"block_order": "not-a-list",
		"language":    map[string]any{"tag": "fr"},
		"fonts": map[string]any{"items": []any{
			map[string]any{
				"font_name":  "cmr10",
				"css_family": "CM",
				"families":   []any{},
				"generic":    "serif",
				"file":       map[string]any{"name": "cm.otf", "format": "opentype"},
			},
		}},
		"assets": map[string]any{
			"items": map[string]any{
				"imgsha": map[string]any{
					"schema_version":  "media-1",
					"source":          "fig.pdf",
					"asset":           "imgsha",
					"representations": []any{},
				},
			},
		},
	}

	if got := FontFamily(doc, style); got != "CM, serif" {
		t.Fatalf("FontFamily = %q", got)
	}
	if len(FontItems(doc)) != 1 {
		t.Fatalf("FontItems len = %d", len(FontItems(doc)))
	}
	if !strings.Contains(SourceFontsCSS(doc), "cm.otf") {
		t.Fatalf("SourceFontsCSS = %q", SourceFontsCSS(doc))
	}
	if got := DocumentLanguage(doc); got != "fr" {
		t.Fatalf("DocumentLanguage = %q", got)
	}
	if English(doc) {
		t.Fatal("English(fr) = true")
	}
	longHTML := LongDescriptionHTML(doc, map[string]any{"id": "im1"}, "Details")
	if !strings.Contains(longHTML, "Details") {
		t.Fatalf("LongDescriptionHTML = %s", longHTML)
	}
	if _, inline := InlinePicture(doc, map[string]any{"type": "image", "source": "a.png"}); inline {
		t.Fatal("InlinePicture = true")
	}
	if got := CaptionLabel(nodes["cap1"].(map[string]any), nodes); got != "Table 1" {
		t.Fatalf("CaptionLabel = %q", got)
	}
	if tags := CaptionTags(nodes["flt1"].(map[string]any), nodes); tags["cap1"] != "figcaption" {
		t.Fatalf("CaptionTags = %v", tags)
	}
	if tbl, capID, named := TableName(root, nodes["flt1"].(map[string]any), nodes); !named || tbl != "t1" || capID != "cap1" {
		t.Fatalf("TableName = %q, %q, %v", tbl, capID, named)
	}
	if names := TableNames(root, nodes); names["t1"] != "cap1" {
		t.Fatalf("TableNames = %v", names)
	}
	if !FigureGrouped(root, nodes["flt1"].(map[string]any), nodes) {
		t.Fatal("FigureGrouped = false")
	}
	if CaptionHasMath(nodes["flt1"].(map[string]any), nodes) {
		t.Fatal("CaptionHasMath = true")
	}
}
