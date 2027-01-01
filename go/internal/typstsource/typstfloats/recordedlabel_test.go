package typstfloats

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// A label that is a formula and no bullet (\item[$\star$]) has no bullet before it: it is the marker of its list.
func TestAFormulaLabelHasNoBullet(t *testing.T) {
	nodes := map[string]*paperdoc.Node{"m": listMathNode("m", "star", "<math><mo>⋆</mo></math>"),
		"a": {ID: "a", Type: "list_item", Children: []string{"p"}, ItemLabel: &paperdoc.ItemLabel{Spans: 1}},
		"p": listParagraph("p", listSpanMath("m"), listSpanText("s", " One."))}
	if got := listOutput(t, nodes, "a"); got != "#list(marker: $⋆$, [One.])" {
		t.Error(got)
	}
}

// The label the document names (decision 214): a bullet is the list's own, a number numbers the list, any other label stays in the text
// without a bullet before it; an item without a label has no bullet, and no word of its text is taken for one.
func TestListsPrintTheRecordedLabels(t *testing.T) {
	end := func(characters int64) *paperdoc.ItemLabel { return &paperdoc.ItemLabel{Characters: characters} }
	for _, test := range []struct {
		kind   string
		texts  []string
		labels []*paperdoc.ItemLabel
		want   string
	}{
		{"unordered_list", []string{"• One.", "• Two."}, []*paperdoc.ItemLabel{end(1), end(1)}, "#list([One.], [Two.])"},
		{"unordered_list", []string{"• One.", "Own label Two."}, []*paperdoc.ItemLabel{end(1), end(9)}, "#list(marker: none, [• One.], [Own label Two.])"},
		{"unordered_list", []string{"• One.", "- 5 degrees"}, []*paperdoc.ItemLabel{end(1), nil}, "#list(marker: none, [• One.], [\\- 5 degrees])"},
		{"ordered_list", []string{"1. One.", "2. Two."}, []*paperdoc.ItemLabel{end(2), end(2)}, `#enum(numbering: "1.", start: 1, [One.], [Two.])`},
		{"ordered_list", []string{"Case I: One.", "I think"}, []*paperdoc.ItemLabel{end(7), nil}, "#list(marker: none, [Case I: One.], [I think])"},
		{"description_list", []string{"- v: One."}, []*paperdoc.ItemLabel{end(4)}, "#list(marker: none, [\\- v: One.])"},
	} {
		nodes := map[string]*paperdoc.Node{"l": {ID: "l", Type: test.kind}}
		for index, text := range test.texts {
			id := string(rune('a' + index))
			nodes["l"].Children = append(nodes["l"].Children, id)
			nodes[id] = &paperdoc.Node{ID: id, Type: "list_item", Children: []string{"p" + id}, ItemLabel: test.labels[index]}
			nodes["p"+id] = listParagraph("p"+id, listSpanText("s"+id, text))
		}
		ctx := core.New(core.DocFacts{Nodes: nodes}, listTestRenderer{})
		Install(ctx)
		if got := List(ctx, core.Env{}, nodes["l"]); got != test.want {
			t.Errorf("got %s\nwant %s", got, test.want)
		}
	}
}
