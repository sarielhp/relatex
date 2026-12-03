package tables

import (
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

func contextNode(entity, parent int64, role string) ContextNode {
	return ContextNode{Entity: entity, Parent: parent, HasParent: true, Role: role}
}

func textSpan(text string) *Span { return &Span{Type: "text", Text: text, HasText: true} }

// A cell holding "Intro" and an itemize of two items (papers2/0309: an itemize in a p column) names the list and
// each item's span range; a list around the whole table (the table set in an item) is no cell's list, and a cell
// holding no list has none.
func TestCellListsNameEachListOfTheCell(t *testing.T) {
	intro, label1, item1, label2, item2 := textSpan("Intro"), textSpan("• "), textSpan("one"), textSpan("• "), textSpan("two")
	other := textSpan("plain")
	contexts := []ContextNode{
		contextNode(2, 0, "unordered_list"), contextNode(3, 2, "list_item"), contextNode(4, 3, "paragraph"),
		contextNode(12, 3, "unordered_list"), contextNode(13, 12, "list_item"), contextNode(14, 12, "list_item"),
		contextNode(20, 13, "paragraph"), contextNode(21, 14, "paragraph"),
	}
	blocks := []*Block{
		{ID: "b1", HasID: true, Entity: 4, HasEntity: true, Content: []*Span{intro, other}},
		{ID: "b2", HasID: true, Entity: 20, HasEntity: true, Content: []*Span{label1, item1}},
		{ID: "b3", HasID: true, Entity: 21, HasEntity: true, Content: []*Span{label2, item2}},
	}
	e := &rich{contexts: contexts, blocks: blocks}
	scope := e.newCellListScope([]*Span{intro, label1, item1, label2, item2, other})
	lists := scope.cellLists([]*Span{intro, label1, item1, label2, item2})
	want := []any{map[string]any{"type": "unordered_list", "entity": int64(12), "items": []any{
		map[string]any{"entity": int64(13), "start": int64(1), "end": int64(3)},
		map[string]any{"entity": int64(14), "start": int64(3), "end": int64(5)},
	}}}
	if got, expected := mustJSON(arrayType(objectType[CellList]()).encode(lists)), mustJSON(want); got != expected {
		t.Fatalf("cell lists = %s, want %s", got, expected)
	}
	if lists := scope.cellLists([]*Span{other}); lists != nil {
		t.Fatalf("a cell without a list has lists %v", lists)
	}
	var none *cellListScope
	if lists := none.cellLists([]*Span{intro}); lists != nil {
		t.Fatalf("no scope reads lists %v", lists)
	}
}

// A list nested in a cell's item names that item.
func TestCellListsNameTheItemANestedListIsIn(t *testing.T) {
	outer, inner := textSpan("• outer"), textSpan("– inner")
	contexts := []ContextNode{
		contextNode(5, 0, "section"), contextNode(12, 5, "ordered_list"), contextNode(13, 12, "list_item"), contextNode(20, 13, "paragraph"),
		contextNode(30, 13, "unordered_list"), contextNode(31, 30, "list_item"), contextNode(32, 31, "paragraph"),
		contextNode(40, 5, "paragraph"),
	}
	plain := textSpan("cell")
	blocks := []*Block{
		{ID: "b0", HasID: true, Entity: 40, HasEntity: true, Content: []*Span{plain}},
		{ID: "b1", HasID: true, Entity: 20, HasEntity: true, Content: []*Span{outer}},
		{ID: "b2", HasID: true, Entity: 32, HasEntity: true, Content: []*Span{inner}},
	}
	e := &rich{contexts: contexts, blocks: blocks}
	scope := e.newCellListScope([]*Span{plain, outer, inner})
	lists := scope.cellLists([]*Span{outer, inner})
	if len(lists) != 2 || lists[0].Entity != 12 || !lists[1].HasItem || lists[1].Item != 13 {
		t.Fatalf("nested cell lists = %s", mustJSON(arrayType(objectType[CellList]()).encode(lists)))
	}
	if lists[0].HasItem {
		t.Fatalf("the outer list names an item: %s", mustJSON(arrayType(objectType[CellList]()).encode(lists)))
	}
}

func mustJSON(value any) string {
	data, err := canonjson.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(data)
}
