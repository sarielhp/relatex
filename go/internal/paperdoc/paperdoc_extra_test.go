package paperdoc

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/sourcealt"
)

func expectPaperFailure(t *testing.T, want string, run func()) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatalf("no failure, want %q", want)
		}
		failure, ok := recovered.(PaperError)
		if !ok || failure.Message != want {
			t.Fatalf("failure = %#v, want %q", recovered, want)
		}
	}()
	run()
}

func testBuilder(assets *AssetsIn) *builder {
	return newBuilder(BuildInput{
		Identity: Identity{InputSHA256: strings.Repeat("a", 64)},
		Reading:  readingOf(map[string]any{}),
		Assets:   assets,
	})
}

// The symbol builder keeps a drawn mark's name and text, and gives its image the QED alt text.
func TestBuildSymbolKeepsItsNameTextAndMarkImage(t *testing.T) {
	b := testBuilder(nil)
	plain := b.buildSymbol(&spanIn{kind: "symbol", name: new("qed"), text: new("■")})
	if plain.Type != "symbol" || textOf(plain.Name) != "qed" || textOf(plain.Text) != "■" {
		t.Fatalf("symbol = %+v", plain)
	}
	asset := strings.Repeat("b", 64)
	withImage := testBuilder(&AssetsIn{Items: map[string]map[string]any{asset: {"schema_version": mediaVersion}}})
	drawn := withImage.buildSymbol(&spanIn{kind: "symbol", name: new("qed_open_square"),
		image: &spanIn{kind: "image", id: "mark", sha256: asset, widthSP: int64(10), heightSP: int64(10)}})
	if drawn.Type != "symbol" || drawn.Image == nil || textOf(drawn.Image.Alt) != EndOfProof ||
		textOf(drawn.Image.AltProvenance) != Inferred || drawn.Image.LongDescription != nil || drawn.Image.DescriptionDetails != nil {
		t.Fatalf("mark image = %+v", drawn.Image)
	}
}

// The note builder owns a reading root, its blocks, its labels (a formula label owns its math node)
// and its callsites, and its serialized node lists them.
func TestBuildNoteOwnsLabelsCallsitesAndMath(t *testing.T) {
	b := testBuilder(nil)
	text := "Note"
	note := &noteIn{
		id: 42, entity: 1, parent: 0, number: "1",
		structure: &structureIn{verified: true, nodes: []*structureNodeIn{
			{id: 1, role: "footnote", content: []structureItemIn{{block: new("b1")}}},
		}},
		blocks:    []*blockIn{{id: "b1", kind: "paragraph", entity: 2, content: []*spanIn{{kind: "text", text: &text}}}},
		labels:    []noteLabelIn{{text: "1", block: "b1", occurrence: new("m1")}},
		callsites: []Callsite{{ID: "c1", Block: "b1"}},
	}
	b.buildNote(note)
	id := b.uid("note", int64(42))
	node := b.nodes[id]
	if node.Type != "note" || !node.HasNote || textOf(node.Number) != "1" || len(node.Labels) != 1 ||
		textOf(node.Labels[0].Math) != b.uid("math", "m1") || len(node.Callsites) != 1 {
		t.Fatalf("note node = %+v", node)
	}
	block := b.nodes[b.uid("block", "b1")]
	if len(block.Children) != 1 || block.Children[0] != b.uid("math", "m1") {
		t.Fatalf("label math not owned by its block: %v", block.Children)
	}
	record := node.Map()
	if len(record["labels"].([]any)) != 1 || len(record["callsites"].([]any)) != 1 {
		t.Fatalf("serialized note = %v", record)
	}
}

// describe carries a figure's source description onto the image, naming where it came from.
func TestDescribeImageDescriptionProvenance(t *testing.T) {
	for _, test := range []struct {
		name        string
		description sourcealt.Description
		wantProv    string
	}{{
		name:        "source",
		description: sourcealt.Description{Alt: "A disk.", Long: "A disk.", Details: "Built in two steps."},
		wantProv:    "source",
	}, {
		name:        "macro",
		description: sourcealt.Description{Alt: "A disk.", Macro: true},
		wantProv:    "source_macro",
	}, {
		name:        "inferred",
		description: sourcealt.Description{Alt: "Chess position.", Inferred: true},
		wantProv:    Inferred,
	}} {
		t.Run(test.name, func(t *testing.T) {
			image := describe(&Span{}, test.description)
			if textOf(image.AltProvenance) != test.wantProv || textOf(image.Alt) != test.description.Alt {
				t.Fatalf("described image = %+v", image)
			}
			if test.description.Long != "" && (textOf(image.LongDescription) != test.description.Long ||
				textOf(image.DescriptionDetails) != test.description.Details) {
				t.Fatalf("long description = %+v", image)
			}
		})
	}
	decorative := describe(&Span{}, sourcealt.Description{Decorative: true})
	if decorative.Decorative == nil || !*decorative.Decorative || decorative.Alt != nil {
		t.Fatalf("decorative image = %+v", decorative)
	}
}

