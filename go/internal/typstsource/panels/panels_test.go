package panels

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// Subfigure panels (papers4/1035, papers3/0557): Typst sets an image as a block
// of its own, so panels written inline stacked one image per line. They are
// written in a grid at the widths the model records, subcaptions kept.

func panelText(value string) *paperdoc.Span {
	return &paperdoc.Span{Type: "text", Text: &value}
}

func panelImage(asset string, widthSP int64) *paperdoc.Span {
	return &paperdoc.Span{Type: "image", Asset: &asset, WidthSP: &widthSP}
}

func panelPara(id string, spans ...*paperdoc.Span) *paperdoc.Node {
	return &paperdoc.Node{ID: id, Type: "paragraph", Content: spans}
}

// seededImages is an exporter whose image files are already written, so image()
// names them without an asset store (the materialisation is not under test).
func seededImages(spans ...*paperdoc.Span) *exporter {
	e := &exporter{ctx: core.New(core.DocFacts{}, nil), writtenImages: map[string]string{}}
	for _, span := range spans {
		key, err := canonjson.Marshal([]any{*span.Asset, span.Placement})
		if err != nil {
			panic(err)
		}
		e.writtenImages[string(key)] = "figs/" + *span.Asset + ".svg"
	}
	return e
}

// A row paragraph (papers4/1035 Fig. 1): images with their "(a)" subcaptions in
// one paragraph is one grid row at the recorded widths (52.72pt here).
func TestSubfigureRowParagraphIsOneGridRow(t *testing.T) {
	width := int64(3468276)
	row := panelPara("row",
		panelText(" "), panelImage("a", width), panelText(" (a)"),
		panelImage("b", width), panelText(" "), panelText("(b)"),
		panelImage("c", width), panelText(" (c)"))
	e := &exporter{ctx: core.New(core.DocFacts{}, nil)}
	rows, consumed, ok := e.panelRows([]*paperdoc.Node{row}, 0, "")
	if !ok || consumed != 1 || len(rows) != 1 || len(rows[0]) != 3 {
		t.Fatalf("rows = %v, consumed %d, ok %v", rows, consumed, ok)
	}
	for _, panel := range rows[0] {
		if panel.width != 52.72 {
			t.Errorf("panel width = %v, want the recorded 52.72pt", panel.width)
		}
	}
	images := []*paperdoc.Span{}
	for _, span := range row.Content {
		if span.Type == "image" {
			images = append(images, span)
		}
	}
	e.writtenImages = seededImages(images...).writtenImages
	grid := e.panelGrid(rows[0])
	for _, want := range []string{
		"#grid(columns: (52.72pt, 52.72pt, 52.72pt,), column-gutter: 6pt,",
		"(a)", "(b)", "(c)",
	} {
		if !strings.Contains(grid, want) {
			t.Errorf("grid missing %q:\n%s", want, grid)
		}
	}
}

// A row paragraph panel with an inline text subcaption sets it under the image, not inline beside it.
func TestMiniInlineSubcaptionSitsUnderImage(t *testing.T) {
	width := int64(3468276) // 52.72pt recorded
	imgA := panelImage("a", width)
	imgB := panelImage("b", width)
	e := seededImages(imgA, imgB)
	e.page = pagesetup.PageSetup{Width: 530, Height: 792, Left: 49, Right: 49, Columns: 1}
	ctx := e.panelCtx()
	env := e.env
	node := panelPara("row")
	panel := &miniPanel{node: node, image: imgA, inlineSpans: []*paperdoc.Span{imgA, panelText(" (a) capt")}, width: 52.72}
	if body, want := miniPanelBody(ctx, env, panel, 52.72), "figs/a.svg width: 52.72pt\n(a) capt"; body != want {
		t.Errorf("body = %q, want %q", body, want)
	}
	// Whitespace after the image is no subcaption: the image stays inline as before.
	bare := &miniPanel{node: node, image: imgB, inlineSpans: []*paperdoc.Span{imgB, panelText(" ")}, width: 52.72}
	if body, want := miniPanelBody(ctx, env, bare, 52.72), "figs/b.svg width: 52.72pt"; body != want {
		t.Errorf("bare body = %q, want %q", body, want)
	}
}

