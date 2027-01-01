package typstfloats

import (
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// tableAt is a table span whose first glyph printed at (x, y).
func tableAt(x, y float64) *paperdoc.Span {
	glyph := map[string]any{"baseline_sp": []any{canonjson.Float(x), int64(y)}, "size_sp": int64(655360)}
	fragment := map[string]any{"glyphs": []any{glyph}}
	return &paperdoc.Span{Type: "table_grid", Grid: &paperdoc.Grid{Extra: map[string]any{"native_fragments": []any{fragment}}}}
}

// papers6/0788: tables of one printed row stay a row; stacked tables stay stacked.
func TestPrintedRowsGroupsTablesByTheirPrintedLine(t *testing.T) {
	blank := " "
	gap := &paperdoc.Span{Type: "text", Text: &blank}
	part := &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{
		tableAt(1e7, 6e6), gap, tableAt(2e7, 6e6), gap, tableAt(1e7, 2e7),
	}}
	rows, shared := printedRows(part)
	if !shared || len(rows) != 2 || len(rows[0]) != 2 || len(rows[1]) != 1 {
		t.Fatalf("rows = %d, shared %v", len(rows), shared)
	}
	part.Content = []*paperdoc.Span{tableAt(1e7, 6e6), gap, tableAt(1e7, 2e7)}
	if _, shared := printedRows(part); shared {
		t.Error("stacked tables were read as one row")
	}
	words := "see"
	part.Content = append(part.Content, &paperdoc.Span{Type: "text", Text: &words})
	if _, shared := printedRows(part); shared {
		t.Error("a paragraph with words is not a row of tables")
	}
}
