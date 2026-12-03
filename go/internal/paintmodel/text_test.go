package paintmodel

import (
	"errors"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

func textProofRecord() map[string]any {
	return map[string]any{
		"status": "native_text_paint_verified", "color": Color, "pages": int64(1), "glyphs": int64(1),
		"pdf_sha256": proofDigest, "helper_sha256": proofDigest, "trace_sha256": proofDigest,
	}
}

func TestTextPaintRefusals(t *testing.T) {
	for _, test := range []struct {
		message string
		change  func(document, proof, total map[string]any)
	}{
		{"Invalid native text paint proof", func(d, _, _ map[string]any) { d["text_paint"] = true }},
		{"Invalid native text paint proof", func(_, p, _ map[string]any) { p["canvas"] = "#ffffff" }},
		{"Invalid native text paint proof", func(_, p, _ map[string]any) { p["backdrops"] = []any{} }},
		{"Invalid native text paint proof", func(_, p, _ map[string]any) { p["inks"] = nil }},
		{"Invalid native text paint proof", func(_, p, _ map[string]any) { p["pages"] = 1.0 }},
		{"Invalid native text paint proof", func(_, p, _ map[string]any) { p["trace_sha256"] = "bad" }},
		{"Text paint media profile requires retained PDF media", func(_, p, _ map[string]any) {
			p["schema_version"], p["group_profile"] = TextVersion, MediaGroupProfile
		}},
		{`key not found: "nodes"`, func(d, _, _ map[string]any) { delete(d, "nodes") }},
		{"expected an object, got bool", func(d, _, _ map[string]any) { d["fonts"] = true }},
		{`key not found: "pdf_sha256"`, func(d, _, _ map[string]any) { d["fonts"] = map[string]any{} }},
		{"Text paint belongs to another PDF", func(d, _, _ map[string]any) {
			d["table_paint"] = map[string]any{"pdf_sha256": otherDigest}
		}},
		{"Text paint and physical page totals differ", func(_, _, n map[string]any) { n["count"] = int64(2) }},
		{"Text paint and physical page totals differ", func(_, _, n map[string]any) { n["pdf_sha256"] = otherDigest }},
	} {
		t.Run(test.message, func(t *testing.T) {
			proof := textProofRecord()
			total := map[string]any{"type": "document_page_total", "count": int64(1), "pdf_sha256": proofDigest}
			document := map[string]any{"text_paint": proof, "nodes": map[string]any{"total": total}}
			test.change(document, proof, total)
			assertUnchanged(t, document, func() error { return ValidateText(document) }, test.message)
		})
	}
}

func TestTextPaintPDFMediaAndPageCount(t *testing.T) {
	proof := textProofRecord()
	proof["schema_version"], proof["group_profile"] = TextVersion, MediaGroupProfile
	media := map[string]any{
		"schema_version":  mediamodel.MediaVersion,
		"representations": map[string]any{"original": map[string]any{"mime_type": "application/pdf"}},
	}
	total := map[string]any{"type": "document_page_total", "pdf_sha256": proofDigest, "count": 1.0}
	document := map[string]any{
		"text_paint": proof, "nodes": map[string]any{"total": total},
		"assets": map[string]any{"items": map[string]any{"figure": media}},
	}
	if err := ValidateText(document); err != nil {
		t.Fatal(err)
	}
	big := canonjson.Integer("9223372036854775808")
	proof["pages"], total["count"] = big, big
	if err := ValidateText(document); err != nil {
		t.Fatal(err)
	}
	total["count"] = canonjson.Integer("9223372036854775809")
	assertRefusal(t, ValidateText(document), "Text paint and physical page totals differ")
	total["count"] = big
	if err := ValidateText(document); err != nil {
		t.Fatalf("corrected proof refused: %v", err)
	}
}

func TestSpanColorsReturnsLookupWithoutPartialResult(t *testing.T) {
	grid := map[string]any{"schema_version": tablemodel.Version}
	content := []any{
		map[string]any{"type": "symbol", "color": "#ff0000", "image": map[string]any{"color": "#ffffff"}},
		map[string]any{"type": "rule", "color": "#123456"},
		map[string]any{"type": "table_grid", "grid": grid},
	}
	document := map[string]any{"nodes": map[string]any{"section": map[string]any{"content": content}}}
	colors, err := SpanColors(document)
	assertRefusal(t, err, `key not found: "cells"`)
	var failure stagefail.Failure
	if colors != nil || !errors.As(err, &failure) || !failure.Lookup {
		t.Fatalf("returned colors %v or lost lookup marker: %#v", colors, err)
	}
	grid["cells"] = []any{map[string]any{"content": []any{map[string]any{"color": "#a61916"}}}}
	colors, err = SpanColors(document)
	if err != nil || !slices.Equal(colors, []string{"#a61916", "#ff0000", "#ffffff"}) {
		t.Fatalf("colors %v: %v", colors, err)
	}
}

func TestGridInkRefusals(t *testing.T) {
	for _, test := range []struct {
		cells   any
		message string
	}{
		{true, "expected an array, got bool"},
		{[]any{int64(1)}, "expected an object, got int64"},
		{[]any{map[string]any{"content": "bad"}}, "expected an array, got string"},
		{[]any{map[string]any{"content": []any{true}}}, "expected an object, got bool"},
	} {
		grid := map[string]any{"schema_version": tablemodel.Version, "cells": test.cells}
		assertUnchanged(t, grid, func() error {
			ink, err := ReadGridInk(grid)
			if ink.Table() != "" || ink.cells != nil {
				t.Fatal("refused grid exposed partial ink")
			}
			return err
		}, test.message)
	}
	for _, invalid := range []string{"bad", "#zz0000"} {
		ink, err := ReadGridInk(inkGrid(invalid))
		if err != nil {
			t.Fatal(err)
		}
		_, err = ink.Color()
		assertRefusal(t, err, `Invalid table ink "`+invalid+`"`)
	}
}
