package tables

import (
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// isolationStyles satisfies ClassicStyleAdapter without reading a catalog: the tests
// exercise ownership of the decoded records, not text styling.
type isolationStyles struct{}

func (isolationStyles) OwnerFallbackFontID(any) (any, bool) { return nil, false }

func (isolationStyles) TextRuns([]FlowItem, bool) []*Span { return nil }

func classicBorder(x, width, height, depth int64) *classicVerticalBorder {
	return &classicVerticalBorder{VerticalBorder: tablemodel.VerticalBorder{
		X: x, Width: width, Height: height, Depth: depth,
	}}
}

func TestSpanCloneDeepCopiesGridsAndPublished(t *testing.T) {
	published := map[string]any{
		"type": "table_grid",
		"grid": map[string]any{"labels": []any{"a"}},
	}
	original := &Span{
		Type:      "table_grid",
		Published: func() map[string]any { return published },
		ClassicGrid: &ClassicGrid{
			Preamble: "|l|", WidthSP: int64(20),
			Rows: [][]*classicCellRecord{{{
				Text: "A", WidthSP: int64(20), HeightSP: int64(10), DepthSP: int64(0), FontSize: int64(655360),
				Borders: []*classicVerticalBorder{classicBorder(0, 2, 10, 0)},
			}}},
			HorizontalBorders: []*classicHorizontalBorder{{HorizontalBorder: tablemodel.HorizontalBorder{
				AfterRow: int64(1), Width: int64(20), Height: int64(2), Depth: int64(0),
			}}},
		},
		Grid: &RichGrid{
			SchemaVersion: "table-2", RowCount: 1, ColumnCount: 1,
			Cells: []*GridCell{{ID: "c1", Rowspan: 1, Colspan: 1, Fill: "#ffffff"}},
			NativeFragments: []*NativeFragment{{Page: int64(1), Rules: []*NativeRule{
				{RectSP: []any{int64(0), int64(1), int64(2), int64(3)}},
			}}},
		},
	}
	clone := original.Clone()
	clone.ClassicGrid.Rows[0][0].Borders[0].X = int64(99)
	clone.ClassicGrid.HorizontalBorders[0].AfterRow = int64(99)
	clone.Grid.Cells[0].Fill = "#000000"
	clone.Grid.NativeFragments[0].Rules[0].RectSP[0] = int64(99)
	clone.Raw["grid"].(map[string]any)["labels"].([]any)[0] = "edited"

	if original.ClassicGrid.Rows[0][0].Borders[0].X != int64(0) ||
		original.ClassicGrid.HorizontalBorders[0].AfterRow != int64(1) {
		t.Fatalf("clone edited the original classic grid: %+v", original.ClassicGrid)
	}
	if original.Grid.Cells[0].Fill != "#ffffff" ||
		original.Grid.NativeFragments[0].Rules[0].RectSP[0] != int64(0) {
		t.Fatalf("clone edited the original rich grid: %+v", original.Grid)
	}
	if got := published["grid"].(map[string]any)["labels"].([]any)[0]; got != "a" {
		t.Fatalf("clone edited the published fields: %v", got)
	}
}

func classicSnapshotFixture() classicSnapshot {
	borders := []*classicHorizontalBorder{{
		HorizontalBorder: tablemodel.HorizontalBorder{AfterRow: int64(1), Width: int64(20), Height: int64(2), Depth: int64(0)},
		recordFields:     recordFields{extra: map[string]any{"rule_ext": map[string]any{"values": []any{int64(1)}}}},
	}}
	return classicSnapshot{
		preamble: "|l|", width: 20, borders: borders,
		rows: []classicEvidenceRow{{width: 20, height: 10, depth: 0, cells: []classicEvidenceCell{{
			width: 20, height: 10, depth: 0, font: 655360,
			borders: []*classicVerticalBorder{classicBorder(0, 2, 10, 0), classicBorder(18, 2, 10, 0)},
			runs:    []classicSlotRange{{owner: int64(1), first: 1, last: 1}},
		}}}},
	}
}

func TestClassicSnapshotProjectionCopiesBorders(t *testing.T) {
	snapshot := classicSnapshotFixture()
	owners := []FlowOwner{{Owner: int64(1), Items: []FlowItem{
		{Type: "text", Text: "A", HasText: true, OnlyTextFields: true},
		{Type: "unsupported", Text: "[rule]", HasText: true, Space: "", HasSpace: true},
	}}}
	first := newGrid(snapshot, owners, isolationStyles{}).decode()
	first.Rows[0][0].Borders[0].X = int64(99)
	first.Rows[0][0].Borders[1].Width = int64(99)
	first.HorizontalBorders[0].AfterRow = int64(99)
	first.HorizontalBorders[0].extra["rule_ext"].(map[string]any)["values"].([]any)[0] = int64(99)

	second := newGrid(snapshot, owners, isolationStyles{}).decode()
	if second.Rows[0][0].Borders[0].X != int64(0) || second.Rows[0][0].Borders[1].Width != int64(2) {
		t.Fatalf("second projection saw the first projection's vertical border edits: %+v", second.Rows[0][0].Borders)
	}
	if second.HorizontalBorders[0].AfterRow != int64(1) ||
		snapshot.borders[0].extra["rule_ext"].(map[string]any)["values"].([]any)[0] != int64(1) {
		t.Fatalf("second projection saw the first projection's horizontal border edits: %+v", second.HorizontalBorders[0])
	}
}

func TestBuildFragmentDeepCopiesRowsGlyphsRules(t *testing.T) {
	row := &NativeRow{
		Table: int64(1), Page: int64(1), OriginSP: []any{int64(0)},
		Cells: []*NativeRowCell{{Cell: int64(1)}},
	}
	builder := &rich{events: []RichEvent{
		{Type: "glyphs", Table: int64(1), Page: int64(1), Glyphs: []NativeGlyph{
			{Cell: int64(1), Text: "A", BaselineSP: []any{int64(0), int64(1)}},
		}},
		{Type: "rule", Table: int64(1), Page: int64(1), Rule: &NativeRule{
			RectSP: []any{int64(0), int64(1), int64(2), int64(3)},
		}},
	}}
	built := builder.fragments(int64(1), []*NativeRow{row}, nil)
	if len(built) != 1 || len(built[0].Rows) != 1 || len(built[0].Glyphs) != 1 || len(built[0].Rules) != 1 {
		t.Fatalf("fragments = %+v", built)
	}
	built[0].Rows[0].OriginSP[0] = int64(99)
	built[0].Rows[0].Cells[0].Cell = int64(99)
	built[0].Glyphs[0].BaselineSP[0] = int64(99)
	built[0].Rules[0].RectSP[0] = int64(99)

	second := builder.fragments(int64(1), []*NativeRow{row}, nil)
	if row.OriginSP[0] != int64(0) || row.Cells[0].Cell != int64(1) ||
		builder.events[0].Glyphs[0].BaselineSP[0] != int64(0) || builder.events[1].Rule.RectSP[0] != int64(0) {
		t.Fatal("fragment edits reached the source rows, glyphs or rules")
	}
	if second[0].Rows[0].OriginSP[0] != int64(0) || second[0].Rows[0].Cells[0].Cell != int64(1) ||
		second[0].Glyphs[0].BaselineSP[0] != int64(0) || second[0].Rules[0].RectSP[0] != int64(0) {
		t.Fatalf("second fragment saw the first fragment's edits: %+v", second[0])
	}
}

func TestDecodeRichStreamDetachesCallerContainers(t *testing.T) {
	cell := map[string]any{
		"id": int64(1), "table": int64(1), "row": int64(0), "column": int64(0), "kind": "cell",
		"colspan": int64(1), "rowspan": int64(1), "vertical_align": nil,
		"padding_sp": map[string]any{"top": []any{int64(1)}},
	}
	listed := map[string]any{"nested": map[string]any{"values": []any{int64(2)}}}
	input, err := DecodeRichStream([]map[string]any{
		{"kind": "stream", "features": []any{"tables-0.2"}},
		{"kind": "rich_table", "type": "cell", "seq": int64(1), "source": "native-tex", "cell": cell},
		{"kind": "rich_table", "type": "row", "seq": int64(2), "source": "native-tex",
			"table": int64(1), "page": int64(1), "cells": []any{listed}},
	})
	if err != nil || len(input.Events) != 2 {
		t.Fatalf("DecodeRichStream = %v, %v", input, err)
	}
	input.Events[0].Cell.(map[string]any)["padding_sp"].(map[string]any)["top"].([]any)[0] = int64(99)
	input.Events[0].CellDecl.PaddingSP.(map[string]any)["top"].([]any)[0] = int64(99)
	input.Events[1].Cells[0].(map[string]any)["nested"].(map[string]any)["values"].([]any)[0] = int64(99)

	if got := cell["padding_sp"].(map[string]any)["top"].([]any)[0]; got != int64(1) {
		t.Fatalf("Cell or CellDecl edit reached the raw cell record: %v", got)
	}
	if got := listed["nested"].(map[string]any)["values"].([]any)[0]; got != int64(2) {
		t.Fatalf("Cells edit reached the raw input list: %v", got)
	}
}

func richGridRecord() map[string]any {
	return map[string]any{
		"schema_version": "table-2", "row_count": int64(1), "column_count": int64(1),
		"cells": []any{map[string]any{
			"id": "c1", "row": int64(0), "column": int64(0), "rowspan": int64(1), "colspan": int64(1),
			"content": []any{},
		}},
	}
}

func TestGridRecordHasFlagsAuthoritative(t *testing.T) {
	withWidth := richGridRecord()
	withWidth["width_sp"] = int64(20)
	grid := decodeObject[RichGrid](withWidth)
	if !grid.HasWidthSP || grid.WidthSP != int64(20) {
		t.Fatalf("decoded width = %v, has = %v", grid.WidthSP, grid.HasWidthSP)
	}
	if got := encodeObject(grid)["width_sp"]; got != int64(20) {
		t.Fatalf("encoded width = %v", got)
	}
	grid.HasWidthSP = false
	if _, ok := encodeObject(grid)["width_sp"]; ok {
		t.Fatal("clearing HasWidthSP resurrected the decoded width")
	}

	decodedNull := richGridRecord()
	decodedNull["width_sp"] = nil
	nullGrid := decodeObject[RichGrid](decodedNull)
	if !nullGrid.HasWidthSP || nullGrid.WidthSP != nil {
		t.Fatalf("decoded null width = %v, has = %v", nullGrid.WidthSP, nullGrid.HasWidthSP)
	}
	if got, ok := encodeObject(nullGrid)["width_sp"]; !ok || got != nil {
		t.Fatalf("explicit null width was not preserved: %v, %v", got, ok)
	}
	nullGrid.HasWidthSP = false
	if _, ok := encodeObject(nullGrid)["width_sp"]; ok {
		t.Fatal("clearing HasWidthSP resurrected the decoded null")
	}
}
