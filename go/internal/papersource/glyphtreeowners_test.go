package papersource

import (
	"slices"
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

// A glyph inside a TikZ picture held in a display is the picture's own text, not the display's tag, even when TeX
// did not place it (flag 8): the export keeps the picture as a figure (decision 162, papers/0191).
func TestTreeFillGivesPictureGlyphNoTag(t *testing.T) {
	entities := []printtree.Entity{
		{ID: 1, Type: "display"},
		{ID: 2, Type: "formula", Parent: 1, Info: map[string]any{"display": true}},
		{ID: 3, Type: "picture", Parent: 2, Info: map[string]any{"picture": float64(3), "picture_kind": "tikz"}},
		{ID: 4, Type: "formula", Parent: 3, Info: map[string]any{"formula": float64(9)}},
	}
	mathRef, tagText := "n-math", "(1)"
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n-math": {Type: "math"},
		"n-disp": {Type: "display_math", Content: []*paperdoc.Span{
			{Type: "math", Node: &mathRef}, {Type: "text", Text: &tagText},
		}},
	}}
	owners := &glyphowner.Owners{Leaves: []string{"n-math", "n-disp"}, Pages: []glyphowner.Page{{
		Number: 1, Text: []string{"x", "(", "1", ")", "y"},
		X: []float64{100, 300, 305, 310, 500}, Y: []float64{50, 50, 50, 50, 50},
		Leaf: []int{1, 0, 0, 0, 0}, Unknown: []int{1, 2, 3, 4},
	}}}
	index := &ownerIndex{owners: owners, leaves: map[string]int{"n-math": 1, "n-disp": 2}}
	fill := newTreeFill(ownerTreeNodes(document), entities)
	fill.boxes = [][]int64{{2, 2, 2, 2, 4}}
	fill.decorated = [][]bool{make([]bool, 5)}
	fill.count(index)
	fill.fill(index)
	if got := index.owners.Pages[0].Leaf[4]; got != 0 {
		t.Fatalf("picture glyph owned by %q, want no node", index.owners.Leaves[got-1])
	}
	if got := index.owners.Pages[0].Leaf[1]; got != 2 {
		t.Fatalf("tag glyph owned by %d, want the display block", got)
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
	inheritLineEndHyphens(&page, []int64{1, 0, 2, 1, 0, 1}, make([]int64, 6), make([]bool, 6))
	if page.Leaf[1] != 1 || page.Leaf[4] != 0 {
		t.Fatalf("leaves %v", page.Leaf)
	}
}

// A \- discretionary between two inline formulas is the paragraph's text: the line-end hyphen takes the node of the
// flow item beside it, not the formula's math node (whose MathML prints no hyphen). Without a flow item, inside a
// formula or inside a line it takes no node and stays for inheritLineEndHyphens.
func TestFormulaLineEndHyphenTakesTheParagraph(t *testing.T) {
	formula := glyphMapPage{Page: 2}
	formula.Glyphs.Owner = []int64{226, 0, 226}
	formula.Glyphs.Slot = []int64{38, 0, 39}
	formula.Glyphs.Formula = []int64{23, 0, 24}
	owners := &glyphowner.Owners{Leaves: []string{"n-math", "n-par", "n-math2"}, Pages: []glyphowner.Page{{
		Number: 2, Text: []string{"a", "-", "n"}, Y: []float64{10, 10, 700}, Leaf: []int{1, 0, 3}}}}
	index := &ownerIndex{owners: owners, leaves: map[string]int{"n-math": 1, "n-par": 2, "n-math2": 3},
		math:   map[string]bool{"n-math": true, "n-math2": true},
		blocks: map[reading.SlotKey]string{{Owner: 226, Slot: 38, Page: 2}: "b40"}, nodes: map[string]string{"b40": "n-par"}}
	index.inheritFormulaLineEndHyphens(&owners.Pages[0], formula)
	inheritLineEndHyphens(&owners.Pages[0], formula.Glyphs.Owner, formula.Glyphs.Formula, make([]bool, 3))
	if leaf := owners.Pages[0].Leaf[1]; leaf != 2 {
		t.Fatalf("hyphen leaf %d, want the paragraph's 2 (%v)", leaf, owners.Pages[0].Leaf)
	}
	for name, mutate := range map[string]func(*glyphowner.Page, *glyphMapPage){
		"no flow item":     func(*glyphowner.Page, *glyphMapPage) { index.blocks = map[reading.SlotKey]string{} },
		"inside a formula": func(_ *glyphowner.Page, g *glyphMapPage) { g.Glyphs.Formula[1] = 23 },
		"inside a line":    func(p *glyphowner.Page, _ *glyphMapPage) { p.Y[2] = p.Y[1] },
		"after text":       func(p *glyphowner.Page, _ *glyphMapPage) { p.Leaf[0] = 2; index.math["n-par"] = false },
	} {
		page := glyphowner.Page{Number: 2, Text: []string{"a", "-", "n"}, Y: []float64{10, 10, 700}, Leaf: []int{1, 0, 3}}
		glyphs := formula
		glyphs.Glyphs.Owner = slices.Clone(formula.Glyphs.Owner)
		glyphs.Glyphs.Slot = slices.Clone(formula.Glyphs.Slot)
		glyphs.Glyphs.Formula = slices.Clone(formula.Glyphs.Formula)
		index.blocks = map[reading.SlotKey]string{{Owner: 226, Slot: 38, Page: 2}: "b40"}
		index.math = map[string]bool{"n-math": true, "n-math2": true}
		mutate(&page, &glyphs)
		index.inheritFormulaLineEndHyphens(&page, glyphs)
		if page.Leaf[1] != 0 {
			t.Fatalf("%s: hyphen leaf %d, want 0 (%v)", name, page.Leaf[1], page.Leaf)
		}
	}
}

