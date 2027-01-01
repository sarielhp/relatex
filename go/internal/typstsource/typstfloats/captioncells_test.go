package typstfloats

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// The captions of a float all stand after their figures or all before them, and each takes the parts between.
func TestCaptionCells(t *testing.T) {
	width, height := int64(100*65782), int64(50*65782)
	picture := &paperdoc.Node{ID: "p", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image", WidthSP: &width, HeightSP: &height}}}
	caption := &paperdoc.Node{ID: "c", Type: "float_caption", Children: []string{"t"}}
	ctx := core.New(core.DocFacts{Nodes: map[string]*paperdoc.Node{"p": picture, "c": caption}}, nil)
	for name, trial := range map[string]struct {
		parts []*paperdoc.Node
		cells int
		above bool
	}{
		"captions below":     {[]*paperdoc.Node{picture, caption, picture, picture, caption}, 2, false},
		"captions above":     {[]*paperdoc.Node{caption, picture, caption, picture}, 2, true},
		"a picture left":     {[]*paperdoc.Node{picture, caption, picture}, 0, false},
		"one caption":        {[]*paperdoc.Node{picture, caption}, 1, false},
		"an empty caption":   {[]*paperdoc.Node{picture, {ID: "e", Type: "float_caption"}, picture, caption}, 0, false},
		"no caption, a part": {[]*paperdoc.Node{picture}, 0, false},
	} {
		cells := captionCells(ctx, trial.parts)
		if len(cells) != trial.cells {
			t.Errorf("%s: %d cells, want %d", name, len(cells), trial.cells)
			continue
		}
		for _, cell := range cells {
			if cell.caption != caption || cell.above != trial.above || int(cell.widest) != 100 {
				t.Errorf("%s: cell %+v", name, cell)
			}
		}
	}
}

// The figures of a row share the float's width where LaTeX left the space between them, and a drawing LaTeX set over
// both stands over the row; one over the first figure alone stays with it.
func TestCellWidthsAndWhatStandsOver(t *testing.T) {
	width := int64(100 * 65782)
	picture := func(id string) *paperdoc.Node {
		span := id + "-image"
		return &paperdoc.Node{ID: id, Type: "paragraph", Content: []*paperdoc.Span{{Type: "image", ID: &span, WidthSP: &width}}}
	}
	nodes := map[string]*paperdoc.Node{
		"legend": picture("legend"), "one": picture("one"), "two": picture("two"),
		"c1": {ID: "c1", Type: "float_caption", Children: []string{"t1"}}, "t1": {ID: "t1", Type: "paragraph"},
		"c2": {ID: "c2", Type: "float_caption", Children: []string{"t2"}}, "t2": {ID: "t2", Type: "paragraph"},
	}
	for name, trial := range map[string]struct {
		legend [4]float64
		over   int
	}{
		"over both":      {[4]float64{150, 0, 400, 10}, 1},
		"over the first": {[4]float64{60, 0, 240, 10}, 0},
	} {
		ctx := core.New(core.DocFacts{Nodes: nodes}, nil)
		ctx.Page.Printed = pagesetup.NewPrintedPages(map[string][]int{}).
			WithGlyphs(map[string][]pagesetup.Glyph{"t1": {{Page: 1, X: 60}, {Page: 1, X: 240}}, "t2": {{Page: 1, X: 360}, {Page: 1, X: 440}}}).
			WithPictures(map[string]pagesetup.Picture{"legend-image": {Page: 1, Box: trial.legend}})
		cells := captionCells(ctx, []*paperdoc.Node{nodes["legend"], nodes["one"], nodes["c1"], nodes["two"], nodes["c2"]})
		if over := takeOver(ctx, cells); len(over) != trial.over || len(cells[0].parts) != 2-trial.over {
			t.Errorf("%s: %d parts over the row, %d left", name, len(over), len(cells[0].parts))
		}
		// Printed from 60 to 240 and 360 to 440 in a float 420 wide: 20 at each side, the cut at 300.
		if widths := cellWidths(ctx, cells, 420); int(widths[0]) != 260 || int(widths[1]) != 160 {
			t.Errorf("%s: widths %v, want 260 and 160", name, widths)
		}
	}
}
