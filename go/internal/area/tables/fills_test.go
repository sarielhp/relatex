package tables

import "testing"

// fillEvent is a colortbl fill leader of table 3 as the collector records it: an area of the
// row, with its cell and colour.
func fillEvent(cell int64, color string) RichEvent {
	rule := &NativeRule{
		Table: int64(3), Page: int64(1), InRow: true, HasInRow: true, NativeLeader: true,
		RectSP: []any{int64(0), int64(0), int64(2_000_000), int64(800_000)},
		Cell:   cell, HasCell: true, Color: color, HasColor: color != "",
		Height: int64(runningSize), Depth: int64(runningSize),
	}
	return RichEvent{Type: "rule", Table: int64(3), Page: int64(1), Rule: rule}
}

// A cell takes the colour of the last fill painted over it (colortbl paints a column's, a row's
// and then a cell's own colour); a thin rule, another table's fill, a fill without a colour or
// one outside the rows colour nothing, and the fragments keep no cell or colour of their rules.
func TestCellFillsAreTheLastPaintedFill(t *testing.T) {
	thin := fillEvent(7, "#ff0000")
	thin.Rule.RectSP = []any{int64(0), int64(0), int64(2_000_000), int64(26_214)}
	other := fillEvent(8, "#00ff00")
	other.Table, other.Rule.Table = int64(4), int64(4)
	outside := fillEvent(8, "#0000ff")
	outside.Rule.InRow = false
	highlight := fillEvent(8, "#ffff00") // soul's \hl behind a word: a leader of fixed height and depth (slides 0018)
	highlight.Rule.Height, highlight.Rule.Depth = int64(558_155), int64(239_210)
	uncoloured := fillEvent(8, "")
	e := &rich{events: []RichEvent{fillEvent(7, "#ececec"), fillEvent(7, "#ffff00"), thin, other, outside, highlight, uncoloured,
		fillEvent(9, "#333333")}}
	fills := e.cellFills(int64(3))
	if len(fills) != 2 || fills[key(int64(7))] != "#ffff00" || fills[key(int64(9))] != "#333333" {
		t.Fatalf("fills = %v", fills)
	}
	cell := withFill(&GridCell{SourceCell: int64(7), HasSourceCell: true}, fills)
	if cell.Fill != "#ffff00" {
		t.Errorf("cell = %v", cell)
	}
	if plain := withFill(&GridCell{SourceCell: int64(8), HasSourceCell: true}, fills); plain.Fill != "" {
		t.Errorf("a cell without a fill has one: %v", plain)
	}
	fragments := e.fragments(int64(3), []*NativeRow{{Page: int64(1), LogicalRow: int64(1)}}, []any{int64(1)})
	rules := encodeObject(fragments[0])["rules"].([]any)
	firstRule := rules[0].(map[string]any)
	if len(rules) == 0 || firstRule["cell"] != nil || firstRule["color"] != nil {
		t.Errorf("fragment rules = %v", rules)
	}
}
