package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/area/tables"
	"github.com/sarielhp/relatex/internal/printtree"
)

func TestProjectedCellTargetsFollowTheInnermostTable(t *testing.T) {
	tree := printtree.Build([]printtree.Entity{{ID: 1, Type: "cell", Info: map[string]any{"table": int64(1), "cell": int64(2)}}, {ID: 2, Parent: 1, Type: "cell", Info: map[string]any{"table": int64(3), "cell": int64(2)}}, {ID: 3, Parent: 2, Type: "minipage"}, {ID: 4, Parent: 3, Type: "note"}}, nil, 0)
	place := cellAround(tree, 3)
	if place != (cellPlace{3, 2}) || cellAround(tree, 4) != (cellPlace{}) {
		t.Fatal(place)
	}
	grid := func(id string, table int64, nested ...*tables.Span) *tables.Span {
		return &tables.Span{ID: id, Grid: &tables.RichGrid{NativeTable: table, Cells: []*tables.GridCell{{ID: "cell-2", HasSourceCell: true, SourceCell: int64(2), Content: nested}}}}
	}
	blocks := []*tables.Block{{ID: "holder", Content: []*tables.Span{grid("outer", 1, grid("inner", 3))}}}
	e := &Evidence{targets: []*Target{{Label: "nested", Block: "holder"}, {Label: "other", Block: "before"}, {Label: "missing", Block: "holder"}}}
	e.bindProjectedCells(blocks, map[any]cellPlace{"nested": place, "other": place, "missing": {3, 99}})
	if e.targets[0].GridID != "inner" || e.targets[0].CellID != "cell-2" || e.targets[1].CellID != "" || e.targets[2].CellID != "" {
		t.Fatalf("wrong cell destinations %+v", e.targets)
	}
}

// A float's caption set inside a table cell (a figure* holding a tabularx of captioned
// minipages, papers3/0776) keeps its block target: the cell place would resolve the label to
// the table_cell node instead of the caption's cell block. A caption whose start the collector
// did not record in a cell, and a label of a table whose cells hold no caption, keep the cell
// place as before.
func TestFloatCaptionInCellKeepsBlockTarget(t *testing.T) {
	caption := &Span{Type: "text", Text: "Figure 1:"}
	e := &Evidence{
		tree: []printtree.Entity{{ID: 1, Type: "cell", Info: map[string]any{"table": int64(1), "cell": int64(5)}}},
		input: &StreamInput{
			RichTablePresences: []RichTablePresenceRecord{{Table: int64(1)}},
			ContextBoxes:       map[int64]int64{9: 1, 20: 1, 30: 1},
			Diagnostics: []*DiagnosticRecord{
				{Code: "caption_context", Entity: int64(9), Float: int64(3)},
				{Code: "caption_context", Entity: int64(20), Float: int64(3)},
			},
		},
		blocks: []*Block{{ID: "b1", Content: []*Span{caption}}},
		origins: map[*Span]*SpanOrigin{caption: {Table: int64(1), HasTable: true, Cell: int64(5), HasCell: true,
			ParagraphStart: true, CaptionStart: int64(9), HasCaptionStart: true}},
		targets: []*Target{
			{Label: "fig:hlh1", Block: "b1", record: &LabelRecord{Name: "fig:hlh1", Counter: "figure", TargetEntity: int64(9)}},
			{Label: "fig:single", Block: "b1", record: &LabelRecord{Name: "fig:single", Counter: "figure", TargetEntity: int64(20)}},
			{Label: "thm:cell", Block: "b1", record: &LabelRecord{Name: "thm:cell", Counter: "theorem", TargetEntity: int64(30)}},
		},
	}
	places := e.targetCellPlaces()
	if _, ok := places["fig:hlh1"]; ok {
		t.Fatalf("a float caption in a cell took the cell place %v, want its block target kept", places["fig:hlh1"])
	}
	if places["fig:single"] != (cellPlace{1, 5}) || places["thm:cell"] != (cellPlace{1, 5}) {
		t.Fatalf("places = %v, want both unchanged cell places", places)
	}
}

func TestDirectCounterRequiresOneMarkedCell(t *testing.T) {
	items := labelWords("(2)", "Right")
	for _, item := range items {
		item.Table = int64(1)
		item.TableCell = int64(4)
	}
	row := &FlowCandidate{Entity: int64(2), Seq: int64(9), Group: "align_set", Items: items}
	e := &Evidence{input: &StreamInput{FlowCandidates: []*FlowCandidate{row}}}
	label := &LabelRecord{Seq: int64(8), Entity: int64(2), Number: "2"}
	if got := e.countedCell(label); got != (cellPlace{1, 4}) {
		t.Fatal(got)
	}
	label.Number = "3"
	if got := e.countedCell(label); got.cell != 0 {
		t.Fatal(got)
	}
	label.Number = "2"
	row.Items[1].TableCell = int64(5)
	if got := e.countedCell(label); got.cell != 0 {
		t.Fatal(got)
	}
}

