package contrast

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// cellTable is a rich table span whose cells hold content, each with its colortbl fill ("" none).
func cellTable(cells ...map[string]any) map[string]any {
	list := []any{}
	for _, cell := range cells {
		list = append(list, cell)
	}
	return map[string]any{"type": "table_grid", "grid": map[string]any{"schema_version": tablemodel.Version, "cells": list}}
}

func filledCell(fill string, content ...any) map[string]any {
	cell := map[string]any{"content": content}
	if fill != "" {
		cell["fill"] = fill
	}
	return cell
}

// A cell's colortbl fill is behind every span of its content no fill rule of its own covers; a
// table nested in a filled cell sets its unfilled cells on the outer fill (the browser shows that
// cell's background through them), and a malformed fill is none.
func TestCellFillsAreBehindTheirContent(t *testing.T) {
	if CellFill(map[string]any{"fill": "#333333"}) != "#333333" || CellFill(map[string]any{"fill": "red"}) != "" || CellFill(map[string]any{}) != "" {
		t.Error("CellFill reads only a #rrggbb fill")
	}
	on := BehindOn([]any{colored("#ffffff"), fillRule("#ffff00", 400000), colored("#000080"), colored("#000080")}, "#333333", nil)
	if !slices.Equal(on, []string{"#333333", "#333333", "#ffff00", "#333333"}) {
		t.Errorf("behind on a cell fill = %v", on)
	}
	nested := cellTable(filledCell("", colored("#ffffff")))
	outer := cellTable(filledCell("#1f3864", colored("#ffffff"), nested), filledCell("", colored("#808080")))
	document := map[string]any{"nodes": map[string]any{"t": map[string]any{"type": "paragraph", "content": []any{outer}}}}
	inks := Inks(document)
	if !slices.Equal(inks["#ffffff"], []string{"fill:#1f3864"}) || !slices.Equal(inks["#808080"], []string{"page"}) {
		t.Errorf("inks = %v", inks)
	}
	if fills := Fills(document); !slices.Equal(fills, []string{"#1f3864"}) {
		t.Errorf("fills = %v", fills)
	}
}

// White on a dark cell reads: no adjustment and no hidden ink. Grey on a light grey cell fails
// there and is adjusted against that fill (darker, decision 099), apart from its page use.
func TestInksOnCellFillsAreAdjustedAgainstTheCell(t *testing.T) {
	table := cellTable(filledCell("#333333", colored("#ffffff")), filledCell("#dfdfdf", colored("#808080")))
	document := map[string]any{"nodes": map[string]any{
		"t": map[string]any{"type": "paragraph", "content": []any{table}},
		"p": map[string]any{"type": "paragraph", "content": []any{colored("#808080")}},
	}}
	record := Adjustments(document)
	items := record["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("items = %v", items)
	}
	onFill := items[1].(map[string]any)
	if onFill["fill"] != "#dfdfdf" || onFill["ink"] != "#808080" {
		t.Fatalf("fill item = %v", onFill)
	}
	adjusted, _ := Parse(onFill["adjusted"].(string))
	fill, _ := Parse("#dfdfdf")
	if Ratio(adjusted, fill) < TextRatio {
		t.Errorf("adjusted %v reads %.2f on the cell", onFill["adjusted"], Ratio(adjusted, fill))
	}
	if Hidden(document)["#ffffff"] {
		t.Error("white on a dark cell is painted, not hidden")
	}
}

// On a page canvas (decision 107) a cell's own fill is innermost: text in a filled cell is on the
// cell, text in an unfilled cell and outside the table on the canvas.
func TestCellFillIsInsideThePageCanvas(t *testing.T) {
	table := cellTable(filledCell("#ffff00", colored("#808080")), filledCell("", colored("#202020")))
	document := map[string]any{"text_paint": map[string]any{"canvas": "#23373b"}, "nodes": map[string]any{
		"t": map[string]any{"type": "paragraph", "content": []any{table, colored("#ffffff")}},
	}}
	inks := Inks(document)
	if !slices.Equal(inks["#808080"], []string{"fill:#ffff00"}) || !slices.Equal(inks["#202020"], []string{"fill:#23373b"}) ||
		!slices.Equal(inks["#ffffff"], []string{"fill:#23373b"}) {
		t.Errorf("inks = %v", inks)
	}
	if fills := Fills(document); !slices.Equal(fills, []string{"#23373b", "#ffff00"}) {
		t.Errorf("fills = %v", fills)
	}
}
