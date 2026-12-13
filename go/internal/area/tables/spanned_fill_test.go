package tables

import "testing"

// spannedFillInput is papers6/0290 Tables 6 and 11 in small (case
// 20261211-tblr-scalebox-rowspan): a tblr in a \scalebox (fractional page origin and a
// rule-width left offset), rowspan merges in two columns at once ({r=3} in columns 1-2)
// and a third ({r=2} in column 3), following rows without entries in the covered
// positions, and a bg fill painted over each cell of columns 3-4, the spanned column-3
// cell's fill covering both of its rows. fillWidth widens that spanned fill's rectangle.
func spannedFillInput(fillWidth int64) *RichInput {
	const (
		originX = 6791417.5
		pitch   = int64(800000)
		width   = int64(2000000)
		left0   = int64(26214)
	)
	type spec struct {
		id, row, col, rowspan int64
	}
	specs := []spec{
		{1, 1, 1, 1}, {2, 1, 2, 1}, {3, 1, 3, 1}, {4, 1, 4, 1},
		{5, 2, 1, 3}, {6, 2, 2, 3}, {7, 2, 3, 1}, {8, 2, 4, 1},
		{9, 3, 3, 2}, {10, 3, 4, 1},
		{11, 4, 4, 1},
	}
	filled := map[int64]bool{7: true, 8: true, 9: true, 10: true, 11: true}
	slot := map[int64]int64{}
	items := []FlowItem{}
	next := int64(1)
	events := []RichEvent{}
	spans := []*Span{}
	origins := map[*Span]*SpanOrigin{}
	glyphs := []NativeGlyph{}
	for _, sp := range specs {
		events = append(events, RichEvent{
			Type: "cell", Source: RichSource,
			CellDecl: &CellDecl{
				ID: sp.id, Table: int64(1), Row: sp.row, Column: sp.col, Kind: "l", HasKind: true,
				Colspan: int64(1), Rowspan: sp.rowspan, VerticalAlign: "top", PaddingSP: int64(0),
			},
		})
		span := &Span{Type: "text", Text: "x", HasText: true}
		spans = append(spans, span)
		origins[span] = &SpanOrigin{Table: int64(1), HasTable: true, Cell: sp.id, HasCell: true, Copy: int64(0), HasCopy: true}
		top := int64(1000000) + (sp.row-1)*pitch
		left := left0 + (sp.col-1)*width
		glyphs = append(glyphs, NativeGlyph{Cell: sp.id, Text: "x", BaselineSP: []any{originX + float64(left), top + 700000},
			WidthSP: int64(10000), HasWidth: true, SizeSP: int64(655360)})
		slot[sp.id] = next
		next++
		items = append(items, FlowItem{Type: "glyph", Table: int64(1), HasTable: true, TableCell: sp.id, HasTableCell: true})
		if filled[sp.id] {
			items = append(items, FlowItem{Type: "glyph", Table: int64(1), HasTable: true, TableCell: sp.id, HasTableCell: true})
			rectWidth := width
			height := pitch * sp.rowspan
			if sp.id == 9 {
				rectWidth = fillWidth
			}
			events = append(events, RichEvent{Type: "rule", Source: RichSource, Table: int64(1), Page: int64(1),
				Rule: &NativeRule{
					Table: int64(1), Page: int64(1), InRow: true, HasInRow: true,
					RectSP: []any{originX + float64(left), top, rectWidth, height},
					Color:  "#e6ffe6", HasColor: true, Owner: int64(1), Slot: next,
					Width: rectWidth, Height: int64(700000), Depth: int64(100000),
				}})
			next++
		}
	}
	rowsOf := func(row int64) *NativeRow {
		top := int64(1000000) + (row-1)*pitch
		entries := []*NativeRowCell{}
		for _, sp := range specs {
			if sp.row != row {
				continue
			}
			rules := int64(0)
			last := slot[sp.id]
			if filled[sp.id] {
				rules = 1
				last = slot[sp.id] + 1
			}
			entries = append(entries, &NativeRowCell{
				Cell: sp.id, Left: left0 + (sp.col-1)*width, HasLeft: true, Width: width, HasWidth: true,
				Height: int64(700000), Depth: int64(100000), FontSize: int64(655360),
				Glyphs: int64(1), HasGlyphs: true, Rules: rules, HasRules: true,
				UnownedGlyphs: int64(0), UnownedRules: int64(0),
				Runs: []CellRun{{Owner: int64(1), First: slot[sp.id], Last: last}}, HasRuns: true,
			})
		}
		return &NativeRow{
			Table: int64(1), Page: int64(1), LogicalRow: row, Preamble: "cccc", HasPreamble: true,
			OriginSP: []any{originX, top}, Width: int64(8000000), Height: int64(700000), Depth: int64(100000),
			Cells: entries,
		}
	}
	for row := int64(1); row <= 4; row++ {
		events = append(events, RichEvent{Type: "row", Source: RichSource, Table: int64(1), Page: int64(1), RowSnapshot: rowsOf(row)})
	}
	events = append(events,
		RichEvent{Type: "glyphs", Source: RichSource, Table: int64(1), Page: int64(1), Glyphs: glyphs},
		RichEvent{Type: "presence", Source: RichSource, Table: int64(1), Page: int64(1),
			Counts: &PresenceCounts{Glyphs: int64(11), RowGlyphs: int64(11), Rules: int64(5), RowRules: int64(5)}})
	return &RichInput{
		Root: "../../../..", Tables02Enabled: true,
		FlowOwners: []FlowOwner{{Owner: int64(1), Items: items}},
		Events:     events,
		Blocks:     []*Block{{ID: "b1", HasID: true, Content: spans}},
		Origins:    origins,
	}
}

