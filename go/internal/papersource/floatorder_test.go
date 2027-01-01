package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func testPara(id, text string) *paperdoc.Node {
	return &paperdoc.Node{
		ID:         id,
		Type:       "paragraph",
		Provenance: paperdoc.Provenance{InspectionKey: id},
		Content:    []*paperdoc.Span{{Type: "text", Text: &text}},
	}
}

func testDisplay(id string, entity int64) *paperdoc.Node {
	return &paperdoc.Node{
		ID:         id,
		Type:       "display_math",
		Provenance: paperdoc.Provenance{InspectionKey: id},
		Semantics:  &paperdoc.Semantics{Kind: new("equation"), Entity: &entity},
	}
}

func testFloat(id, kind, childID string) (*paperdoc.Node, *paperdoc.Node) {
	capNode := testPara(childID, "Figure caption")
	floatNode := &paperdoc.Node{
		ID:         id,
		Type:       kind,
		Children:   []string{childID},
		Provenance: paperdoc.Provenance{InspectionKey: id},
	}
	return floatNode, capNode
}

func testDocWithParIndent(children []string, nodes map[string]*paperdoc.Node, parIndentSP int64) *paperdoc.Document {
	root := &paperdoc.Node{ID: "root", Type: "document", Children: children}
	nodes["root"] = root
	doc := &paperdoc.Document{
		Root:         "root",
		Nodes:        nodes,
		PageGeometry: &paperdoc.PageGeometry{ParIndentSP: &parIndentSP},
	}
	// Populate MainBlockOrder and BlockOrder in initial tree order.
	var blocks []string
	var walk func(id string)
	walk = func(id string) {
		n := nodes[id]
		if n == nil {
			return
		}
		if n.Type == "paragraph" || n.Type == "display_math" || n.Type == "heading" {
			blocks = append(blocks, id)
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk("root")
	doc.MainBlockOrder = blocks
	doc.BlockOrder = slices.Clone(blocks)
	return doc
}

func TestReorderFloatsMovesFloatOutOfSplitDisplayAndContinuation(t *testing.T) {
	f1, fc1 := testFloat("f1", "figure_float", "fc1")
	nodes := map[string]*paperdoc.Node{
		"p1": testPara("p1", "We write the probabilities as"),
		"d1": testDisplay("d1", 23),
		"d2": testDisplay("d2", 23),
		"f1": f1, "fc1": fc1,
		"d3": testDisplay("d3", 23),
		"p2": testPara("p2", "where g is a letter."),
		"p3": testPara("p3", "The text goes on in a new paragraph."),
	}
	// Note block stays at the end of BlockOrder untouched.
	nodes["note1"] = &paperdoc.Node{ID: "note1", Type: "note", Children: []string{"nb1"}}
	nodes["nb1"] = testPara("nb1", "A footnote.")

	doc := testDocWithParIndent([]string{"p1", "d1", "d2", "f1", "d3", "p2", "p3"}, nodes, 983040) // ~14.94 bp
	doc.NoteOrder = []string{"note1"}
	doc.BlockOrder = append(doc.BlockOrder, "nb1")

	cols := []reading.Extent{{Left: 72, Right: 468}}
	lines := map[string][]reading.Extent{
		"p1": {{Left: 87, Right: 468}, {Left: 72, Right: 220}},
		"p2": {{Left: 72, Right: 210}},
		"p3": {{Left: 87, Right: 340}},
	}
	reorderFloats(doc, lines, cols)

	wantChildren := []string{"p1", "d1", "d2", "d3", "p2", "f1", "p3"}
	if !slices.Equal(doc.Nodes["root"].Children, wantChildren) {
		t.Fatalf("root children = %v, want %v", doc.Nodes["root"].Children, wantChildren)
	}
	wantMain := []string{"p1", "d1", "d2", "d3", "p2", "fc1", "p3"}
	if !slices.Equal(doc.MainBlockOrder, wantMain) {
		t.Fatalf("MainBlockOrder = %v, want %v", doc.MainBlockOrder, wantMain)
	}
	wantBlocks := append(slices.Clone(wantMain), "nb1")
	if !slices.Equal(doc.BlockOrder, wantBlocks) {
		t.Fatalf("BlockOrder = %v, want %v", doc.BlockOrder, wantBlocks)
	}
	if !slices.Equal(doc.NoteOrder, []string{"note1"}) {
		t.Fatalf("NoteOrder changed: %v", doc.NoteOrder)
	}
}

func TestReorderFloatsMovesFloatBetweenParagraphAndDisplayWithCapitalContinuation(t *testing.T) {
	f1, fc1 := testFloat("f1", "figure_float", "fc1")
	nodes := map[string]*paperdoc.Node{
		"p1": testPara("p1", "The concatenation procedure is illustrated in Eq. (2)."),
		"f1": f1, "fc1": fc1,
		"d1": testDisplay("d1", 24),
		"p2": testPara("p2", "Where concat represents the concatenation function."),
	}
	doc := testDocWithParIndent([]string{"p1", "f1", "d1", "p2"}, nodes, 1155055) // ~17.56 bp
	cols := []reading.Extent{{Left: 111, Right: 484}}
	lines := map[string][]reading.Extent{
		"p1": {{Left: 128.4, Right: 484}, {Left: 110.9, Right: 484}},
		"p2": {{Left: 110.9, Right: 484}, {Left: 110.9, Right: 320}},
	}
	reorderFloats(doc, lines, cols)

	want := []string{"p1", "d1", "p2", "f1"}
	if !slices.Equal(doc.Nodes["root"].Children, want) {
		t.Fatalf("children = %v, want %v", doc.Nodes["root"].Children, want)
	}
}

func TestReorderFloatsPreservesOrderOfMultipleFloatsInChain(t *testing.T) {
	f1, fc1 := testFloat("f1", "figure_float", "fc1")
	f2, fc2 := testFloat("f2", "table_float", "fc2")
	f3, fc3 := testFloat("f3", "figure_float", "fc3")
	nodes := map[string]*paperdoc.Node{
		"d1": testDisplay("d1", 79),
		"f1": f1, "fc1": fc1,
		"f2": f2, "fc2": fc2,
		"d2": testDisplay("d2", 79),
		"p1": testPara("p1", "and therefore"),
		"f3": f3, "fc3": fc3,
		"d3": testDisplay("d3", 80),
		"p2": testPara("p2", "Next paragraph begins here."),
	}
	doc := testDocWithParIndent([]string{"d1", "f1", "f2", "d2", "p1", "f3", "d3", "p2"}, nodes, 720896)
	cols := []reading.Extent{{Left: 49, Right: 563}}
	lines := map[string][]reading.Extent{
		"p1": {{Left: 49, Right: 120}},
		"p2": {{Left: 60, Right: 300}},
	}
	reorderFloats(doc, lines, cols)

	want := []string{"d1", "d2", "p1", "d3", "f1", "f2", "f3", "p2"}
	if !slices.Equal(doc.Nodes["root"].Children, want) {
		t.Fatalf("children = %v, want %v", doc.Nodes["root"].Children, want)
	}
}

func TestReorderFloatsLeavesFloatsOutsideSentenceChainsAlone(t *testing.T) {
	f1, fc1 := testFloat("f1", "figure_float", "fc1")
	f2, fc2 := testFloat("f2", "figure_float", "fc2")
	f3, fc3 := testFloat("f3", "figure_float", "fc3")
	f4, fc4 := testFloat("f4", "figure_float", "fc4")
	runin := true
	pRunin := testPara("pr", "Remark. Something new.")
	pRunin.Semantics = &paperdoc.Semantics{Kind: new("heading"), Runin: &runin}
	nodes := map[string]*paperdoc.Node{
		"h1": {ID: "h1", Type: "heading", Provenance: paperdoc.Provenance{InspectionKey: "h1"}},
		"f1": f1, "fc1": fc1,
		"d1": testDisplay("d1", 10),
		"f2": f2, "fc2": fc2,
		"d2": testDisplay("d2", 11), // different display entity
		"f3": f3, "fc3": fc3,
		"p1": testPara("p1", "Indented new paragraph."),
		"f4": f4, "fc4": fc4,
		"pr": pRunin,
	}
	initial := []string{"h1", "f1", "d1", "f2", "d2", "f3", "p1", "f4", "pr"}
	doc := testDocWithParIndent(slices.Clone(initial), nodes, 983040)
	cols := []reading.Extent{{Left: 72, Right: 468}}
	lines := map[string][]reading.Extent{
		"p1": {{Left: 87, Right: 300}},
		"pr": {{Left: 72, Right: 300}},
	}
	reorderFloats(doc, lines, cols)

	if !slices.Equal(doc.Nodes["root"].Children, initial) {
		t.Fatalf("children changed: got %v, want %v", doc.Nodes["root"].Children, initial)
	}
}

func TestReorderFloatsTwoColumnsAndZeroParIndent(t *testing.T) {
	// Two-column layout: continuation paragraph in right column (left=310) vs new indented paragraph in right column (left=325).
	f1, fc1 := testFloat("f1", "figure_float", "fc1")
	f2, fc2 := testFloat("f2", "figure_float", "fc2")
	nodes := map[string]*paperdoc.Node{
		"d1": testDisplay("d1", 1),
		"f1": f1, "fc1": fc1,
		"p1": testPara("p1", "For all n > 0."),
		"d2": testDisplay("d2", 2),
		"f2": f2, "fc2": fc2,
		"p2": testPara("p2", "Next we consider."),
	}
	doc := testDocWithParIndent([]string{"d1", "f1", "p1", "d2", "f2", "p2"}, nodes, 983040)
	cols := []reading.Extent{{Left: 49, Right: 290}, {Left: 310, Right: 551}, {Left: 49, Right: 551}}
	lines := map[string][]reading.Extent{
		"p1": {{Left: 310, Right: 410}},
		"p2": {{Left: 325, Right: 450}},
	}
	reorderFloats(doc, lines, cols)
	want := []string{"d1", "p1", "d2", "f1", "f2", "p2"}
	if !slices.Equal(doc.Nodes["root"].Children, want) {
		t.Fatalf("two-column children = %v, want %v", doc.Nodes["root"].Children, want)
	}

	// Zero parindent: lowercase continuation moves float, uppercase does not.
	f3, fc3 := testFloat("f3", "figure_float", "fc3")
	f4, fc4 := testFloat("f4", "figure_float", "fc4")
	zeroNodes := map[string]*paperdoc.Node{
		"d1": testDisplay("d1", 1),
		"f3": f3, "fc3": fc3,
		"p1": testPara("p1", "where x is positive."),
		"d2": testDisplay("d2", 2),
		"f4": f4, "fc4": fc4,
		"p2": testPara("p2", "Next we prove."),
	}
	zeroDoc := testDocWithParIndent([]string{"d1", "f3", "p1", "d2", "f4", "p2"}, zeroNodes, 0)
	zeroLines := map[string][]reading.Extent{
		"p1": {{Left: 72, Right: 220}},
		"p2": {{Left: 72, Right: 220}},
	}
	reorderFloats(zeroDoc, zeroLines, []reading.Extent{{Left: 72, Right: 468}})
	wantZero := []string{"d1", "p1", "d2", "f3", "f4", "p2"}
	if !slices.Equal(zeroDoc.Nodes["root"].Children, wantZero) {
		t.Fatalf("zero-parindent children = %v, want %v", zeroDoc.Nodes["root"].Children, wantZero)
	}
}

func TestReorderFloatsKeepsPageListMonotonic(t *testing.T) {
	f1, fc1 := testFloat("f1", "figure_float", "fc1")
	nodes := map[string]*paperdoc.Node{
		"p1": testPara("p1", "We write"),
		"d1": testDisplay("d1", 23),
		"f1": f1, "fc1": fc1,
		"d2": testDisplay("d2", 23),
		"p2": testPara("p2", "where g is a letter."),
		"p3": testPara("p3", "The text goes on."),
	}
	doc := testDocWithParIndent([]string{"p1", "d1", "f1", "d2", "p2", "p3"}, nodes, 983040)
	cols := []reading.Extent{{Left: 72, Right: 468}}
	lines := map[string][]reading.Extent{
		"p1": {{Left: 87, Right: 200}},
		"p2": {{Left: 72, Right: 200}},
		"p3": {{Left: 87, Right: 200}},
	}
	reorderFloats(doc, lines, cols)

	source := &Source{
		pageSets: map[string][]int64{
			"p1": {1}, "d1": {1}, "fc1": {2}, "d2": {2}, "p2": {2}, "p3": {2},
		},
	}
	pageList := source.PageList(doc, nil)
	if len(pageList.Pages) != 2 {
		t.Fatalf("pages = %+v, want 2 pages", pageList.Pages)
	}
	if pageList.Pages[0].Node != "p1" || pageList.Pages[1].Node != "d2" {
		t.Fatalf("page anchors = (%s, %s), want (p1, d2)", pageList.Pages[0].Node, pageList.Pages[1].Node)
	}
}

// A figure with the text around it (wrapfig), or one set with [H], stands where the author set it: the unindented text beside it, which
// wrapfig begins with \noindent, does not make it a figure that a page break put between a display and its sentence (books/0006).
func TestReorderFloatsLeavesAFloatTheAuthorSetHere(t *testing.T) {
	stays, moves := []string{"p1", "d1", "f1", "p2"}, []string{"p1", "d1", "p2", "f1"}
	for _, given := range []struct {
		placement, text string
		want            []string
	}{{"H", "We must also have conditions.", stays}, {"H", "where m is the mass.", stays}, {"tbp", "We must also have conditions.", moves},
		{"HW", "We must also have conditions.", stays}, {"HW", "where m is the mass.", moves}} {
		figure, caption := testFloat("f1", "figure_float", "fc1")
		figure.Semantics = &paperdoc.Semantics{Placement: &given.placement}
		nodes := map[string]*paperdoc.Node{"p1": testPara("p1", "The region is"), "d1": testDisplay("d1", 5), "f1": figure, "fc1": caption,
			"p2": testPara("p2", given.text)}
		doc := testDocWithParIndent([]string{"p1", "d1", "f1", "p2"}, nodes, 15*65536)
		lines := map[string][]reading.Extent{"p2": {{Left: 100, Right: 300}, {Left: 100, Right: 300}}}
		reorderFloats(doc, lines, []reading.Extent{{Left: 100, Right: 300}})
		if got := nodes["root"].Children; !slices.Equal(got, given.want) {
			t.Errorf("%s, %s: %v", given.placement, given.text, got)
		}
	}
}
