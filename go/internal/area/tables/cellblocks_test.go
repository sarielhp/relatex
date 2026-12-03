package tables

import (
	"testing"
)

// startedSpan is a text span that begins a paragraph (the collector's paragraph boundary slot fact, read at its flow item).
func startedSpan(e *rich, text string) *Span {
	sp := textSpan(text)
	e.origins[sp] = &SpanOrigin{Table: int64(1), HasTable: true, Cell: int64(1), HasCell: true, ParagraphStart: true}
	return sp
}

func plainSpan(e *rich, text string) *Span {
	sp := textSpan(text)
	e.origins[sp] = &SpanOrigin{Table: int64(1), HasTable: true, Cell: int64(1), HasCell: true}
	return sp
}

func ranges(blocks []*CellBlock) string {
	result := []any{}
	for _, value := range arrayType(objectType[CellBlock]()).encode(blocks).([]any) {
		block := value.(map[string]any)
		entry := map[string]any{"type": block["type"], "range": block["range"]}
		if children, ok := block["children"].([]any); ok {
			entry["children"] = children
		}
		result = append(result, entry)
	}
	return mustJSON(result)
}

// A cell whose spans hold two paragraphs, a nested table and a closing paragraph is four blocks; a cell of one paragraph (or
// one nested table) has none, and the blank spans between blocks belong to none.
func TestCellBlocksSplitAtParagraphStartsAndNestedTables(t *testing.T) {
	e := &rich{origins: map[*Span]*SpanOrigin{}}
	grid := &Span{Type: "table_grid", ID: "g"}
	content := []*Span{plainSpan(e, "First."), startedSpan(e, "Second."), plainSpan(e, " "), grid, plainSpan(e, " "),
		startedSpan(e, "Closing.")}
	got := ranges(e.cellBlocks(content, nil))
	want := `[{"range":[0,1],"type":"paragraph"},{"range":[1,3],"type":"paragraph"},{"range":[3,4],"type":"table"},` +
		`{"range":[5,6],"type":"paragraph"}]`
	if got != want {
		t.Fatalf("blocks = %s, want %s", got, want)
	}
	if blocks := e.cellBlocks(content[:1], nil); blocks != nil {
		t.Fatalf("one paragraph has blocks %s", ranges(blocks))
	}
	if blocks := e.cellBlocks([]*Span{grid}, nil); blocks != nil {
		t.Fatalf("one nested table has blocks %s", ranges(blocks))
	}
}

// A list the cell holds is a block of its own with its items, between the paragraph that introduces it and the one after.
func TestCellBlocksHoldAListWithItsItems(t *testing.T) {
	e := &rich{origins: map[*Span]*SpanOrigin{}}
	content := []*Span{plainSpan(e, "A list:"), plainSpan(e, "• one"), plainSpan(e, "• two"), startedSpan(e, "After.")}
	lists := []*CellList{{Type: "unordered_list", Entity: 4, Items: []*CellListItem{
		{Entity: 5, Start: 1, End: 2},
		{Entity: 6, Start: 2, End: 3},
	}}}
	got := ranges(e.cellBlocks(content, lists))
	want := `[{"range":[0,1],"type":"paragraph"},{"children":[{"children":[{"range":[1,2],"type":"paragraph"}],"range":[1,2],"type":"item"},` +
		`{"children":[{"range":[2,3],"type":"paragraph"}],"range":[2,3],"type":"item"}],"range":[1,3],"type":"list"},` +
		`{"range":[3,4],"type":"paragraph"}]`
	if got != want {
		t.Fatalf("blocks = %s, want %s", got, want)
	}
	onlyLists := []*CellList{{Type: "unordered_list", Entity: 4, Items: []*CellListItem{
		{Entity: 5, Start: 0, End: 1}, {Entity: 6, Start: 1, End: 2},
	}}}
	if only := e.cellBlocks(content[1:3], onlyLists); only == nil {
		t.Fatal("a cell that holds a list alone has its list as a block")
	}
}
