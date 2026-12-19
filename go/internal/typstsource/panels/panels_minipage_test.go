package panels

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// Minipage/subfigure panels as the model records them (papers5/1553,
// papers6/0360 Fig. 1, papers/1174 Figs. 3-4, papers/0097): widths and
// texts below are the stored document's (sp values as recorded).

// A row paragraph followed by the subcaption paragraph holding both
// panels' subcaptions (papers5/1553 Fig. 2, the process minipages):
// each subcaption is split from the shared paragraph under its image.
func TestMinipageRowWithSubcaptionParagraph(t *testing.T) {
	width := int64(10223460) // 155.41pt recorded
	row := panelPara("row", panelImage("p1", width), panelText(" "), panelImage("p2", width))
	subs := panelPara("subs",
		panelText("(a)"), panelText(" Initial grid ridge points detection step, green circles are grid ridge points."),
		panelText(" "), panelText("(b)"), panelText(" The next set of points to check for ridges."))
	e := seededImages(row.Content[0], row.Content[2])
	blocks, consumed, ok := e.miniPanelBlocks([]*paperdoc.Node{row, subs}, 0, "cap")
	if !ok || consumed != 2 || len(blocks) != 1 {
		t.Fatalf("blocks = %v, consumed %d, ok %v", blocks, consumed, ok)
	}
	block := blocks[0]
	if !strings.Contains(block, "#grid(columns: (155.41pt, 155.41pt,), column-gutter: 6pt,") {
		t.Errorf("row not gridded at recorded widths:\n%s", block)
	}
	a, b := strings.Index(block, "(a)"), strings.Index(block, "(b)")
	p1, p2 := strings.Index(block, "p1.svg"), strings.Index(block, "p2.svg")
	if !(p1 >= 0 && p1 < a && a < p2 && p2 < b) {
		t.Errorf("subcaptions not under their panels (p1=%d a=%d p2=%d b=%d):\n%s", p1, a, p2, b, block)
	}
}

// A subcaption holding its own parentheticals (papers5/1553 Fig. 2's (c)):
// "(blue)" and "(black)" inside the (c) text are no subcaption markers;
// only the next label in sequence, (d), opens the second panel's segment.
func TestMinipageSubcaptionParentheticalsAreNoMarkers(t *testing.T) {
	width := int64(10223460)
	row := panelPara("row", panelImage("p3", width), panelText(" "), panelImage("p4", width))
	subs := panelPara("subs",
		panelText("(c)"), panelText(" New grid ridges (blue), new points to check (black) and previously checked points."),
		panelText(" "), panelText("(d)"), panelText(" The resulting LCS."))
	e := seededImages(row.Content[0], row.Content[2])
	blocks, consumed, ok := e.miniPanelBlocks([]*paperdoc.Node{row, subs}, 0, "cap")
	if !ok || consumed != 2 || len(blocks) != 1 {
		t.Fatalf("blocks = %v, consumed %d, ok %v", blocks, consumed, ok)
	}
	block := blocks[0]
	blue, d, p4 := strings.Index(block, "(blue)"), strings.Index(block, "(d)"), strings.Index(block, "p4.svg")
	if !(blue > 0 && p4 > blue && d > p4) {
		t.Errorf("parenthetical split the (c) subcaption (blue=%d p4=%d d=%d):\n%s", blue, p4, d, block)
	}
}

// A trailing "(a) (b)" after a row's last image (papers5/1553's dg2d
// minipages): the markers belong to the first and second panels, not
// both to the last.
func TestMinipageRowTrailingSubcaptionsRedistribute(t *testing.T) {
	width := int64(12524070) // 190.39pt recorded
	row := panelPara("row",
		panelImage("d1", width), panelText(" "), panelImage("d2", width),
		panelText(" (a)"), panelText(" "), panelText("(b)"))
	e := seededImages(row.Content[0], row.Content[2])
	blocks, consumed, ok := e.miniPanelBlocks([]*paperdoc.Node{row}, 0, "cap")
	if !ok || consumed != 1 || len(blocks) != 1 {
		t.Fatalf("blocks = %v, consumed %d, ok %v", blocks, consumed, ok)
	}
	block := blocks[0]
	a, b := strings.Index(block, "(a)"), strings.Index(block, "(b)")
	d1, d2 := strings.Index(block, "d1.svg"), strings.Index(block, "d2.svg")
	if !(d1 >= 0 && d1 < a && a < d2 && d2 < b) {
		t.Errorf("trailing subcaptions not redistributed (d1=%d a=%d d2=%d b=%d):\n%s", d1, a, d2, b, block)
	}
}

