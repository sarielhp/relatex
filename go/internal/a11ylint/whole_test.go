package a11ylint

import (
	"fmt"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

// wallDocument has a figure of nine pictures, and one picture outside of it that is also the figure's second.
func wallDocument() map[string]any {
	assets := map[string]any{}
	image := func(id, name string, line int) map[string]any {
		original := mediamodel.Encoded([]byte(name), "image/png")
		digest := original["sha256"].(string)
		assets[digest] = map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": digest, "representations": map[string]any{"original": original}}
		return map[string]any{"type": "image", "id": id, "source": name + ".png", "source_file": "main.tex", "source_line": int64(line),
			"asset": digest, "width_sp": int64(10), "height_sp": int64(10)}
	}
	cells := []any{}
	for index := range 9 {
		cells = append(cells, image(fmt.Sprintf("i%d", index), fmt.Sprintf("p%d", index), 10+index))
	}
	return map[string]any{"assets": map[string]any{"items": assets}, "block_order": []any{"cells", "alone"}, "nodes": map[string]any{
		"f":     map[string]any{"id": "f", "type": "figure_float", "children": []any{"cells"}},
		"cells": map[string]any{"id": "cells", "type": "paragraph", "children": []any{}, "content": cells},
		"alone": map[string]any{"id": "alone", "type": "paragraph", "children": []any{}, "content": []any{image("i9", "p1", 40)}},
	}}
}

func TestAWholeFigureNeedsOneText(t *testing.T) {
	figures := figdesc.Figures("", wallDocument())
	view := withSilentMembers(nil, figures)
	if len(view.Entries) != 7 || view.Entries["p0"] != nil || view.Entries["p1"] != nil || !view.Entries["p8"].Decorative {
		t.Fatalf("%d silent pictures: %v", len(view.Entries), view.Entries)
	}
	for _, figure := range figures {
		places := describedAt(figure)
		if want := map[bool]int{true: 10, false: 40}[figure.Whole()]; len(places) != 1 || places[0].Line != want {
			t.Errorf("%s (whole: %v) is reported at %v, want line %d", figure.Key, figure.Whole(), places, want)
		}
	}
}