func mathRowNode(id string, index int64, tag *string) *Node {
	path := fmt.Sprintf("/math/mtable/mtr[%d]", index)
	return &Node{ID: id, Type: "math_row", Index: &index, Tag: tag, HasTag: true, MathMLPath: &path}
}

// A math node's rows must be ordered, present in its MathML, and tagged as the MathML tags them.
func TestValidateMathChecksRowsAgainstTheMathML(t *testing.T) {
	newValidation := func(rows ...*Node) *validation {
		nodes := map[string]*Node{}
		children := []string{}
		for _, row := range rows {
			nodes[row.ID] = row
			children = append(children, row.ID)
		}
		nodes["m1"] = &Node{ID: "m1", Type: "math", Children: children, MathML: new(lineMathML("", "(20)"))}
		return &validation{doc: &Document{SchemaVersion: "paper-0.2"}, nodes: nodes}
	}
	tagged := "(20)"
	valid := newValidation(mathRowNode("r1", 1, &tagged))
	valid.validateMath(valid.nodes["m1"])
	expectPaperFailure(t, "Invalid mathematical row", func() {
		v := newValidation(mathRowNode("r1", 2, &tagged))
		v.validateMath(v.nodes["m1"])
	})
	expectPaperFailure(t, "Missing mathematical row", func() {
		v := newValidation(mathRowNode("r1", 1, &tagged), mathRowNode("r2", 2, &tagged))
		v.validateMath(v.nodes["m1"])
	})
	for want, tag := range map[string]*string{`"(7)"`: new("(7)"), `""`: nil} {
		expectPaperFailure(t, "Mathematical tag mismatch in row 1 of m1: "+want+` in the document, "(20)" in the formula`, func() {
			v := newValidation(mathRowNode("r1", 1, tag))
			v.validateMath(v.nodes["m1"])
		})
	}
}

// A formula's references carry their label's target, and a text box reference must name a cell's text.
func TestValidateMathReferencesChecksLabelsAndTextBoxes(t *testing.T) {
	cellID := "n-" + strings.Repeat("c", 64)
	v := &validation{doc: &Document{Labels: map[string]*Label{"dfn:a": {Target: "target-1"}, "cell:x": {Target: cellID}}},
		nodes: map[string]*Node{cellID: {ID: cellID, Type: "table_cell"}}}
	ref := &Span{Type: "reference", Text: new("1"), Label: new("dfn:a"), Target: new("target-1")}
	v.validateMathReferences(&Node{Content: []*Span{ref}})
	textBox := &Span{Type: "reference", Text: new("x"), Label: new("cell:x"), Target: new(cellID), Extra: map[string]any{"mtext": "where x"}}
	v.validateMathReferences(&Node{Content: []*Span{textBox}})
	expectPaperFailure(t, "Invalid formula reference content", func() {
		v.validateMathReferences(&Node{Content: []*Span{{Type: "text"}}})
	})
	expectPaperFailure(t, "Unknown or missing formula reference fields", func() {
		v.validateMathReferences(&Node{Content: []*Span{{Type: "reference", Text: new("1")}}})
	})
	expectPaperFailure(t, `key not found: "dfn:b"`, func() {
		v.validateMathReferences(&Node{Content: []*Span{{Type: "reference", Text: new("1"), Label: new("dfn:b"), Target: new("target-1")}}})
	})
	expectPaperFailure(t, "Reference target mismatch", func() {
		v.validateMathReferences(&Node{Content: []*Span{{Type: "reference", Text: new("1"), Label: new("dfn:a"), Target: new("other")}}})
	})
	expectPaperFailure(t, "Unknown or missing formula reference fields", func() {
		v.validateMathReferences(&Node{Content: []*Span{{Type: "reference", Text: new("x"), Label: new("dfn:a"), Target: new(cellID),
			Extra: map[string]any{"mtext": "no such letter"}}}})
	})
}

func TestValidateContinuationNeedsTheSameKind(t *testing.T) {
	v := &validation{nodes: map[string]*Node{"p1": {ID: "p1", Type: "proof"}, "t1": {ID: "t1", Type: "theorem"}}}
	v.validateContinuation("proof", "p1")
	expectPaperFailure(t, "Only a proof or theorem continues another node", func() { v.validateContinuation("paragraph", "p1") })
	expectPaperFailure(t, "A continued node continues no node of its type", func() { v.validateContinuation("proof", "t1") })
}

