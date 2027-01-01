package paintmodel

import (
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

func numberedGrid() map[string]any {
	text := func(number int64, colors ...any) map[string]any {
		content := []any{}
		for _, color := range colors {
			span := map[string]any{"type": "text", "text": "x"}
			if color != nil {
				span["color"] = color
			}
			content = append(content, span)
		}
		return map[string]any{"source_cell": number, "content": content}
	}
	return map[string]any{"schema_version": tablemodel.Version, "cells": []any{
		text(1, "#a61916"), text(2, "#23373b"), text(3, nil), text(4, "#23373b", "#a61916"),
		map[string]any{"source_cell": int64(5), "content": []any{map[string]any{"type": "math", "node": "n"}}},
	}}
}

// A glyph paints its cell's own ink (slides/0016 page 59: one cell #a61916 among #23373b ones); a cell of two inks
// has none to bind; a cell with no text takes the table's ink, which a table of several inks does not have.
func TestInksGlyphByCell(t *testing.T) {
	inks := testGridInks(t, numberedGrid())
	cases := []struct {
		cell int64
		want string
	}{
		{int64(1), "#a61916"}, {int64(2), "#23373b"}, {int64(3), ""}, {int64(4), MixedInk}, {int64(5), ""}, {0, ""}, {int64(9), ""},
	}
	for _, test := range cases {
		if got := inks.Glyph(NativeGlyphInput{Cell: test.cell, HasCell: test.cell != 0}); got != test.want {
			t.Errorf("cell %v: ink %q, want %q", test.cell, got, test.want)
		}
	}
	// A glyph the collector read keeps the fill it was painted in, black included, whatever its cell says.
	for _, test := range []struct{ color, want string }{{"#23373b", "#23373b"}, {"#000000", ""}} {
		if got := inks.Glyph(NativeGlyphInput{Color: test.color, HasColor: true, Cell: 1, HasCell: true}); got != test.want {
			t.Errorf("read %s: ink %q, want %q", test.color, got, test.want)
		}
	}
	single := testGridInks(t, inkGrid("#23373b", "#23373b"))
	if got := single.Glyph(NativeGlyphInput{}); got != "#23373b" {
		t.Errorf("a table of one ink: %q", got)
	}
}

// A rule paints the ink its rule_paint record carried into the grid; recorded without one it is black; one that
// could not be recorded (no flow owner and slot) takes the table's ink.
func TestInksRule(t *testing.T) {
	single := testGridInks(t, inkGrid("#23373b"))
	cases := []struct {
		name        string
		color       string
		owner, slot bool
		want        string
	}{
		{"its own ink", "#a61916", true, true, "#a61916"},
		{"recorded black", "", true, true, ""},
		{"the ground of a black box", "#000000", false, false, ""},
		{"unrecordable", "", false, false, "#23373b"},
	}
	for _, test := range cases {
		if got := single.Rule(test.color, test.owner, test.slot); got != test.want {
			t.Errorf("%s: ink %q, want %q", test.name, got, test.want)
		}
	}
}

func testGridInks(t *testing.T, grid map[string]any) *Inks {
	t.Helper()
	ink, err := ReadGridInk(grid)
	if err != nil {
		t.Fatal(err)
	}
	return ink.Inks()
}