// In a two-column setup a column float's panels pack into the column width, not the
// text width (four 107.51pt panels are two rows of two in a 251pt IEEE column, one
// row of four only in a wide float spanning both columns).
func TestLonePanelsPackIntoTheColumn(t *testing.T) {
	width := int64(7071904)
	parts := []*paperdoc.Node{}
	for index := range 4 {
		parts = append(parts,
			panelPara(string(rune('a'+index)), panelImage("img", width)),
			panelPara("cap", panelText("(a) caption")))
	}
	page := pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Columns: 2, Gutter: 12}
	nodes := map[string]*paperdoc.Node{"float1": {ID: "float1", Type: "figure_float"}}
	parents := map[string]string{}
	for _, part := range parts {
		nodes[part.ID] = part
		parents[part.ID] = "float1"
	}
	e := &exporter{ctx: core.New(core.DocFacts{Nodes: nodes}, nil), parents: parents, page: page}
	rows, _, ok := e.panelRows(parts, 0, "")
	if !ok || len(rows) != 2 || len(rows[0]) != 2 || len(rows[1]) != 2 {
		t.Fatalf("column rows = %d, ok %v; want two rows of two", len(rows), ok)
	}
	// A wide float's panels (its image recorded wider than a column) pack to the text width.
	wide := int64(516 * 65536)
	nodes["float1"].Children = []string{"wide1"}
	nodes["wide1"] = &paperdoc.Node{ID: "wide1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image", WidthSP: &wide}}}
	parents[parts[0].ID] = "float1"
	rows, _, ok = e.panelRows(parts, 0, "")
	if !ok || len(rows) != 1 {
		t.Fatalf("wide float rows = %d, ok %v; want one row at the text width", len(rows), ok)
	}
}

// Lone image paragraphs with a subcaption paragraph after each (papers3/0557's
// 2x2 subfigures, 107.51pt each): consecutive panels pack into a row of the
// text width instead of stacking.
func TestLoneSubfigurePanelsPackIntoARow(t *testing.T) {
	width := int64(7071904)
	parts := []*paperdoc.Node{}
	for index, caption := range []string{"(a) Free-flow: 18", "(b) Free-flow: 17", "(c) Free-flow: 27", "(d) Free-flow: 67"} {
		parts = append(parts,
			panelPara(string(rune('a'+index)), panelImage("img", width)),
			panelPara("cap", panelText(caption)))
	}
	rows, consumed, ok := (&exporter{ctx: core.New(core.DocFacts{}, nil)}).panelRows(parts, 0, "")
	if !ok || consumed != 8 || len(rows) != 1 || len(rows[0]) != 4 {
		t.Fatalf("rows = %v, consumed %d, ok %v", rows, consumed, ok)
	}
	for _, panel := range rows[0] {
		if panel.caption == nil {
			t.Errorf("panel lost its subcaption paragraph")
		}
		if panel.width != 107.51 {
			t.Errorf("panel width = %v, want the recorded 107.51pt", panel.width)
		}
	}
}