// When the pre-break glyph (at-1) has no mapped SlotKey while the next line's glyph (at+1) belongs
// to another block (e.g. a footnote or float), flowNode must not cross the line break.
func TestFormulaLineEndHyphenDoesNotCrossLineBreak(t *testing.T) {
	glyphs := glyphMapPage{Page: 2}
	glyphs.Glyphs.Owner = []int64{226, 0, 300}
	glyphs.Glyphs.Slot = []int64{38, 0, 1}
	glyphs.Glyphs.Formula = []int64{23, 0, 0}
	page := glyphowner.Page{
		Number: 2,
		Text:   []string{"a", "-", "F"},
		Y:      []float64{10, 10, 700},
		Leaf:   []int{1, 0, 2},
	}
	index := &ownerIndex{
		owners: &glyphowner.Owners{Leaves: []string{"n-math", "n-foot"}, Pages: []glyphowner.Page{page}},
		leaves: map[string]int{"n-math": 1, "n-foot": 2},
		math:   map[string]bool{"n-math": true},
		blocks: map[reading.SlotKey]string{
			{Owner: 300, Slot: 1, Page: 2}: "b-foot",
		},
		nodes: map[string]string{"b-foot": "n-foot"},
	}
	index.inheritFormulaLineEndHyphens(&page, glyphs)
	if page.Leaf[1] != 0 {
		t.Fatalf("hyphen crossed line break to leaf %d, want 0 (%v)", page.Leaf[1], page.Leaf)
	}
	inheritLineEndHyphens(&page, glyphs.Glyphs.Owner, glyphs.Glyphs.Formula, make([]bool, 3))
	if page.Leaf[1] == 2 {
		t.Fatalf("hyphen crossed line break to footnote leaf 2 (%v)", page.Leaf)
	}
}

