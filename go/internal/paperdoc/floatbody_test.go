package paperdoc

import (
	"testing"

	floatarea "github.com/sarielhp/relatex/internal/area/floats"
	"github.com/sarielhp/relatex/internal/printtree"
)

// A float whose body is not observed (a lost \includegraphics, display math in a table) keeps
// its caption instead of stopping the export.
func TestValidateFloatsAcceptsCaptionOnlyFloat(t *testing.T) {
	nodes := map[string]any{
		"f": map[string]any{"id": "f", "type": "figure_float", "children": []any{"c"}},
		"c": map[string]any{"id": "c", "type": "float_caption", "children": []any{}},
	}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("caption-only float rejected: %v", r)
		}
	}()
	validateFloats(typedNodes(nodes), []string{"f"})
}

// A theorem set in a float (an ntheorem "algorithm" theorem in a figure; book 0003) is a structure
// node with children and no content field: it is the float's body, not missing evidence.
func TestValidateFloatsAcceptsTheoremBody(t *testing.T) {
	nodes := map[string]any{
		"f": map[string]any{"id": "f", "type": "figure_float", "children": []any{"t", "c"}},
		"t": map[string]any{"id": "t", "type": "theorem", "children": []any{"p"}},
		"p": map[string]any{"id": "p", "type": "paragraph", "children": []any{},
			"content": []any{map[string]any{"type": "text", "text": "x"}}},
		"c": map[string]any{"id": "c", "type": "float_caption", "children": []any{}},
	}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("theorem float body rejected: %v", r)
		}
	}()
	validateFloats(typedNodes(nodes), []string{"f"})
}

// A display inside a float (a TikZ picture set in \[ \] in a subfigure; third cohort 817) is
// part of its body; a heading is not.
func TestValidateFloatsAcceptsDisplayInBody(t *testing.T) {
	nodes := func(kind string) map[string]any {
		return map[string]any{
			"f": map[string]any{"id": "f", "type": "figure_float", "children": []any{"d", "p", "c"}},
			"d": map[string]any{"id": "d", "type": kind, "children": []any{}, "content": []any{}},
			"p": map[string]any{"id": "p", "type": "paragraph", "children": []any{},
				"content": []any{map[string]any{"type": "text", "text": "x"}}},
			"c": map[string]any{"id": "c", "type": "float_caption", "children": []any{}},
		}
	}
	validateFloats(typedNodes(nodes("display_math")), []string{"f"})
	defer func() {
		if recover() == nil {
			t.Fatal("heading accepted in a float body")
		}
	}()
	validateFloats(typedNodes(nodes("heading")), []string{"f"})
}

// A float whose only body paragraph is empty (its picture dropped by the reading: slides 0019's
// plot) lost its body; it is not a float of another category, and the export goes on.
func TestValidateFloatsAcceptsEmptyParagraphBody(t *testing.T) {
	nodes := map[string]any{
		"f": map[string]any{"id": "f", "type": "figure_float", "children": []any{"p"}},
		"p": map[string]any{"id": "p", "type": "paragraph", "children": []any{}, "content": []any{}},
	}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("float with an empty body paragraph rejected: %v", r)
		}
	}()
	validateFloats(typedNodes(nodes), []string{"f"})
	if retained(NodeFromMap(nodes["p"].(map[string]any))) {
		t.Fatal("an empty paragraph counted as a retained body")
	}
}

// A float whose body is only a display (an array or align set in a table) has its body: the
// display counts when it kept content, and an empty one does not.
func TestDisplayRetainedCountsOnlyDisplayWithContent(t *testing.T) {
	frame := FloatFrameIn{Entity: 1}
	build := func(content []*spanIn) *floats {
		return &floats{
			displays: []EquationContextIn{{Entity: 2}, {Entity: 3}},
			// The print tree: display 2 is set in float 1, display 3 in float 9.
			tree: floatarea.New([]printtree.Entity{
				{ID: 1, Type: "float", Class: printtree.ClassBox, Info: map[string]any{"context": int64(1)}},
				{ID: 9, Type: "float", Class: printtree.ClassBox, Info: map[string]any{"context": int64(9)}},
				{ID: 2, Type: "display", Class: printtree.ClassBox, Parent: 1, Info: map[string]any{"context": int64(2)}},
				{ID: 3, Type: "display", Class: printtree.ClassBox, Parent: 9, Info: map[string]any{"context": int64(3)}}}, nil),
			byEntity: map[int64][]*blockIn{
				2: {{kind: "display_math", content: content}},
				3: {{kind: "display_math", content: []*spanIn{{kind: "math"}}}},
			},
		}
	}
	if !build([]*spanIn{{kind: "math"}}).displayRetained(frame) {
		t.Fatal("display with content not counted as the body")
	}
	if build([]*spanIn{}).displayRetained(frame) {
		t.Fatal("empty display, or one of another float, counted as the body")
	}
}