// Two lone 0.5\linewidth subfigures of a figure* (papers6/0360 Fig. 1,
// 260.79pt recorded each, the document's widest image 523pt): against the
// LaTeX text width they are one row, scaled to the Typst text width in
// the grid, instead of stacking one per line.
func TestMinipageLonePanelsOfWideFloatFormOneScaledRow(t *testing.T) {
	width := int64(17155054) // 260.79pt recorded
	parts := []*paperdoc.Node{
		panelPara("ia", panelImage("al", width)),
		panelPara("ca", panelText("(a)")),
		panelPara("ib", panelImage("qq", width)),
		panelPara("cb", panelText("(b)")),
	}
	e := seededImages(parts[0].Content[0], parts[2].Content[0])
	e.page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 44.5, Right: 44.5, Columns: 1}
	nodes := map[string]*paperdoc.Node{
		"wide": panelPara("wide", panelImage("full", 34310108)),
		"fig":  {ID: "fig", Type: "figure_float"},
	}
	for _, part := range parts {
		nodes[part.ID] = part
	}
	e.ctx = core.New(core.DocFacts{Nodes: nodes, Document: &paperdoc.Document{Nodes: nodes}}, nil)
	e.parents = map[string]string{}
	for _, part := range parts {
		e.parents[part.ID] = "fig"
	}
	blocks, consumed, ok := e.miniPanelBlocks(parts, 0, "cap")
	if !ok || consumed != 4 || len(blocks) != 1 {
		t.Fatalf("blocks = %v, consumed %d, ok %v", blocks, consumed, ok)
	}
	block := blocks[0]
	if strings.Count(block, "#grid") != 1 || !strings.Contains(block, "(a)") || !strings.Contains(block, "(b)") {
		t.Errorf("lone panels not one row with their subcaptions:\n%s", block)
	}
}

// One figure* float holding two captioned minipage columns (papers/1174
// Figs. 3-4): each column is its image over "(a) Intel" "(b) AMD" over its
// caption, the columns side by side; the first caption prints under its
// column instead of running into the subcaptions.
func TestMinipageMultiCaptionFloatColumns(t *testing.T) {
	imgA := panelImage("covA", 15913781) // 241.92pt recorded
	imgB := panelImage("covB", 16908361) // 257.04pt recorded
	capText := panelPara("cap3-text", panelText("Figure 3. Code coverage transition over 48 hours."))
	parts := []*paperdoc.Node{
		panelPara("ia", imgA),
		panelPara("sa1", panelText("(a)"), panelText(" Intel")),
		panelPara("sb1", panelText("(b)"), panelText(" AMD")),
		{ID: "cap3", Type: "float_caption", Children: []string{"cap3-text"}},
		panelPara("ib", imgB),
		panelPara("sa2", panelText("(a)"), panelText(" Intel")),
		panelPara("sb2", panelText("(b)"), panelText(" AMD")),
	}
	e := seededImages(imgA, imgB)
	e.ctx.Doc.Nodes = map[string]*paperdoc.Node{"cap3-text": capText}
	blocks, consumed, ok := e.miniPanelBlocks(parts, 0, "cap4")
	if !ok || consumed != len(parts) || len(blocks) != 1 {
		t.Fatalf("blocks = %v, consumed %d, ok %v", blocks, consumed, ok)
	}
	block := blocks[0]
	if !strings.Contains(block, "Figure 3. Code coverage transition") {
		t.Errorf("interior caption lost or run in:\n%s", block)
	}
	if strings.Count(block, "(a)") < 2 || strings.Count(block, "(b)") < 2 {
		t.Errorf("subcaptions lost:\n%s", block)
	}
	if !(strings.Index(block, "covA.svg") < strings.Index(block, "Figure 3.") && strings.Index(block, "Figure 3.") < strings.Index(block, "covB.svg")) {
		t.Errorf("columns not side by side with caption under first:\n%s", block)
	}
}

// Two captioned pairs stacked in one float (papers/0097): each segment is
// as wide as the float, so the segments stack with the first caption
// under its image, whole.
func TestMinipageStackedCaptionSegments(t *testing.T) {
	width := int64(15500000) // ~236pt recorded
	capText := panelPara("cap1-text", panelText("Figure 1. First pair."))
	parts := []*paperdoc.Node{
		panelPara("ia", panelImage("a", width)),
		{ID: "cap1", Type: "float_caption", Children: []string{"cap1-text"}},
		panelPara("ib", panelImage("b", width)),
	}
	e := seededImages(parts[0].Content[0], parts[2].Content[0])
	e.ctx.Doc.Nodes = map[string]*paperdoc.Node{"cap1-text": capText}
	blocks, consumed, ok := e.miniPanelBlocks(parts, 0, "cap2")
	if !ok || consumed != 3 || len(blocks) != 3 {
		t.Fatalf("blocks = %v, consumed %d, ok %v", blocks, consumed, ok)
	}
	if !strings.Contains(strings.Join(blocks, "\n"), "Figure 1. First pair.") {
		t.Errorf("interior caption lost:\n%v", blocks)
	}
}

