package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/glyphowner"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// fillFixture is one page: a display (entity 1) holding its formula (2) whose glyphs "x" belong to the math node and
// a tag "(1)" TeX set in the formula's box without formula material; a table (3) with a cell (4, rich cell 9) whose
// glyphs no block holds; a minipage (5) with one glyph of "n-par" and one unowned; and a float (6) with an unowned
// glyph.
func fillFixture() (*ownerIndex, *treeFill) {
	entities := []printtree.Entity{
		{ID: 1, Type: "display"}, {ID: 2, Type: "formula", Parent: 1, Info: map[string]any{"display": true}},
		{ID: 3, Type: "table"}, {ID: 4, Type: "cell", Parent: 3, Info: map[string]any{"cell": float64(9)}},
		{ID: 5, Type: "minipage"}, {ID: 6, Type: "float"},
	}
	mathRef, tagTextVal := "n-math", "(1)"
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n-math": {Type: "math"},
		"n-disp": {Type: "display_math", Content: []*paperdoc.Span{
			{Type: "math", Node: &mathRef},
			{Type: "text", Text: &tagTextVal},
		}},
		"n-table": {Type: "table", Content: []*paperdoc.Span{{Type: "table_grid", Grid: &paperdoc.Grid{
			Cells: []*paperdoc.Cell{{Extra: map[string]any{"source_cell": int64(9)}}},
		}}}},
		"n-par": {Type: "paragraph"},
	}}
	owners := &glyphowner.Owners{Leaves: []string{"n-math", "n-par"}, Pages: []glyphowner.Page{{
		Number: 1,
		Text:   []string{"x", "(", "1", ")", "a", "b", "c", "d"},
		X:      []float64{100, 300, 305, 310, 10, 20, 30, 40},
		Y:      []float64{50, 50, 50, 50, 80, 90, 90, 95},
		Leaf:   []int{1, 0, 0, 0, 0, 2, 0, 0},
	}}}
	index := &ownerIndex{owners: owners, leaves: map[string]int{"n-math": 1, "n-par": 2}}
	fill := newTreeFill(ownerTreeNodes(document), entities)
	fill.boxes = [][]int64{{2, 2, 2, 2, 4, 5, 5, 6}}
	fill.decorated = [][]bool{make([]bool, 8)}
	return index, fill
}

// A glyph of unknown position (inside a tcolorbox, a literal-drawn box) takes its display's tag block but no
// container's owner.
func TestTreeFillClaimsTagOfUnplacedGlyphsOnly(t *testing.T) {
	index, fill := fillFixture()
	index.owners.Pages[0].Unknown = []int{1, 2, 3, 4, 6, 7}
	fill.count(index)
	fill.fill(index)
	got := make([]string, 0, 8)
	for _, leaf := range index.owners.Pages[0].Leaf {
		if leaf == 0 {
			got = append(got, "")
			continue
		}
		got = append(got, index.owners.Leaves[leaf-1])
	}
	want := []string{"n-math", "n-disp", "n-disp", "n-disp", "", "n-par", "", ""}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("glyph %d: %q, want %q (all %v)", i, got[i], want[i], got)
		}
	}
}

func TestTreeFillClaimsTagsCellsAndContainers(t *testing.T) {
	index, fill := fillFixture()
	fill.count(index)
	fill.fill(index)
	got := make([]string, 0, 8)
	for _, leaf := range index.owners.Pages[0].Leaf {
		if leaf == 0 {
			got = append(got, "")
			continue
		}
		got = append(got, index.owners.Leaves[leaf-1])
	}
	want := []string{"n-math", "n-disp", "n-disp", "n-disp", "n-table", "n-par", "n-par", ""}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("glyph %d: %q, want %q (all %q)", i, got[i], want[i], got)
		}
	}
}

// Without entities there is nothing to fill.
func TestTreeFillNeedsEntities(t *testing.T) {
	if newTreeFill(ownerTreeNodes(&paperdoc.Document{}), nil) != nil {
		t.Fatal("a fill without entities")
	}
}

// A hyphen at a line end without a flow item takes the glyph before it when the next glyph starts another line.
func TestLineEndHyphenTakesTheGlyphBefore(t *testing.T) {
	page := glyphowner.Page{Text: []string{"a", "-", "N", "b", "-", "c"}, Y: []float64{10, 10, 700, 20, 20, 20},
		Leaf: []int{1, 0, 2, 1, 0, 1}}
	inheritLineEndHyphens(page, []int64{1, 0, 2, 1, 0, 1}, make([]int64, 6))
	if page.Leaf[1] != 1 || page.Leaf[4] != 0 {
		t.Fatalf("leaves %v", page.Leaf)
	}
}

// A glyph inside a formula's box with no formula material (a hyphen in \text{}) goes to the formula's math node;
// one under an \eqno math entity stays for the tag fill.
func TestReownGivesFormulaBoxGlyphsToTheFormula(t *testing.T) {
	entities := []printtree.Entity{{ID: 1, Type: "formula", Info: map[string]any{"formula": float64(7)}},
		{ID: 2, Type: "math", Parent: 1}}
	owners := &glyphowner.Owners{Leaves: []string{"n-par"}, Pages: []glyphowner.Page{{Number: 3,
		Text: []string{"a", "-", "(", "b"}, Leaf: []int{0, 1, 0, 1}}}}
	index := &ownerIndex{owners: owners, leaves: map[string]int{"n-par": 1}, formulas: map[[2]int64]string{{7, 3}: "m7"},
		nodes: map[string]string{"m7": "n-math"}}
	fill := newTreeFill(ownerTreeNodes(&paperdoc.Document{}), entities)
	fill.boxes = [][]int64{{1, 1, 2, 0}}
	fill.formulas = [][]int64{{7, 0, 0, 0}}
	fill.decorated = [][]bool{make([]bool, 4)}
	fill.reown(index)
	leaves := owners.Pages[0].Leaf
	if leaves[1] != index.leaves["n-math"] || leaves[2] != 0 || leaves[3] != 1 {
		t.Fatalf("leaves %v (%v)", leaves, owners.Leaves)
	}
}

