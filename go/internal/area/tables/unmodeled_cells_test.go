package tables

import (
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// Stretched glue (tabularx, \extracolsep{\fill}) leaves a cell a fractional width; the grid holds
// whole scaled points (second cohort 245, 448).
func TestWholeSPRoundsFractionalSizes(t *testing.T) {
	if got := wholeSP(canonjson.Float(10033519.6)); got != int64(10033520) {
		t.Fatalf("got %v", got)
	}
	if got := wholeSP(int64(7)); got != int64(7) {
		t.Fatalf("integer changed to %v", got)
	}
}

// A cell no native row holds: a repeated head the table never printed is dropped with the grid; the
// caption a class sets in a table cell (deluxetable) stays in the flow (second cohort 351, 352).
func TestSelectedSpansSetsUncapturedCellsApart(t *testing.T) {
	span := func() *Span { return &Span{Type: "text", Text: "x", HasText: true} }
	held, head, caption, plain := span(), span(), span(), span()
	origins := map[*Span]*SpanOrigin{
		held:    {Table: int64(1), HasTable: true, Cell: int64(1), HasCell: true},
		head:    {Table: int64(1), HasTable: true, Cell: int64(2), HasCell: true},
		caption: {Table: int64(1), HasTable: true, Cell: int64(3), HasCell: true},
		plain:   {Table: int64(1), HasTable: true},
	}
	e := &rich{origins: origins, blocks: []*Block{{Content: []*Span{held, head, caption, plain}}},
		roles: map[string]string{key(int64(2)): "repeat_head"}}
	rows := []*NativeRow{{Cells: []*NativeRowCell{{Cell: int64(1)}}}}
	selected, unprinted := e.selectedSpans(int64(1), rows)
	if len(selected) != 2 || len(unprinted) != 1 || unprinted[0] != head {
		t.Fatalf("selected %d, unprinted %d", len(selected), len(unprinted))
	}
}

// A formula in an unprinted head cell leaves with its grid: the span is returned apart, and the
// table reports its occurrence as dropped so the document builds no node for it.
func TestUnprintedFormulaIsReturnedApart(t *testing.T) {
	formula := &Span{Type: "math", Occurrence: "o1"}
	e := &rich{origins: map[*Span]*SpanOrigin{formula: {Table: int64(1), HasTable: true, Cell: int64(2), HasCell: true}},
		blocks: []*Block{{Content: []*Span{formula}}}, roles: map[string]string{key(int64(2)): "repeat_head"}}
	if _, unprinted := e.selectedSpans(int64(1), nil); len(unprinted) != 1 {
		t.Fatalf("the formula of an unprinted cell was not set apart: %v", unprinted)
	}
}

// A one-cell tabular without rules (an Inkscape pdf_tex label) reads as text and is not reported.
func TestPlainLabelIsOneCellWithoutRules(t *testing.T) {
	cell := func(table int64) RichEvent {
		return RichEvent{Type: "cell", CellDecl: &CellDecl{Table: table}}
	}
	presence := func(table, rules int64) RichEvent {
		return RichEvent{Type: "presence", Table: table, Counts: &PresenceCounts{Rules: rules, RowRules: int64(0)}}
	}
	e := &rich{events: []RichEvent{cell(1), presence(1, 0), cell(2), cell(2), presence(2, 0), cell(3), presence(3, 2)}}
	if !e.plainLabel(int64(1)) || e.plainLabel(int64(2)) || e.plainLabel(int64(3)) {
		t.Fatal("plainLabel wrong")
	}
}

// A fractional \multirow count (bigdelim's \rdelim\}{2.2}{3mm}; tamarin lecture 1) spans the
// nearest whole number of rows, at least one; an upward count stays upward.
func TestFractionalRowspanSpansWholeRows(t *testing.T) {
	cases := map[canonjson.Float]int64{2.2: 2, 2.6: 3, 0.4: 1, -2.2: -2}
	for fraction, want := range cases {
		cell := wholeRowspan(CellDecl{Rowspan: fraction})
		if cell.Rowspan != want {
			t.Fatalf("%v: got %v, want %v", fraction, cell.Rowspan, want)
		}
	}
	if cell := wholeRowspan(CellDecl{Rowspan: int64(3)}); cell.Rowspan != int64(3) {
		t.Fatalf("an integer count changed to %v", cell.Rowspan)
	}
}

// The declaration of a fractional span is accepted (it failed the whole reading before).
func TestDeclareAcceptsFractionalRowspan(t *testing.T) {
	e := &rich{cells: map[string]*CellDecl{}}
	cell := map[string]any{"id": int64(9), "table": int64(1), "row": int64(3), "column": int64(3), "kind": "l", "colspan": int64(1),
		"rowspan": canonjson.Float(2.2), "vertical_align": "middle", "padding_sp": int64(0)}
	ev := decodeRichEvent(map[string]any{"cell": cell, "kind": "rich_table", "seq": int64(1), "source": RichSource, "type": "cell"}, "cell")
	e.declare(ev)
	if got := e.cell(int64(9)).Rowspan; got != int64(2) {
		t.Fatalf("rowspan %v", got)
	}
}
