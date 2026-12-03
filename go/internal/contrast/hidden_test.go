package contrast

import (
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// White text on the page is hidden by its author (papers 236 and 587): it is not adjusted. A
// visible light grey still is, and white inside a table (a cell may paint behind it) is not hidden.
func TestHiddenInksAreNotAdjusted(t *testing.T) {
	span := func(color string) any { return map[string]any{"type": "text", "text": "x", "color": color} }
	cell := map[string]any{"id": "c1", "content": []any{span("#fefefe")}}
	grid := map[string]any{"type": "table_grid", "grid": map[string]any{"schema_version": tablemodel.Version, "cells": []any{cell}}}
	document := map[string]any{"nodes": map[string]any{"p": map[string]any{"type": "paragraph",
		"content": []any{span("#ffffff"), span("#fdfdfd"), span("#e0e0e0"), grid}}}}
	hidden := Hidden(document)
	if !hidden["#ffffff"] || !hidden["#fdfdfd"] || hidden["#e0e0e0"] || hidden["#fefefe"] {
		t.Fatalf("hidden = %v", hidden)
	}
	adjusted := map[string]bool{}
	for _, value := range Adjustments(document)["items"].([]any) {
		adjusted[value.(map[string]any)["ink"].(string)] = true
	}
	if adjusted["#ffffff"] || adjusted["#fdfdfd"] || !adjusted["#e0e0e0"] || !adjusted["#fefefe"] {
		t.Fatalf("adjusted = %v", adjusted)
	}
}

// A heading in white is a beamer frame title on its painted bar (decision 095): it is not hidden.
func TestHeadingInksAreNotHidden(t *testing.T) {
	white := map[string]any{"type": "text", "text": "x", "color": "#ffffff"}
	document := map[string]any{"nodes": map[string]any{"h": map[string]any{"type": "heading", "content": []any{white}},
		"p": map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "y", "color": "#fdfdfd"}}}}}
	if hidden := Hidden(document); hidden["#ffffff"] || !hidden["#fdfdfd"] {
		t.Fatalf("hidden = %v", hidden)
	}
}
