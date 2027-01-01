package tablemodel

import (
	"math"
	"testing"
)

// turnedGrid is a cell of glyphs 5 pt wide on the baselines of its lines, two on each, painted under the transformations; those of its row
// come first.
func turnedGrid(row, own []any, baselines ...int64) (*TableRecords, map[string]any) {
	glyphs := []any{}
	for _, base := range baselines {
		for at := range int64(2) {
			glyphs = append(glyphs, map[string]any{"cell": int64(3), "baseline_sp": []any{(100 + 5*at) * pt, base * pt}, "width_sp": 5 * pt, "size_sp": 10 * pt,
				"transform": own})
		}
	}
	cell := map[string]any{"source_cell": int64(3), "content": []any{words("ab")}}
	return &TableRecords{Grid: map[string]any{"native_fragments": []any{map[string]any{
		"rows":   []any{map[string]any{"transform": row, "cells": []any{map[string]any{"cell": int64(3)}}}},
		"glyphs": glyphs,
	}}}}, cell
}

func matrix(a, b, c, d float64) []any { return []any{a, b, c, d, 100 * pt, 50 * pt} }

func TestTurnedTextOfACell(t *testing.T) {
	quarter, slant, scale := matrix(0, 1, -1, 0), matrix(0.5, 0.86603, -0.86603, 0.5), matrix(0.55, 0, 0, 0.55)
	for name, test := range map[string]struct {
		row, own []any
		degrees  float64
	}{
		"\\rotatebox{90}":                    {nil, []any{quarter}, 90},
		"\\rotatebox{60}":                    {nil, []any{slant}, 60},
		"\\rotatebox{-90}":                   {nil, []any{matrix(0, -1, 1, 0)}, -90},
		"level text":                         {nil, nil, 0},
		"in a scaled table":                  {[]any{scale}, []any{scale, slant}, 60},
		"in a table turned as a whole":       {[]any{quarter}, []any{quarter, slant}, 60},
		"level in a table turned as a whole": {[]any{quarter}, nil, 0},
		"a mirrored word":                    {nil, []any{matrix(-1, 0, 0, 1)}, 0},
		"\\scalebox{0.55}":                   {nil, []any{scale}, 0},
	} {
		records, cell := turnedGrid(test.row, test.own, 50)
		turn := records.TurnOf(cell)
		if got := turn.Angle * 180 / math.Pi; math.Abs(got-test.degrees) > 0.1 {
			t.Errorf("%s: %.1f degrees, want %.1f", name, got, test.degrees)
		}
		if turn.Turned() != (test.degrees != 0) {
			t.Errorf("%s: turned %v", name, turn.Turned())
		}
	}
	records, cell := turnedGrid(nil, []any{quarter}, 50)
	cell["content"] = []any{map[string]any{"type": "image"}}
	if records.TurnOf(cell).Turned() {
		t.Error("a cell with a picture is turned")
	}
}

// The box of the text is its lines, seen from the point they are turned about; turned by a right angle its height is its width.
func TestBoxOfATurnedText(t *testing.T) {
	records, cell := turnedGrid(nil, []any{matrix(0, 1, -1, 0)}, 38, 50)
	turn := records.TurnOf(cell)
	unit := float64(pt)
	want := CellTurn{Angle: math.Pi / 2, Above: 20.5 * unit, Width: 10 * unit, Height: 24 * unit, Line: 12 * unit, Lines: 2}
	if turn != want {
		t.Fatalf("%+v, want %+v", turn, want)
	}
	left, bottom, right, top := turn.Bounds()
	for _, side := range [][2]float64{{left, -20.5}, {bottom, 0}, {right, 3.5}, {top, 10}} {
		if math.Abs(side[0]/unit-side[1]) > 0.001 {
			t.Errorf("the turned box is %.1f %.1f %.1f %.1f pt", left/unit, bottom/unit, right/unit, top/unit)
		}
	}
}