// M18 (papers5/1529): stacked or side-by-side lone-image panels whose subcaptions share the
// image paragraph (inline text/math after the image) keep their inline subcaptions and anchors
// instead of emitting the image alone.
func TestMiniLonePanelKeepsInlineSubcaptionAndAnchors(t *testing.T) {
	width := int64(250 * 65536) // 250pt; two stack at 432pt text width
	imgA := panelImage("a", width)
	imgB := panelImage("b", width)
	pA := panelPara("pa", imgA, panelText("(a) Empirical probability of observing "), panelText("z=1 here."))
	pB := panelPara("pb", panelText(" "), imgB, panelText("(b) Average number of bytes used."))
	plainA := panelImage("c", width)
	plainB := panelImage("d", width)
	pPlainA := panelPara("pca", panelText(" "), plainA)
	pPlainB := panelPara("pcb", plainB, panelText(" "))

	e := seededImages(imgA, imgB, plainA, plainB)
	e.page = pagesetup.PageSetup{Width: 530, Height: 792, Left: 49, Right: 49, Columns: 1}
	ctx := e.panelCtx()
	blocks, consumed, ok := MiniPanelBlocks(ctx, e.env, e.facts(), []*paperdoc.Node{pA, pB}, 0, "")
	if !ok || consumed != 2 || len(blocks) != 2 {
		t.Fatalf("blocks = %d, consumed = %d, ok = %v", len(blocks), consumed, ok)
	}
	for index, want := range []string{"(a) Empirical probability of observing z=1 here.", "(b) Average number of bytes used."} {
		if !strings.Contains(blocks[index], want) {
			t.Errorf("row %d missing inline subcaption %q:\n%s", index, want, blocks[index])
		}
	}
	plainBlocks, plainConsumed, plainOK := MiniPanelBlocks(ctx, e.env, e.facts(), []*paperdoc.Node{pPlainA, pPlainB}, 0, "")
	if !plainOK || plainConsumed != 2 || len(plainBlocks) != 2 {
		t.Fatalf("plain blocks = %d, consumed = %d, ok = %v", len(plainBlocks), plainConsumed, plainOK)
	}
	if strings.Contains(plainBlocks[0], "\n") || strings.Contains(plainBlocks[1], "\n") {
		t.Errorf("plain lone-image panels must stay unchanged:\n%v", plainBlocks)
	}
	panel, _, ok := miniLonePanel(ctx, e.env, e.facts(), []*paperdoc.Node{pA}, 0, "")
	if !ok || !panel.anchors || !panel.hasSubcap() {
		t.Errorf("expected anchors=true and hasSubcap=true for inline-subcaption lone panel, got %+v", panel)
	}
}

// The small colour samples after a picture, each with its name behind it, are the picture's legend, not panels
// (papers6/1078). Pictures higher than the names' letters, or a single small one, are no legend.
func TestLegendUnderAPicture(t *testing.T) {
	const pt = 65782
	picture := func(size int64) *paperdoc.Span {
		width, height := size*pt, size*pt
		return &paperdoc.Span{Type: "image", WidthSP: &width, HeightSP: &height}
	}
	name := func(text string) *paperdoc.Span {
		size := int64(10 * pt)
		return &paperdoc.Span{Type: "text", Text: &text, Style: &paperdoc.Style{SizeSP: &size}}
	}
	broken := name(" ")
	broken.LineBreak = true
	row := []*paperdoc.Span{picture(200), picture(7), broken, name(" One"), picture(7), name(" Two")}
	if panels := rowPanels(core.New(core.DocFacts{}, nil), panelPara("p", row...)); len(panels) != 1 || len(panels[0].spans) != 5 {
		t.Errorf("a picture and its legend: %d panels, want one of all spans but the line break", len(panels))
	}
	for name, test := range map[string]struct {
		spans []*paperdoc.Span
		want  int
	}{
		"legend":           {row, 1},
		"high pictures":    {[]*paperdoc.Span{picture(200), picture(20), name("One"), picture(20), name("Two")}, 5},
		"one key":          {[]*paperdoc.Span{picture(200), picture(7), name("One")}, 3},
		"a key unnamed":    {[]*paperdoc.Span{picture(200), picture(7), name("One"), picture(7)}, 4},
		"nothing but keys": {row[1:], 0},
	} {
		if got := legendStart(test.spans); got != test.want {
			t.Errorf("%s: the legend starts at %d, want %d", name, got, test.want)
		}
	}
}
