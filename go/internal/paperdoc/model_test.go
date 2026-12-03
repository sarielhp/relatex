package paperdoc

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// TestModelRoundTrip: every document.json under RELATEX_DOCUMENTS (a glob) reads into the typed model and writes
// back byte for byte.
func TestModelRoundTrip(t *testing.T) {
	pattern := os.Getenv("RELATEX_DOCUMENTS")
	if pattern == "" {
		t.Skip("RELATEX_DOCUMENTS names no documents")
	}
	files, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, file := range files {
		data := readDocument(t, file)
		if data == nil {
			continue
		}
		want, _ := canonjson.Marshal(data)
		got, err := canonjson.Marshal(FromMap(data).Map())
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(want, got) {
			t.Errorf("%s: round trip differs", file)
		}
		checked++
	}
	t.Logf("%d documents round-trip", checked)
}

func readDocument(t *testing.T, file string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	value, err := canonjson.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	data, ok := value.(map[string]any)
	if payload, wrapped := data["payload"].(map[string]any); ok && wrapped {
		data, ok = payload["document"].(map[string]any)
	}
	if !ok || data["nodes"] == nil {
		return nil
	}
	return data
}

// TestModelKeepsUnknownKeys: a key the model does not know, or a value of another type, stays as it was.
func TestModelKeepsUnknownKeys(t *testing.T) {
	cases := []map[string]any{
		{"type": "text", "text": "a", "unknown": int64(3), "line_break": false},
		{"type": "image", "width_sp": "wide", "decorative": "yes", "style": map[string]any{"series": "b", "odd": true}},
		{"type": "table_grid", "grid": map[string]any{"schema_version": "table-2", "cells": []any{map[string]any{"row": int64(0), "content": []any{},
			"children": []any{}, "fill": "#fff"}}, "header_rows": []any{"x"}}},
	}
	for _, span := range cases {
		got, _ := canonjson.Marshal(SpanFromMap(span).Map())
		want, _ := canonjson.Marshal(span)
		if !bytes.Equal(got, want) {
			t.Errorf("got %s want %s", got, want)
		}
	}
	node := map[string]any{"id": "n", "type": "math_row", "children": []any{}, "tag": nil, "index": int64(1),
		"provenance": map[string]any{"inspection_key": "k", "source_hint": "unavailable"}, "semantics": map[string]any{"kind": "heading", "new": int64(1)}}
	got, _ := canonjson.Marshal(NodeFromMap(node).Map())
	want, _ := canonjson.Marshal(node)
	if !bytes.Equal(got, want) {
		t.Errorf("node: got %s want %s", got, want)
	}
}