// A line-end hyphen after a page decoration's glyph has no node to take: it is declared unplaced, while a hyphen
// after an unowned glyph that is no decoration stays unexplained, and a hyphen inside a decoration line is no break.
func TestDecorationLineEndHyphenIsDeclaredUnplaced(t *testing.T) {
	decorated := []bool{true, false, false}
	page := glyphowner.Page{Text: []string{"a", "-", "N"}, Y: []float64{10, 10, 700}, Leaf: []int{0, 0, 0}}
	inheritLineEndHyphens(&page, []int64{50, 0, 50}, make([]int64, 3), decorated)
	if !slices.Equal(page.Unknown, []int{1}) || page.Leaf[1] != 0 {
		t.Fatalf("decoration hyphen: unknown %v leaves %v", page.Unknown, page.Leaf)
	}
	plain := glyphowner.Page{Text: []string{"a", "-", "N"}, Y: []float64{10, 10, 700}, Leaf: []int{0, 0, 0}}
	inheritLineEndHyphens(&plain, []int64{50, 0, 50}, make([]int64, 3), make([]bool, 3))
	if len(plain.Unknown) != 0 || plain.Leaf[1] != 0 {
		t.Fatalf("unowned hyphen: unknown %v leaves %v", plain.Unknown, plain.Leaf)
	}
	inside := glyphowner.Page{Text: []string{"a", "-", "b"}, Y: []float64{10, 10, 10}, Leaf: []int{0, 0, 0}}
	inheritLineEndHyphens(&inside, []int64{50, 0, 50}, make([]int64, 3), decorated)
	if len(inside.Unknown) != 0 {
		t.Fatalf("a hyphen inside a decoration line: unknown %v", inside.Unknown)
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

// A repeated longtable head copy whose occurrence the grid dropped (papers6/0622: the stacked
// head cell ships again on pages 4 and 5, but only its first copy on page 3 kept a math node):
// its glyphs, formula material and a formula-box hyphen alike, are declared unplaced — the
// canonical copy's node already claims the formula once; a glyph inside a picture is not declared.
func TestReownRepeatedHeadCopyIsDeclaredUnplaced(t *testing.T) {
	entities := []printtree.Entity{
		{ID: 1, Type: "table"},
		{ID: 3, Type: "cell", Parent: 1, Info: map[string]any{"cell": float64(13)}},
		{ID: 2, Type: "formula", Parent: 3, Info: map[string]any{"formula": float64(4)}},
		{ID: 6, Type: "picture", Parent: 2, Info: map[string]any{"picture_kind": "tikz"}},
		{ID: 7, Type: "formula", Parent: 6, Info: map[string]any{"formula": float64(4)}},
	}
	node := func(key string) *paperdoc.Node {
		return &paperdoc.Node{Type: "math", Provenance: paperdoc.Provenance{InspectionKey: key}}
	}
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{"n-first": node("m1"), "n-head": node("m2")}}
	retention := []MathOccurrence{
		{ID: "m1", Formula: 2, Pages: []int64{2}},
		{ID: "m2", Formula: 4, Pages: []int64{3}},
		{ID: "m3", Formula: 4, Pages: []int64{4}},
		{ID: "m4", Formula: 4, Pages: []int64{5}},
	}
	index := newOwnerIndex(document, retention, nil, nil)
	if got := index.formulaNodes[4]; got != "n-head" {
		t.Fatalf("formula 4's canonical node %q, want n-head", got)
	}
	index.owners.Pages = append(index.owners.Pages, glyphowner.Page{Number: 4,
		Text: []string{"T", "e", "[", "-", "y"}, Leaf: []int{0, 0, 0, 0, 0}})
	fill := newTreeFill(ownerTreeNodes(document), entities)
	fill.boxes = [][]int64{{2, 2, 2, 2, 7}}
	fill.formulas = [][]int64{{4, 4, 4, 0, 4}}
	fill.decorated = [][]bool{make([]bool, 5)}
	fill.reown(index)
	leaves := index.owners.Pages[0].Leaf
	for at := 0; at < 5; at++ {
		if leaves[at] != 0 {
			t.Fatalf("repeated copy glyph %d leaf %d, want none", at, leaves[at])
		}
	}
	if unknown := index.owners.Pages[0].Unknown; !slices.Equal(unknown, []int{0, 1, 2, 3}) {
		t.Fatalf("repeated copy unknown %v, want [0 1 2 3]", unknown)
	}
}

// A flow item the collector excluded as page decoration belongs to no node.
func TestDecorationFlowItemsHaveNoOwner(t *testing.T) {
	records := []OwnerStreamRecord{{Code: "excluded_page_decoration", Owner: 21, Slot: 1, Page: 2, HasOwner: true, HasSlot: true, HasPage: true}}
	index := &ownerIndex{blocks: map[reading.SlotKey]string{{Owner: 21, Slot: 1, Page: 2}: "b1"},
		nodes: map[string]string{"b1": "n-par"}, decorations: readOwnerHints(records).decorations}
	if got := index.owner(2, 0, 21, 1, ""); got != "" {
		t.Fatalf("decoration owned by %q", got)
	}
	if got := index.owner(2, 0, 21, 2, ""); got != "" {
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
	// With microtype the record names the brackets alone, too, before and behind the whole (papers6/0741).
	again := newTreeFill(ownerTreeNodes(document), entities)
	again.boxes, again.tagTexts = fill.boxes, map[int64][]string{5: {"(", ")", text, "(", ")", text}}
	claimed := slices.Clone(owners.Pages[0].Leaf)
	for at := range owners.Pages[0].Leaf {
		owners.Pages[0].Leaf[at] = 1
	}
	again.claimTags(index)
	if !slices.Equal(owners.Pages[0].Leaf, claimed) {
		t.Fatalf("named in pieces and whole: %v, want %v", owners.Pages[0].Leaf, claimed)
	}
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

// A placed glyph inside an xy picture held in a display (books/0007's equation* diagrams) must not
// cross its picture boundary via displayOf into an enclosing container or display tag.
func TestTreeFillPlacedPictureGlyphStaysUnowned(t *testing.T) {
	entities := []printtree.Entity{
		{ID: 1, Type: "heading_title"},
		{ID: 2, Type: "display", Parent: 1},
		{ID: 3, Type: "formula", Parent: 2, Info: map[string]any{"display": true}},
		{ID: 4, Type: "picture", Parent: 3, Info: map[string]any{"picture": float64(1), "picture_kind": "xy"}},
		{ID: 5, Type: "formula", Parent: 4, Info: map[string]any{"formula": float64(11)}},
	}
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n-par": {Type: "paragraph"},
	}}
	owners := &glyphowner.Owners{Leaves: []string{"n-par"}, Pages: []glyphowner.Page{{
		Number: 1,
		Text:   []string{"H", "a", "p"},
		X:      []float64{10, 100, 120},
		Y:      []float64{20, 50, 50},
		Leaf:   []int{1, 0, 0},
	}}}
	index := &ownerIndex{owners: owners, leaves: map[string]int{"n-par": 1}}
	fill := newTreeFill(ownerTreeNodes(document), entities)
	fill.boxes = [][]int64{{1, 5, 5}}
	fill.decorated = [][]bool{make([]bool, 3)}
	fill.count(index)
	fill.fill(index)
	if got := owners.Pages[0].Leaf; got[0] != 1 || got[1] != 0 || got[2] != 0 {
		t.Fatalf("placed picture glyphs stolen: leaves %v, want [1 0 0]", got)
	}
	if display := fill.displayOf(5); display != 0 {
		t.Fatalf("displayOf crossed picture entity: got %d, want 0", display)
	}
}
