package reading

import (
	"slices"
	"testing"
)

// Two lines of code in one cell of a table are two lines there, with the blank lines between them; a line of another cell or
// of prose starts none.
func TestLinesOfCodeInACellAreLines(t *testing.T) {
	for name, want := range map[string]int{"code": 2, "prose": 0, "another cell": 0, "no table": 0} {
		e := testEvidence(nil, nil)
		owner := &FlowCandidate{Owner: int64(8), Entity: int64(3), Role: "code", Group: "paragraph"}
		first := &Span{Type: "text", Text: "def f", HasText: true}
		block := &Block{ID: "b1", Type: "paragraph", Entity: int64(3), Content: []*Span{first}}
		part := e.readingPartition(owner)
		e.lastBlocks[part], e.lastKeys[part] = block, blockKey{owner: int64(7)}
		e.activeTable, e.activeCell, e.activeSlot = int64(1), int64(5), 1
		e.input.CodeBlanks = map[SlotKey]int{{Owner: 8, Slot: 1}: 1}
		e.origins[first] = e.tableOrigin()
		switch name {
		case "prose":
			owner.Role = "paragraph"
		case "another cell":
			e.activeCell = int64(6)
		case "no table":
			e.activeTable, e.activeCell = nil, nil
		}
		e.breakCellCode(owner)
		if got := len(block.Content) - 1; got != want {
			t.Errorf("%s: %d line ends, want %d", name, got, want)
		}
	}
}

// A table whose first cell holds a listing stands beside that listing; a table among the lines of a listing stays in it.
func TestATableIsNoLineOfTheCodeInIt(t *testing.T) {
	grid := func(entity int64) *Block { return &Block{Entity: entity, Content: []*Span{{Type: "table_grid"}}} }
	line := &Block{Entity: int64(5), Content: []*Span{{Type: "text", Text: "x"}}}
	e := testEvidence(nil, []*Block{grid(3), grid(4), line, grid(5), grid(2)})
	e.input.Contexts = []ContextRecord{{Entity: int64(2), Parent: int64(1), Role: "paragraph"}, {Entity: int64(3), Parent: int64(2), Role: "code"},
		{Entity: int64(4), Parent: int64(3), Role: "code"}, {Entity: int64(5), Parent: int64(2), Role: "code"}}
	e.liftTablesOutOfCode()
	entities := []any{}
	for _, block := range e.blocks {
		entities = append(entities, block.Entity)
	}
	if want := []any{int64(2), int64(2), int64(5), int64(5), int64(2)}; !slices.Equal(entities, want) {
		t.Errorf("entities %v, want %v", entities, want)
	}
}

// A line of code in a cell is set in with em spaces, for a cell joins the spaces of its text.
func TestTheIndentOfCodeInACell(t *testing.T) {
	e := testEvidence(nil, nil)
	line := SlotKey{Owner: 8, Slot: 1}
	e.input.CodeIndents = map[SlotKey]int64{line: 4}
	if got := e.codeIndent(line); got != "    " {
		t.Errorf("indent %q", got)
	}
	e.activeCell = int64(5)
	if got := e.codeIndent(line); got != "\u2003\u2003" {
		t.Errorf("indent in a cell %q", got)
	}
}

// A formula that begins a line of code has no space of its own before it: the line's indent has them all.
func TestAFormulaOpensALineOfCode(t *testing.T) {
	code, prose := &FlowCandidate{Role: "code"}, &FlowCandidate{Role: "paragraph"}
	empty, number := &Block{}, &Block{Content: []*Span{{Type: "text", Text: "1"}}}
	if !opensCode(empty, code) || opensCode(number, code) || opensCode(empty, prose) {
		t.Error("only the first of a line of code opens one")
	}
}