// A bg fill over a spanned cell's whole area is that cell's background, published as a cell fill
// with its rectangle unchanged: the table keeps its grid (papers6/0290 Tables 6 and 11).
func TestSpannedCellFillKeepsItsGrid(t *testing.T) {
	out := ProjectRichTyped(spannedFillInput(2000000))
	if !out.Projected || len(out.Blocks) != 1 || len(out.Blocks[0].Content) != 1 || out.Blocks[0].Content[0].Grid == nil {
		reasons := []string{}
		for _, d := range out.Diagnostics {
			reasons = append(reasons, d.Code+":"+d.Reason)
		}
		t.Fatalf("expected one table_grid, got projected=%v diagnostics=%v", out.Projected, reasons)
	}
	grid := out.Blocks[0].Content[0].Grid
	if grid.RowCount != 4 || grid.ColumnCount != 4 {
		t.Fatalf("grid size = %dx%d, want 4x4", grid.RowCount, grid.ColumnCount)
	}
	bySource := map[int64]*GridCell{}
	for _, cell := range grid.Cells {
		if cell.HasSourceCell {
			bySource[cell.SourceCell.(int64)] = cell
		}
	}
	if bySource[5].Rowspan != 3 || bySource[6].Rowspan != 3 || bySource[9].Rowspan != 2 {
		t.Fatalf("rowspans = %d/%d/%d, want 3/3/2", bySource[5].Rowspan, bySource[6].Rowspan, bySource[9].Rowspan)
	}
	if bySource[9].Fill != "#e6ffe6" {
		t.Fatalf("spanned cell fill = %q, want #e6ffe6", bySource[9].Fill)
	}
	rules := encodeObject(grid.NativeFragments[0])["rules"].([]any)
	found := false
	for _, raw := range rules {
		rule := raw.(map[string]any)
		rect := rule["rect_sp"].([]any)
		if number(rect[3]) == 1600000 {
			found = true
			if rule["native_leader"] != true || rule["height"] != int64(runningSize) || rule["depth"] != int64(runningSize) {
				t.Errorf("spanned fill rule = %v, want a running-leader cell fill", rule)
			}
			if number(rect[2]) != 2000000 {
				t.Errorf("spanned fill rectangle changed: %v", rect)
			}
		}
	}
	if !found {
		t.Fatal("no fragment rule over the spanned cell")
	}
}

// A fill reaching past the spanned cell's area is no cell background: it crosses the span and
// the table still falls back to text, as a genuinely inconsistent span does.
func TestFillPastASpannedCellStillFallsBack(t *testing.T) {
	out := ProjectRichTyped(spannedFillInput(2200000))
	if out.Projected {
		t.Fatal("a fill past the spanned cell kept its grid")
	}
	for _, d := range out.Diagnostics {
		if d.Code == "unsupported_table_layout" && d.Reason == "Native horizontal rule crosses a spanned cell interior" {
			return
		}
	}
	t.Fatalf("diagnostics = %v, want the crossing refusal", out.Diagnostics)
}