// A float paragraph opening with a parenthetical ("(blue) points ...") is
// caption text, not a subcaption: only a letter, number or roman label opens one.
func TestMinipageSubcapParagraphNeedsSequenceLabel(t *testing.T) {
	e := seededImages()
	cases := map[string]bool{
		"(a) Initial grid":    true,
		"(A) Initial grid":    true,
		"(i) First":           true,
		"(1) First":           true,
		"(blue) points shown": false,
		"(b) next label":      true,
		"(ii) next label":     true,
		"(see above) caption": false,
	}
	for text, want := range cases {
		if got := e.miniSubcapPara(panelPara("p", panelText(text))); got != want {
			t.Errorf("miniSubcapPara(%q) = %v, want %v", text, got, want)
		}
	}
}

// Scaled multi-panel minipage rows keep their inner gutter unscaled, so they are fitted with
// fitWidths into their segment column instead of overflowing it.
func TestMiniGroupBlocksScaledFitsInnerGutters(t *testing.T) {
	imgA := panelImage("a", 6553600)
	imgB := panelImage("b", 6553600)
	e := seededImages(imgA, imgB)
	node := panelPara("row")
	group := &miniGroup{rows: [][]*miniPanel{{
		{node: node, image: imgA, width: 100},
		{node: node, image: imgB, width: 100},
	}}}
	blocks := miniGroupBlocksScaled(e.panelCtx(), e.env, group, 0.8, 165)
	if len(blocks) != 1 {
		t.Fatalf("blocks = %d, want one", len(blocks))
	}
	if !strings.Contains(blocks[0], "columns: (79.5pt, 79.5pt,)") {
		t.Errorf("inner row not fitted with its gutter into 165pt:\n%s", blocks[0])
	}
	blocks = miniGroupBlocksScaled(e.panelCtx(), e.env, group, 0.8, 200)
	if !strings.Contains(blocks[0], "columns: (80pt, 80pt,)") {
		t.Errorf("fitting inner row changed its scaled widths:\n%s", blocks[0])
	}
}

// miniSegmentGrid passes each segment's column width to miniGroupBlocksScaled, so inner rows fit
// their columns after the outer fit and their unscaled gutters.
func TestMiniSegmentGridInnerRowsFitColumns(t *testing.T) {
	imgA := panelImage("a", 6553600)
	imgB := panelImage("b", 6553600)
	imgC := panelImage("c", 6553600)
	imgD := panelImage("d", 6553600)
	e := seededImages(imgA, imgB, imgC, imgD)
	e.page = pagesetup.PageSetup{Width: 550, Height: 792, Left: 75, Right: 75, Columns: 1}
	node := panelPara("row")
	g1 := &miniGroup{rows: [][]*miniPanel{{{node: node, image: imgA, width: 100}, {node: node, image: imgB, width: 100}}}}
	g2 := &miniGroup{rows: [][]*miniPanel{{{node: node, image: imgC, width: 100}, {node: node, image: imgD, width: 100}}}}
	block := miniSegmentGrid(e.panelCtx(), e.env, []*miniSegment{{group: g1}, {group: g2}})
	if !strings.Contains(block, "columns: (197pt, 197pt,)") {
		t.Fatalf("outer segment columns not at 197pt:\n%s", block)
	}
	scale := 197.0 / miniGroupWidth(g1)
	scaled := strtext.RubyRound(100 * scale)
	fitted := fitWidths([]float64{scaled, scaled}, 197)
	want := "columns: (" + strtext.FormatPoints(fitted[0]) + ", " + strtext.FormatPoints(fitted[1]) + ",)"
	if !strings.Contains(block, want) {
		t.Errorf("inner rows not fitted to the segment column (%s):\n%s", want, block)
	}
}

// A row of six image panels whose last paragraph ends in three "(a) (b) (c)" subcaptions (papers3/0643): the
// segments cannot name six panels, and the tail used to slice past them. The row stays as the model has it.
func TestMiniRedistributeTailWithFewerSegmentsThanPanels(t *testing.T) {
	width := int64(10223460)
	panels := make([]*miniPanel, 6)
	for index := range panels {
		image := panelImage("p", width)
		panels[index] = &miniPanel{image: image, inlineSpans: []*paperdoc.Span{image}}
	}
	last := panels[len(panels)-1]
	last.inlineSpans = append(last.inlineSpans, panelText("(a) one (b) two (c) three"))
	miniRedistributeTail(panels)
	if got := spansPlainText(last.inlineSpans); got != "(a) one (b) two (c) three" {
		t.Errorf("last panel text = %q, want it unchanged", got)
	}
	if len(panels[0].inlineSpans) != 1 {
		t.Errorf("first panel has %d spans, want its image alone", len(panels[0].inlineSpans))
	}
}