// A flow item the collector excluded as page decoration belongs to no node.
func TestDecorationFlowItemsHaveNoOwner(t *testing.T) {
	records := []OwnerStreamRecord{{Code: "excluded_page_decoration", Owner: 21, Slot: 1, Page: 2, HasOwner: true, HasSlot: true, HasPage: true}}
	index := &ownerIndex{blocks: map[reading.SlotKey]string{{Owner: 21, Slot: 1, Page: 2}: "b1"},
		nodes: map[string]string{"b1": "n-par"}, decorations: readOwnerHints(records).decorations}
	if got := index.owner(2, 0, 21, 1); got != "" {
		t.Fatalf("decoration owned by %q", got)
	}
	if got := index.owner(2, 0, 21, 2); got != "" {
		t.Fatalf("an unbound slot owned by %q", got)
	}
}

// A display tag TeX set as formula material goes to the display_math block that prints it: the last run of the
// formula box's glyphs that spells the text of a flow item of tag material in that box.
func TestClaimTagsGivesFormulaMaterialTagsToTheirBlock(t *testing.T) {
	entities := []printtree.Entity{{ID: 5, Type: "formula", Info: map[string]any{"formula": float64(9), "display": true}}}
	mathRef, tagSpan := "n-math", " (1)"
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n-math": {Type: "math"},
		"n-disp": {Type: "display_math", Content: []*paperdoc.Span{
			{Type: "math", Node: &mathRef},
			{Type: "text", Text: &tagSpan},
		}},
	}}
	owners := &glyphowner.Owners{Leaves: []string{"n-math"}, Pages: []glyphowner.Page{{Number: 1,
		Text: []string{"(", "1", ")", "=", "(", "1", ")"}, Leaf: []int{1, 1, 1, 1, 1, 1, 1}}}}
	index := &ownerIndex{owners: owners, leaves: map[string]int{"n-math": 1}, formulas: map[[2]int64]string{{9, 1}: "m9"},
		nodes: map[string]string{"m9": "n-math"}}
	fill := newTreeFill(ownerTreeNodes(document), entities)
	fill.boxes = [][]int64{{5, 5, 5, 5, 5, 5, 5}}
	_, text := tagText(OwnerStreamRecord{BoxEntity: 5, Items: []OwnerFlowItem{
		{Tag: true, Text: "(1"}, {Tag: true}, {Tag: true, Text: ")"},
	}})
	fill.tagTexts = map[int64][]string{5: {text}}
	fill.claimTags(index)
	want := []string{"n-math", "n-math", "n-math", "n-math", "n-disp", "n-disp", "n-disp"}
	for at, leaf := range owners.Pages[0].Leaf {
		if owners.Leaves[leaf-1] != want[at] {
			t.Fatalf("glyph %d: %q (leaves %v)", at, owners.Leaves[leaf-1], owners.Pages[0].Leaf)
		}
	}
	if box, none := tagText(OwnerStreamRecord{BoxEntity: 5, Items: []OwnerFlowItem{{Text: "x"}}}); box != 0 || none != "" {
		t.Fatalf("untagged item read as a tag: %d %q", box, none)
	}
}

// An unowned glyph of a formula with no node of its own, set in an xy picture held in a display, goes to the
// display's formula; glyphs inside an exported TikZ picture stay unowned even on the formula's baseline.
func TestReownCrossesAnXyPictureAndStopsAtTikzInAFormula(t *testing.T) {
	entities := []printtree.Entity{
		{ID: 1, Type: "display"},
		{ID: 2, Type: "formula", Parent: 1, Info: map[string]any{"formula": float64(2), "display": true}},
		{ID: 3, Type: "picture", Parent: 2, Info: map[string]any{"picture_kind": "xy"}},
		{ID: 4, Type: "formula", Parent: 3, Info: map[string]any{"formula": float64(1)}},
		{ID: 5, Type: "picture", Parent: 2, Info: map[string]any{"picture_kind": "tikz"}},
		{ID: 6, Type: "formula", Parent: 5, Info: map[string]any{"formula": float64(3)}},
	}
	owners := &glyphowner.Owners{Leaves: []string{"n-math"}, Pages: []glyphowner.Page{{Number: 1,
		Text: []string{"a", "x", "y", "5", "b"}, Y: []float64{50, 50, 50, 50, 50}, Leaf: []int{1, 0, 0, 0, 1}}}}
	index := &ownerIndex{owners: owners, leaves: map[string]int{"n-math": 1}, formulas: map[[2]int64]string{{2, 1}: "m2"},
		nodes: map[string]string{"m2": "n-math"}}
	fill := newTreeFill(ownerTreeNodes(&paperdoc.Document{}), entities)
	fill.boxes = [][]int64{{2, 4, 6, 5, 2}}
	fill.formulas = [][]int64{{2, 1, 3, 0, 2}}
	fill.decorated = [][]bool{make([]bool, 5)}
	fill.reown(index)
	want := []int{1, 1, 0, 0, 1}
	for i, got := range owners.Pages[0].Leaf {
		if got != want[i] {
			t.Fatalf("glyph %d: leaf %d, want %d (all %v)", i, got, want[i], owners.Pages[0].Leaf)
		}
	}
}
