package tables

import (
	"github.com/sarielhp/relatex/internal/stagefail"
	"testing"
)

// repeatCopies is one cell (table 1, cell 7) printed twice, a longtable head on two pages: copy 1
// holds the formula as occurrence o1, copy 2 as second.
func repeatCopies(second string) (*rich, []*Span) {
	first := &Span{Type: "math", Occurrence: "o1", Raw: map[string]any{"type": "math", "formula": int64(4), "occurrence": "o1"}}
	again := &Span{Type: "math", Occurrence: second, Raw: map[string]any{"type": "math", "formula": int64(4), "occurrence": second}}
	e := &rich{origins: map[*Span]*SpanOrigin{
		first: {Table: int64(1), HasTable: true, Cell: int64(7), HasCell: true, Copy: int64(1), HasCopy: true},
		again: {Table: int64(1), HasTable: true, Cell: int64(7), HasCell: true, Copy: int64(2), HasCopy: true},
	}, cells: map[string]*CellDecl{}}
	return e, []*Span{first, again}
}

// A longtable head re-set on each page reads its formula as a new occurrence per page
// (papers2/0351, aastex longtable*): the copies are one cell, the grid keeps the first and the
// later copies' occurrences are dropped with it.
func TestRepeatedCellCopiesDifferOnlyInOccurrences(t *testing.T) {
	e, spans := repeatCopies("o2")
	content, order := e.cellContent(spans)
	if len(order) != 1 || len(content[order[0]]) != 1 || content[order[0]][0].Occurrence != "o1" {
		t.Fatalf("content %v, order %v", content, order)
	}
	if len(e.repeatedMath) != 1 || e.repeatedMath[0] != "o2" {
		t.Fatalf("repeated %v", e.repeatedMath)
	}
}

// Copies that print another formula are still no repeat of one cell.
func TestRepeatedCellCopiesThatDifferFail(t *testing.T) {
	e, spans := repeatCopies("o2")
	spans[1].Raw["formula"] = int64(5)
	defer func() {
		failure, ok := recover().(stagefail.Failure)
		if !ok || failure.Message != "Repeated table cell changed retained content" {
			t.Fatalf("recovered %v", failure)
		}
	}()
	e.cellContent(spans)
	t.Fatal("copies of another formula were accepted")
}

func TestRepeatedImageKeepsTheOriginalGraphicUse(t *testing.T) {
	record := func(id string) map[string]any {
		return map[string]any{"type": "image", "id": id, "graphic_use": int64(7), "width_sp": int64(900),
			"height_sp": int64(600), "placement": map[string]any{"page": int64(1)}, "sha256": "same"}
	}
	match := func(a, b map[string]any) bool {
		return sameSpansWithoutOccurrences([]*Span{{Type: "image", Raw: a}}, []*Span{{Type: "image", Raw: b}})
	}
	a, b := record("g1"), record("g2")
	if !match(a, b) || a["id"] != "g1" || b["id"] != "g2" {
		t.Error("one graphic use printed twice should keep its first content without modifying either span")
	}
	for key, value := range map[string]any{"id": "unrelated", "graphic_use": int64(8), "width_sp": int64(801),
		"placement": map[string]any{"page": int64(2)}, "sha256": "different", "external_link": "other"} {
		changed := record("g2")
		changed[key] = value
		if match(a, changed) {
			t.Errorf("accepted a different %s", key)
		}
	}
	delete(a, "graphic_use")
	delete(b, "graphic_use")
	if match(a, b) {
		t.Error("accepted two occurrences without a shared graphic use")
	}
}

// A head cell of text and a nested table: the nested table's grid holds the rows of every print and stands in the first alone,
// so the later prints have only the text. A print with other text is still no repeat.
func TestRepeatedCellHoldsItsNestedTableInTheFirstPrint(t *testing.T) {
	text := func(value string) *Span {
		return &Span{Type: "text", Text: value, HasText: true, Raw: map[string]any{"type": "text", "text": value}}
	}
	grid := &Span{Type: "table_grid", ID: "rich-t2"}
	first := []*Span{text("First "), grid}
	if !repeatsCell([]*Span{text("First ")}, first) {
		t.Error("a later print without the nested table's grid is no repeat")
	}
	if repeatsCell([]*Span{text("Other ")}, first) || repeatsCell([]*Span{}, first) {
		t.Error("a print with other text was accepted")
	}
	if repeatsCell(first, []*Span{text("First ")}) {
		t.Error("a table in a later print alone was accepted")
	}
	if len(first) != 2 || first[1] != grid {
		t.Error("the first print lost its table")
	}
}
