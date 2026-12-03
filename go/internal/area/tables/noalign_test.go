package tables

import "testing"

func noalignCellEvent(id, row, col, colspan int64) RichEvent {
	return RichEvent{
		Type: "cell", Source: RichSource,
		CellDecl: &CellDecl{
			ID: id, Table: int64(1), Row: row, Column: col, Kind: "c", HasKind: true,
			Colspan: colspan, Rowspan: int64(1), VerticalAlign: "top", PaddingSP: int64(0),
		},
	}
}

func noalignRowEvent(row int64, top float64, noalign bool, entries ...*NativeRowCell) RichEvent {
	return RichEvent{
		Type: "row", Source: RichSource, Table: int64(1), Page: int64(1),
		RowSnapshot: &NativeRow{
			Table: int64(1), Page: int64(1), LogicalRow: row, Preamble: "cc", HasPreamble: true, Noalign: noalign,
			OriginSP: []any{int64(100), top}, Width: int64(400), Height: int64(100), Depth: int64(20),
			Cells: entries,
		},
	}
}

func noalignCellEntry(id, left, width, slot int64) *NativeRowCell {
	return &NativeRowCell{
		Cell: id, Left: left, HasLeft: true, Width: width, HasWidth: true,
		Height: int64(100), Depth: int64(20), FontSize: int64(655360),
		Glyphs: int64(1), HasGlyphs: true, Rules: int64(0), HasRules: true,
		UnownedGlyphs: int64(0), UnownedRules: int64(0),
		Runs: []CellRun{{Owner: int64(1), First: slot, Last: slot}}, HasRuns: true,
	}
}

// A non-rule \noalign row emits a full-width spanning row in exact vertical order between its
// surrounding rows, without skewing column boundaries or widths.
func TestNoalignSpanningRowOrderingAndWidth(t *testing.T) {
	span := func(cell int64, text string) (*Span, *SpanOrigin) {
		s := &Span{Type: "text", Text: text, HasText: true}
		o := &SpanOrigin{Table: int64(1), HasTable: true, Cell: cell, HasCell: true, Copy: int64(0), HasCopy: true}
		return s, o
	}
	origins := map[*Span]*SpanOrigin{}
	spans := []*Span{}
	for _, spec := range []struct {
		cell int64
		text string
	}{{1, "a1"}, {2, "a2"}, {5, "C"}, {3, "b1"}, {4, "b2"}} {
		s, o := span(spec.cell, spec.text)
		origins[s] = o
		spans = append(spans, s)
	}
	in := &RichInput{
		Root:            "../../../..",
		Tables02Enabled: true,
		FlowOwners: []FlowOwner{{Owner: int64(1), Items: []FlowItem{
			{Type: "glyph", Table: int64(1), HasTable: true, TableCell: int64(1), HasTableCell: true},
			{Type: "glyph", Table: int64(1), HasTable: true, TableCell: int64(2), HasTableCell: true},
			{Type: "glyph", Table: int64(1), HasTable: true},
			{Type: "glyph", Table: int64(1), HasTable: true, TableCell: int64(3), HasTableCell: true},
			{Type: "glyph", Table: int64(1), HasTable: true, TableCell: int64(4), HasTableCell: true},
		}}},
		Events: []RichEvent{
			noalignCellEvent(1, 1, 1, 1), noalignCellEvent(2, 1, 2, 1),
			noalignCellEvent(3, 2, 1, 1), noalignCellEvent(4, 2, 2, 1),
			noalignCellEvent(5, 3, 1, 2),
			noalignRowEvent(1, 100.0, false, noalignCellEntry(1, 0, 200, 1), noalignCellEntry(2, 200, 200, 2)),
			noalignRowEvent(3, 250.0, true, noalignCellEntry(5, 0, 50, 3)),
			noalignRowEvent(2, 400.0, false, noalignCellEntry(3, 0, 200, 4), noalignCellEntry(4, 200, 200, 5)),
			{Type: "glyphs", Source: RichSource, Table: int64(1), Page: int64(1),
				Glyphs: []NativeGlyph{
					{Cell: int64(1), Text: "a", BaselineSP: []any{int64(100), int64(100)}, WidthSP: int64(10), HasWidth: true, SizeSP: int64(655360)},
					{Cell: int64(2), Text: "b", BaselineSP: []any{int64(300), int64(100)}, WidthSP: int64(10), HasWidth: true, SizeSP: int64(655360)},
					{Cell: int64(5), Text: "C", BaselineSP: []any{int64(100), int64(250)}, WidthSP: int64(10), HasWidth: true, SizeSP: int64(655360)},
					{Cell: int64(3), Text: "c", BaselineSP: []any{int64(100), int64(400)}, WidthSP: int64(10), HasWidth: true, SizeSP: int64(655360)},
					{Cell: int64(4), Text: "d", BaselineSP: []any{int64(300), int64(400)}, WidthSP: int64(10), HasWidth: true, SizeSP: int64(655360)},
				}},
			{Type: "presence", Source: RichSource, Table: int64(1), Page: int64(1),
				Counts: &PresenceCounts{Glyphs: int64(5), RowGlyphs: int64(5), Rules: int64(0), RowRules: int64(0)}},
		},
		Blocks:  []*Block{{ID: "b1", HasID: true, Content: spans}},
		Origins: origins,
	}
	out := ProjectRichTyped(in)
	if !out.Projected || len(out.Blocks) != 1 || len(out.Blocks[0].Content) != 1 || out.Blocks[0].Content[0].Grid == nil {
		reasons := []string{}
		for _, d := range out.Diagnostics {
			reasons = append(reasons, d.Code+":"+d.Reason)
		}
		t.Fatalf("expected single table_grid, got projected=%v diagnostics=%v", out.Projected, reasons)
	}
	grid := out.Blocks[0].Content[0].Grid
	if grid.RowCount != 3 || grid.ColumnCount != 2 {
		t.Fatalf("grid size = %dx%d, want 3x2", grid.RowCount, grid.ColumnCount)
	}
	got := make([]string, len(grid.Cells))
	for _, c := range grid.Cells {
		if len(c.Content) != 1 {
			t.Fatalf("cell %+v missing content", c)
		}
		got[c.Row] += c.Content[0].Text
		if c.SourceCell == int64(5) && (c.Row != 1 || c.Column != 0 || c.Colspan != 2 || c.WidthSP != int64(400)) {
			t.Fatalf("noalign cell placement = %+v, want row=1 col=0 colspan=2 width=400", c)
		}
	}
	if got[0] != "a1a2" || got[1] != "C" || got[2] != "b1b2" {
		t.Fatalf("row reading order = %v, want [a1a2 C b1b2]", got)
	}
}
