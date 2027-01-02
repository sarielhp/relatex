package paperdoc

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/areas"
)

func listNodes(b *builder, nodes ...*Node) {
	b.nodes = map[string]*Node{}
	for _, node := range nodes {
		b.nodes[node.ID] = node
		b.order = append(b.order, node.ID)
	}
}

func childrenAre(t *testing.T, b *builder, id string, want ...string) {
	t.Helper()
	if got := b.nodes[id].Children; !slices.Equal(got, want) {
		t.Errorf("%s has %v, want %v", id, got, want)
	}
}

// A list none of whose items TeX recorded is taken apart where it stands, also inside another such list.
func TestListWithoutItemsIsTakenApart(t *testing.T) {
	b := degradeBuilder(t)
	listNodes(b, &Node{ID: "root", Type: "document", Children: []string{"p1", "outer", "p2"}},
		&Node{ID: "outer", Type: "ordered_list", Children: []string{"inner", "claim", "deep"}},
		&Node{ID: "inner", Type: "unordered_list", Children: []string{"i1"}}, &Node{ID: "i1", Type: "list_item"},
		&Node{ID: "claim", Type: "theorem"}, &Node{ID: "deep", Type: "ordered_list", Children: []string{"proof"}},
		&Node{ID: "proof", Type: "proof"}, &Node{ID: "later", Type: "ordered_list", Continues: new("outer")})
	b.settleStrayListChildren()
	childrenAre(t, b, "root", "p1", "inner", "claim", "proof", "p2")
	childrenAre(t, b, "inner", "i1")
	if b.nodes["outer"] != nil || b.nodes["deep"] != nil || b.nodes["later"].Continues != nil {
		t.Error("a list taken apart is still named")
	}
	if lines := strings.Join(b.diagnostics.Lines("whatever"), "\n"); !strings.Contains(lines, "structure.list_items_unrecorded") {
		t.Errorf("no word of it: %s", lines)
	}
}

// In a list with items, material outside them belongs to the item before it, or before the list.
func TestStrayChildrenJoinTheirItems(t *testing.T) {
	b := degradeBuilder(t)
	listNodes(b, &Node{ID: "root", Type: "document", Children: []string{"list"}},
		&Node{ID: "list", Type: "ordered_list", Children: []string{"claim", "i1", "inner", "i2"}},
		&Node{ID: "claim", Type: "theorem"}, &Node{ID: "i1", Type: "list_item", Children: []string{"p1"}},
		&Node{ID: "inner", Type: "unordered_list", Children: []string{"i3"}}, &Node{ID: "i2", Type: "list_item", Children: []string{"p2"}},
		&Node{ID: "i3", Type: "list_item"})
	b.settleStrayListChildren()
	childrenAre(t, b, "root", "claim", "list")
	childrenAre(t, b, "list", "i1", "i2")
	childrenAre(t, b, "i1", "p1", "inner")
	childrenAre(t, b, "i2", "p2")
	childrenAre(t, b, "inner", "i3")
}

// A list of items only, and an empty one, are left alone without a word.
func TestListOfItemsStays(t *testing.T) {
	b := degradeBuilder(t)
	listNodes(b, &Node{ID: "root", Type: "document", Children: []string{"list", "empty"}}, &Node{ID: "empty", Type: "ordered_list"},
		&Node{ID: "list", Type: "ordered_list", Children: []string{"i1"}}, &Node{ID: "i1", Type: "list_item"})
	b.settleStrayListChildren()
	childrenAre(t, b, "root", "list", "empty")
	childrenAre(t, b, "list", "i1")
	if len(b.diagnostics.Entries()) != 0 {
		t.Error("a diagnostic for nothing")
	}
}

// A list with a child the document lacks is left to the validation, which names the child.
func TestListWithUnknownChildIsLeft(t *testing.T) {
	b := degradeBuilder(t)
	listNodes(b, &Node{ID: "root", Type: "document", Children: []string{"list"}},
		&Node{ID: "list", Type: "ordered_list", Children: []string{"nowhere", "claim"}}, &Node{ID: "claim", Type: "theorem"})
	b.settleStrayListChildren()
	childrenAre(t, b, "list", "nowhere", "claim")
}

type figureMembers struct {
	areas.NoFloats
	members []int64
}

func (f figureMembers) Members(int64) []int64 { return f.members }

// A figure finds its members by the structure TeX recorded, so a list in it is taken apart only afterwards.
func TestListWithoutItemsInAFigure(t *testing.T) {
	paragraph := func(id string, entity int64) *blockIn {
		return &blockIn{id: id, kind: "paragraph", entity: entity, content: []*spanIn{{kind: "text", text: new(id)}}}
	}
	block := func(id string) structureItemIn { return structureItemIn{block: new(id)} }
	in := exampleBuildInput(t)
	in.Reading.structure.nodes = []*structureNodeIn{
		{id: 0, role: "document", content: []structureItemIn{block("before"), block("body"), {structure: 10}, block("Figure 1: cap"), block("after")}},
		{id: 10, role: "ordered_list", content: []structureItemIn{{structure: 11}}},
		{id: 11, role: "unordered_list", content: []structureItemIn{{structure: 12}}},
		{id: 12, role: "list_item", content: []structureItemIn{block("small")}},
	}
	in.Reading.blocks = []*blockIn{paragraph("before", 1), paragraph("body", 50), paragraph("small", 12), paragraph("Figure 1: cap", 51), paragraph("after", 1)}
	in.FloatFrames = []FloatFrameIn{{Entity: 50, Seq: 1, Source: "latex-float-environment-hooks", Category: "figure", Parent: int64(0)}}
	in.Captions = []CaptionIn{{Entity: 51, Float: 50, Seq: 2, Source: "latex-native-caption-hooks-1", Numbered: true, Parent: int64(0)}}
	in.Floats = figureMembers{members: []int64{10}}
	document, err := BuildTyped(in)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, node := range document.Nodes {
		kinds[node.Type]++
	}
	if kinds["figure_float"] != 1 || kinds["float_caption"] != 1 || kinds["unordered_list"] != 1 || kinds["ordered_list"] != 0 {
		t.Errorf("the figure's parts are %v", kinds)
	}
}