// A cell's blocks become owned nodes in span order: a list owns its items, an item its blocks.
func TestCellBlockNodesKeepRangesAndNesting(t *testing.T) {
	b := testBuilder(nil)
	blocks := []*cellBlockIn{
		{kind: "paragraph", span: []any{int64(0), int64(1)}},
		{kind: "list", span: []any{int64(1), int64(4)}, list: new("ordered_list"), children: []*cellBlockIn{
			{kind: "item", span: []any{int64(1), int64(4)}, children: []*cellBlockIn{
				{kind: "paragraph", span: []any{int64(2), int64(3)}},
			}},
		}},
	}
	ids := b.cellBlockNodes([]any{"g1", "c1"}, blocks, "")
	paragraph, list := b.nodes[ids[0]], b.nodes[ids[1]]
	if len(ids) != 2 || paragraph.Type != "cell_paragraph" || list.Type != "cell_list" || len(list.Children) != 1 {
		t.Fatalf("cell blocks = %v", ids)
	}
	item := b.nodes[list.Children[0]]
	if item.Type != "cell_item" || len(item.Children) != 1 || b.nodes[item.Children[0]].Type != "cell_paragraph" {
		t.Fatalf("list item = %+v", item)
	}
	if len(paragraph.Range) != 2 || paragraph.Range[0] != 0 || paragraph.Range[1] != 1 || textOf(list.List) != "ordered_list" {
		t.Fatalf("ranges = %v %v", paragraph.Range, list.List)
	}
	node := &Node{}
	if blockRange(node, []any{int64(0), "one"}) != nil || node.Extra["range"] == nil ||
		blockRange(&Node{}, "bare") != nil {
		t.Fatalf("ill-typed range kept as %v", node.Extra)
	}
}

func cellNode(id, kind string, low, high int64, children ...string) *Node {
	return &Node{ID: id, Type: kind, Range: []int64{low, high}, Children: children}
}

// A cell's block ranges must lie inside the cell, in order, and each kind must hold its own kind.
func TestCellBlockRangesCheckOwnershipAndKind(t *testing.T) {
	spans := []*Span{{Type: "text"}, {Type: "table_grid"}, {Type: "text"}, {Type: "text"}, {Type: "text"}}
	nodeMap := func() map[string]*Node {
		return map[string]*Node{
			"p":  cellNode("p", "cell_paragraph", 0, 1),
			"t":  cellNode("t", "cell_table", 1, 2),
			"l":  cellNode("l", "cell_list", 2, 5, "i"),
			"i":  cellNode("i", "cell_item", 2, 4, "ip"),
			"ip": cellNode("ip", "cell_paragraph", 2, 3),
		}
	}
	nodes := nodeMap()
	nodes["l"].List = new("ordered_list")
	(&validation{nodes: nodes}).validateBlockRanges([]string{"p", "t", "l"}, 0, 5, spans, false)
	expectPaperFailure(t, "A cell's blocks are empty", func() {
		(&validation{nodes: nodeMap()}).validateBlockRanges(nil, 0, 1, spans, false)
	})
	for name, want := range map[string]string{
		"wrong kind":      "A cell holds a block of the wrong kind",
		"owns children":   "A cell paragraph or table owns children",
		"table spans two": "A cell table covers one table",
		"table not grid":  "A cell table covers one table",
		"list without":    "A cell list has no kind",
		"outside":         "A cell block lies outside its owner or overlaps the one before",
		"overlap":         "A cell block lies outside its owner or overlaps the one before",
		"no range":        "A cell block has no range",
		"item at top":     "A cell holds a block of the wrong kind",
	} {
		t.Run(name, func(t *testing.T) {
			fresh := nodeMap()
			fresh["l"].List = new("ordered_list")
			fresh["pt"] = cellNode("pt", "cell_paragraph", 5, 6, "p")
			fresh["tt"] = cellNode("tt", "cell_table", 5, 7)
			fresh["t2"] = cellNode("t2", "cell_table", 1, 2)
			fresh["l2"] = cellNode("l2", "cell_list", 2, 5)
			fresh["o"] = cellNode("o", "cell_paragraph", 6, 9)
			fresh["o2"] = cellNode("o2", "cell_paragraph", 0, 1)
			fresh["n"] = &Node{ID: "n", Type: "cell_paragraph"}
			children := map[string][]string{
				"wrong kind":      {"p", "i"},
				"owns children":   {"pt"},
				"table spans two": {"tt"},
				"table not grid":  {"t2"},
				"list without":    {"l2"},
				"outside":         {"o"},
				"overlap":         {"o2", "p"},
				"no range":        {"n"},
				"item at top":     {"i"},
			}[name]
			spanSet := []*Span{{Type: "text"}, {Type: "text"}, {Type: "text"}, {Type: "text"}, {Type: "text"}, {Type: "text"}, {Type: "text"}}
			expectPaperFailure(t, want, func() {
				(&validation{nodes: fresh}).validateBlockRanges(children, 0, 7, spanSet, name == "wrong kind")
			})
		})
	}
	if start, end := cellRange(cellNode("p", "cell_paragraph", 0, 1)); start != 0 || end != 1 {
		t.Fatalf("cellRange = %d,%d", start, end)
	}
	expectPaperFailure(t, "A cell block has no range", func() {
		cellRange(&Node{ID: "x", Type: "cell_paragraph"})
	})
}
