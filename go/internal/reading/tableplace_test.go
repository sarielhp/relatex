package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/textstyle"
)

// placedTables answers one place: owner 11, slot 2 on page 1 is the row's own text of table 1, joining cell 1.
type placedTables struct {
	treed bool
}

func (p placedTables) Treed() bool { return p.treed }

func (p placedTables) Place(owner, slot, page int64) (areas.TablePlace, bool) {
	if owner == 11 && slot == 2 && page == 1 {
		return areas.TablePlace{Table: 1, Cell: 1, Inserted: true}, true
	}
	return areas.TablePlace{}, false
}

// An item joins the cell the tree places it in, whatever cell its hook recorded; an item the tree does not place, or
// one of another table, stays as recorded.
func TestPlaceInTableJoinsTheInsertionToItsCell(t *testing.T) {
	cases := []struct {
		slot     int64
		table    any
		recorded any
		want     any
	}{{2, int64(1), nil, int64(1)}, {2, int64(1), int64(3), int64(1)}, {3, int64(1), int64(3), int64(3)}, {2, int64(2), nil, nil}}
	for _, test := range cases {
		e := &Evidence{tables: placedTables{treed: true}, activeOwner: int64(11), activeSlot: test.slot, activeTable: test.table,
			activeCell: test.recorded}
		e.placeInTable(int64(1))
		if !equalValues(e.activeCell, test.want) {
			t.Errorf("slot %d, table %v: cell %v, want %v", test.slot, test.table, e.activeCell, test.want)
		}
	}
}

// Without a tree each rich table is declared once, however many pages it ships on.
func TestUntreedTablesAreDeclaredOnce(t *testing.T) {
	presence := func(table, page int64) map[string]any {
		return map[string]any{"kind": "rich_table", "type": "presence", "table": table, "page": page}
	}
	e := testEvidence([]map[string]any{presence(1, 1), presence(1, 2), presence(2, 2)}, nil)
	e.tables = placedTables{}
	e.declareUntreedTables()
	if len(e.diagnostics) != 2 || e.diagnostics[0].Code != "table_membership_untreed" {
		t.Fatalf("diagnostics %v", e.diagnostics)
	}
	e = testEvidence([]map[string]any{presence(1, 1)}, nil)
	e.tables = placedTables{treed: true}
	e.declareUntreedTables()
	if len(e.diagnostics) != 0 {
		t.Fatalf("a treed table was declared: %v", e.diagnostics)
	}
}

// An inline \hbox (\textsuperscript{1}) inside an align_set cell joins that cell's reading block without a break.
func TestCellHboxJoinsAlignSetBlock(t *testing.T) {
	records := []map[string]any{
		{"kind": "header", "protocol": "0.6", "adapter": "external", "extensions": []any{"external-math-0.1"}, "seq": int64(1)},
		{"kind": "font", "type": "declared", "font": int64(15), "style": map[string]any{"font_name": "LMRoman10-Regular", "size_sp": int64(655360)}, "seq": int64(2)},
		{"kind": "font", "type": "source", "font": int64(15), "font_name": "LMRoman10-Regular", "size_sp": int64(655360), "seq": int64(3)},
		{"kind": "font", "type": "declared", "font": int64(26), "style": map[string]any{"font_name": "LMRoman7-Regular", "size_sp": int64(458752)}, "seq": int64(4)},
		{"kind": "font", "type": "source", "font": int64(26), "font_name": "LMRoman7-Regular", "size_sp": int64(458752), "seq": int64(5)},
		{"kind": "flow_candidate", "owner": int64(5), "group": "hbox", "role": "paragraph", "entity": int64(0), "seq": int64(6),
			"items": []any{map[string]any{"type": "text", "text": "1", "space": "", "style": int64(26), "table": int64(1), "table_cell": int64(1)}}},
		{"kind": "flow_candidate", "owner": int64(6), "group": "align_set", "role": "paragraph", "entity": int64(0), "seq": int64(7),
			"items": []any{map[string]any{"type": "text", "text": "Jan", "space": "", "style": int64(15), "table": int64(1), "table_cell": int64(1)}}},
		{"kind": "flow_occurrence", "owner": int64(6), "first": int64(1), "last": int64(1), "page": int64(1), "seq": int64(8)},
		{"kind": "flow_occurrence", "owner": int64(5), "first": int64(1), "last": int64(1), "page": int64(1), "seq": int64(9)},
		{"kind": "end", "seq": int64(10), "pages": int64(1)},
	}
	e := testEvidence(records, nil).Retain(&MathRetention{Status: "verified"})
	e.textStyles = testCatalog(textstyle.Catalog{
		15: {"font_id": int64(15), "family": "lmr", "series": "m", "shape": "n", "generic": "serif", "size_sp": int64(655360)},
		26: {"font_id": int64(26), "family": "lmr", "series": "m", "shape": "n", "generic": "serif", "size_sp": int64(458752)},
	})
	e.pages = &pageEvidence{input: e.input}
	report, err := e.Report()
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Blocks) != 1 || len(report.Blocks[0].Content) != 2 {
		t.Fatalf("blocks = %+v, want 1 block with 2 spans", report.Blocks)
	}
}
