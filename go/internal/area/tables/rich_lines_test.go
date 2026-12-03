package tables

import (
	"testing"
)

func rowCell(kind string, indent int64) (*rich, []*Span) {
	style := map[string]any{"size_sp": int64(655360)}
	text := func(value string) *Span {
		return &Span{Type: "text", Text: value, HasText: true, StyleSizeSP: 655360, HasStyle: true,
			Raw: map[string]any{"type": "text", "text": value, "style": style}}
	}
	brk := &Span{Type: "text", Text: " ", HasText: true, LineBreak: true, HasLineBreak: true}
	spans := []*Span{text("for i do"), brk, text(" if v then")}
	e := &rich{origins: map[*Span]*SpanOrigin{}, cells: map[string]*CellDecl{key(int64(1)): {Kind: kind, HasKind: true}}}
	e.origins[brk] = &SpanOrigin{Table: int64(1), HasTable: true, Cell: int64(1), HasCell: true, LineIndentSP: indent, HasLineIndent: true}
	return e, spans
}

// A cell that does not wrap keeps the break between its rows, and the next row's indent as the em
// spaces it is wide (a tabbing \quad is one em); the break's leading space goes.
func TestRowsOfAnUnwrappedCellKeepTheirBreaksAndIndents(t *testing.T) {
	e, spans := rowCell("l", 1310720)
	got := e.rowLines(int64(1), spans)
	want := []string{"for i do", " ", "  ", "if v then"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %d spans", got, len(want))
	}
	for index, sp := range got {
		if sp.Text != want[index] {
			t.Errorf("span %d = %q, want %q", index, sp.Text, want[index])
		}
	}
	if !got[1].LineBreak {
		t.Errorf("the break is kept, got %v", got[1])
	}
}

// A row of a box at the cell's left edge has no indent spaces, only the break.
func TestUnindentedRowKeepsNoSpaces(t *testing.T) {
	e, spans := rowCell("c", 0)
	got := e.rowLines(int64(1), spans)
	if len(got) != 3 || got[2].Text != "if v then" {
		t.Errorf("got %v, want the break and the row's text", got)
	}
}

// A cell that wraps its lines (p, m, b) reads its rows as the words of its paragraph, as before:
// the breaks go and the text they split joins again.
func TestRowsOfAWrappingCellJoinAgain(t *testing.T) {
	for _, kind := range []string{"p", "m", "b"} {
		e, spans := rowCell(kind, 1310720)
		got := e.rowLines(int64(1), spans)
		if len(got) != 1 || got[0].Text != "for i do if v then" {
			t.Errorf("%s cell: got %v, want one joined span", kind, got)
		}
	}
}

// A cell with no break is left alone.
func TestCellWithoutBreaksIsUnchanged(t *testing.T) {
	e, spans := rowCell("l", 0)
	plain := []*Span{spans[0], spans[2]}
	got := e.rowLines(int64(1), plain)
	if len(got) != 2 || got[0].Text != "for i do" || got[1].Text != " if v then" {
		t.Errorf("got %v", got)
	}
}
