package panels

import (
	"reflect"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// Two pictures of 150 points, too wide together for the text, stand beside one another where the caption under them
// leaves room for one row only.
func TestPrintedRows(t *testing.T) {
	height := int64(150 * 65781.76)
	picture := &paperdoc.Span{Type: "image", HeightSP: &height}
	row := &paperdoc.Node{ID: "row", Type: "paragraph", Content: []*paperdoc.Span{picture, picture}}
	above := &paperdoc.Node{ID: "float", Type: "figure_float", Children: []string{"row", "caption"}}
	nodes := map[string]*paperdoc.Node{
		"row": row, "float": above, "caption": {ID: "caption", Type: "float_caption", Children: []string{"words"}},
		"words": {ID: "words", Type: "paragraph"}, "text": {ID: "text", Type: "paragraph"},
	}
	parents := map[string]string{"row": "float", "caption": "float", "words": "caption"}
	facts := &Facts{ParentID: func(id string) (string, bool) { parent, ok := parents[id]; return parent, ok }}
	stacked, beside := [][]int{{0}, {1}}, [][]int{{0, 1}}
	for _, test := range []struct {
		name     string
		text     pagesetup.Glyph // the last line of text above
		foot     float64
		children []string
		rows     [][]int
		want     [][]int
	}{
		{"room for one row under the text", pagesetup.Glyph{Page: 1, X: 100, Y: 200}, 370, above.Children, stacked, beside},
		{"room for both", pagesetup.Glyph{Page: 1, X: 100, Y: 200}, 520, above.Children, stacked, stacked},
		{"at the head of the page", pagesetup.Glyph{Page: 2, X: 100, Y: 200}, 240, above.Children, stacked, beside},
		{"the text of another column", pagesetup.Glyph{Page: 1, X: 400, Y: 200}, 400, above.Children, stacked, stacked},
		{"the caption stands first", pagesetup.Glyph{Page: 1, X: 100, Y: 200}, 370, []string{"caption", "row"}, stacked, stacked},
		{"three rows", pagesetup.Glyph{Page: 1, X: 100, Y: 200}, 370, above.Children, [][]int{{0}, {1}, {2}}, [][]int{{0}, {1}, {2}}},
	} {
		above.Children = test.children
		ctx := core.New(core.DocFacts{Nodes: nodes}, nil)
		ctx.Page.Top = 70
		ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{"words": {1}}).WithTops(map[string]float64{"words": test.foot}).
			WithGlyphs(map[string][]pagesetup.Glyph{"text": {test.text}, "words": {{Page: 1, X: 80, Y: test.foot}, {Page: 1, X: 300, Y: test.foot}}})
		if got := printedRows(ctx, facts, row, []*paperdoc.Span{picture, picture}, test.rows); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: printedRows = %v, want %v", test.name, got, test.want)
		}
	}
}

// The formulas between pictures that hold a letter or a digit may be captions; arrows and dots are none.
func TestLettersInFormula(t *testing.T) {
	for formula, letters := range map[string]bool{
		`<math><mo stretchy="false">⇒</mo></math>`: false, `<math><mtext>.</mtext><mtext>.</mtext></math>`: false,
		`<math><mi>a</mi></math>`: true, `<math><mo>=</mo><mn>3</mn></math>`: true,
	} {
		if lettersInFormula.MatchString(formula) != letters {
			t.Errorf("%s: letters %v", formula, !letters)
		}
	}
}