func TestReferenceBoxMustPrintTheVerifiedNumberExactlyOnce(t *testing.T) {
	ref := &Span{Reference: int64(1), Target: "equation", Text: "3"}
	box := labelWords("Using", "Inequality", "3")
	box[2].Reference = ref.Reference
	owner := &FlowCandidate{Group: "hbox", Items: box}
	e := &Evidence{targets: []*Target{{Label: ref.Target, CellID: "c3"}}, mathReferences: []*MathReferenceEntry{{Content: []*Span{ref}}}, input: &StreamInput{FlowCandidates: []*FlowCandidate{owner}}}
	e.bindCellMathText()
	if ref.MathTextBox != "Using Inequality 3" {
		t.Fatal(ref.MathTextBox)
	}
	ref.MathTextBox = ""
	e.mathReferences[0].math = &Span{HasExternalLink: true}
	e.bindCellMathText()
	if ref.MathTextBox != "" {
		t.Fatal("nested link in linked formula")
	}
	e.mathReferences[0].math = nil
	different := *owner
	different.Items = append(labelWords("Also"), box...)
	e.input.FlowCandidates = append(e.input.FlowCandidates, &different)
	e.bindCellMathText()
	if ref.MathTextBox != "" {
		t.Fatal("ambiguous box", ref.MathTextBox)
	}
	box[0].Text = "3"
	e.input.FlowCandidates = []*FlowCandidate{owner}
	e.bindCellMathText()
	if ref.MathTextBox != "" {
		t.Fatal("ambiguous number", ref.MathTextBox)
	}
}

func TestMarkedTextBoxRequiresContiguousGlyphs(t *testing.T) {
	box := labelWords("X", "Z", "Y", "XY")
	box[0].Reference, box[2].Reference = int64(2), int64(2)
	if ref, _, _ := markedTextBox(box); ref != nil {
		t.Fatal("matched an unlinked XY elsewhere in the box")
	}
}

func TestCountedCellBeatsAnUnrelatedCaptionOfTheSameNumber(t *testing.T) {
	items := labelWords("(1)", "B")
	for _, item := range items {
		item.Table, item.TableCell = int64(2), int64(10)
	}
	entry := &Span{Type: "text", Text: "(1) B", HasText: true}
	caption := &Span{Type: "text", Text: "Table 1: Measurements", HasText: true}
	e := &Evidence{
		input: &StreamInput{
			RichTablePresences: []RichTablePresenceRecord{{Table: int64(2)}},
			Diagnostics:        []*DiagnosticRecord{{Code: "caption_context", Seq: int64(44), Category: "table", Entity: int64(4), Float: int64(3)}},
			FlowCandidates:     []*FlowCandidate{{Entity: int64(3), Seq: int64(77), Group: "align_set", Items: items}},
		},
		blocks: []*Block{
			{ID: "caption", Entity: int64(4), Content: []*Span{caption}},
			{ID: "entry", Entity: int64(3), Content: []*Span{entry}},
		},
		origins: map[*Span]*SpanOrigin{entry: {HasTable: true, Table: int64(2), HasCell: true, Cell: int64(10)}},
	}
	label := &LabelRecord{Name: "cell:direct", Anchor: "entry.1", Seq: int64(75), Entity: int64(3), TargetEntity: int64(0), Number: "1", Counter: "entry"}
	check := func(want string) {
		t.Helper()
		got, err := e.targetBlocks(label)
		if err != nil || len(got) != 1 || got[0].ID != want {
			t.Errorf("target %v, want %s, error %v", blockIDs(got), want, err)
		}
	}
	check("entry")
	// A whole grid can be a single reading block until projection.
	neighbor := &Span{Type: "text", Text: "9", HasText: true}
	e.blocks[1].Content = []*Span{neighbor, entry}
	e.origins[neighbor] = &SpanOrigin{HasTable: true, Table: int64(2), HasCell: true, Cell: int64(9)}
	check("entry")
	items[1].TableCell = int64(11)
	check("caption")
	items[1].TableCell = int64(10)
	e.origins[entry].Cell = int64(9)
	check("caption")
	e.origins[entry].Cell = int64(10)
	entry.Text = "(11) B"
	check("caption")
	neighbor.Text, entry.Text = "(1", ") B"
	check("caption")
	entry.Text = "(1) B"
	label.Counter, label.Anchor, label.TargetEntity = "table", "table.1", int64(4)
	check("caption")
}