func TestFloatNodeSemanticsStarredRoundTrip(t *testing.T) {
	kind, cat, starred, widthSP := "float", "figure", true, int64(30720000)
	node := &Node{
		ID: "f1", Type: "figure_float", Children: []string{},
		Provenance: Provenance{InspectionKey: "float_context:10", SourceHint: "unavailable"},
		Semantics:  &Semantics{Kind: &kind, Extra: map[string]any{"category": cat}, Starred: &starred, WidthSP: &widthSP},
	}
	round := NodeFromMap(node.Map())
	if round.Semantics == nil || round.Semantics.Starred == nil || !*round.Semantics.Starred {
		t.Fatalf("round-trip lost Semantics.Starred: %+v", round.Semantics)
	}
	if round.Semantics.WidthSP == nil || *round.Semantics.WidthSP != widthSP {
		t.Fatalf("round-trip lost Semantics.WidthSP: %+v", round.Semantics)
	}
}

func TestDecodeFloatRecordsAndProjectWidthSP(t *testing.T) {
	inspection := map[string]any{
		"typed_records": []any{
			map[string]any{"kind": "float", "type": "context", "entity": int64(7), "seq": int64(10), "parent": int64(0), "source": "latex-float-environment-hooks", "category": "figure"},
			map[string]any{"kind": "float", "type": "captions", "seq": int64(11), "float": int64(7), "calls": int64(1),
				"width_sp": int64(12288000), "height_sp": int64(6553600), "placement": "H"},
		},
	}
	frames, _, _ := decodeFloatRecords(inspection)
	if len(frames) != 1 || frames[0].WidthSP == nil || *frames[0].WidthSP != 12288000 ||
		frames[0].HeightSP == nil || *frames[0].HeightSP != 6553600 ||
		frames[0].Placement == nil || *frames[0].Placement != "H" {
		t.Fatalf("decodeFloatRecords frames = %+v, want WidthSP=12288000 HeightSP=6553600 Placement=H", frames)
	}
	b := &builder{
		hasInputSHA: true,
		inputSHA:    "sha",
		order:       []string{"root"},
		semantics:   map[string]*Semantics{},
	}
	blockID := b.uid("block", "b7")
	b.nodes = map[string]*Node{
		"root":  {ID: "root", Type: "document", Children: []string{blockID}},
		blockID: {ID: blockID, Type: "paragraph", Content: []*Span{{Type: "text"}}},
	}
	b.order = append(b.order, blockID)
	block := &blockIn{id: "b7", kind: "paragraph", entity: 7, content: []*spanIn{{kind: "text"}}}
	f := &floats{
		b:        b,
		blocks:   []*blockIn{block},
		byEntity: map[int64][]*blockIn{7: {block}},
		frames:   frames,
		tree:     floatarea.New(nil, nil),
	}
	f.project()
	floatID := b.uid("float", int64(7))
	sem := b.nodes[floatID].Semantics
	if sem == nil || sem.WidthSP == nil || *sem.WidthSP != 12288000 ||
		sem.HeightSP == nil || *sem.HeightSP != 6553600 ||
		sem.Placement == nil || *sem.Placement != "H" {
		t.Fatalf("projected float Semantics = %+v, want WidthSP=12288000 HeightSP=6553600 Placement=H", sem)
	}
	round := SemanticsFromMap(sem.Map())
	if round.HeightSP == nil || *round.HeightSP != 6553600 || round.Placement == nil || *round.Placement != "H" {
		t.Fatalf("round-trip float Semantics = %+v", round)
	}
}

func TestSemanticsForClonesStarredAndWidthSP(t *testing.T) {
	orig := &Semantics{Kind: new("float"), Starred: new(true), WidthSP: new(int64(33154007)),
		HeightSP: new(int64(6553600)), Placement: new("t")}
	b := &builder{semantics: map[string]*Semantics{"42": orig}}
	cloned := b.semanticsFor(42, "float")
	if cloned == nil || cloned.Starred == nil || !*cloned.Starred || cloned.WidthSP == nil || *cloned.WidthSP != 33154007 ||
		cloned.HeightSP == nil || *cloned.HeightSP != 6553600 || cloned.Placement == nil || *cloned.Placement != "t" {
		t.Fatalf("semanticsFor lost float fields: %+v", cloned)
	}
	*cloned.Starred = false
	*cloned.WidthSP = 1
	*cloned.HeightSP = 2
	*cloned.Placement = "b"
	if !*orig.Starred || *orig.WidthSP != 33154007 || *orig.HeightSP != 6553600 || *orig.Placement != "t" {
		t.Fatalf("mutating clone mutated original Semantics: %+v", orig)
	}
}
