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

// A caption set after a row break in an unwrapped cell (a figure* tabularx whose minipage
// caption opens a row, papers3/0776): rowLines clones the caption's first text span to trim
// its indent, and the clone must keep the caption-start origin or the cell's caption block
// starts at the span after the caption instead of at the caption itself.
func TestRowCloneKeepsCaptionStartOrigin(t *testing.T) {
	e := &rich{origins: map[*Span]*SpanOrigin{}, cells: map[string]*CellDecl{key(int64(1)): {Kind: "l", HasKind: true}}}
	image := plainSpan(e, "")
	image.Type = "image"
	brk := &Span{Type: "text", Text: " ", HasText: true, LineBreak: true, HasLineBreak: true}
	e.origins[brk] = &SpanOrigin{Table: int64(1), HasTable: true, Cell: int64(1), HasCell: true, HasLineIndent: true}
	caption := startedSpan(e, "Figure 2: The")
	e.origins[caption].CaptionStart, e.origins[caption].HasCaptionStart = int64(9), true
	lines := e.rowLines(int64(1), []*Span{image, brk, caption, plainSpan(e, " structure")})
	if orig := e.origin(lines[2]); !orig.HasCaptionStart || orig.CaptionStart != int64(9) || !orig.ParagraphStart {
		t.Fatalf("cloned caption span origin = %+v, want the caption start kept", orig)
	}
	blocks := e.cellBlocks(lines, nil)
	if len(blocks) != 2 || blocks[1].Start != 2 || !blocks[1].HasCaption || blocks[1].Caption != int64(9) {
		t.Fatalf("cell blocks = %+v, want the caption block at the caption span", blocks)
	}
}

// The wrapping cell joins a row's text into a clone of the span before the break; the joined
// span likewise keeps that span's origin.
func TestJoinedWrappingCloneKeepsOrigin(t *testing.T) {
	e, spans := rowCell("p", 0)
	e.origins[spans[0]] = &SpanOrigin{Table: int64(1), HasTable: true, Cell: int64(1), HasCell: true,
		ParagraphStart: true, CaptionStart: int64(9), HasCaptionStart: true}
	got := e.rowLines(int64(1), spans)
	if len(got) != 1 || !e.origin(got[0]).HasCaptionStart {
		t.Fatalf("joined span origin = %+v, want the caption start kept", e.origin(got[0]))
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
