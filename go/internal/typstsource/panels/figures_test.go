package panels

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// Shrunken figures (audit 3): a paragraph holding several images is not
// always one LaTeX row. Stacked full-width panels (papers6/0741's five
// 486pt panels) and wrapped rows (papers6/1281's six 140.4pt subfloats,
// three to a line) were squeezed into one Typst row at a fraction of their
// printed width; a genuine LaTeX row a few percent overfull
// (papers4/1001's two 222.88pt panels) keeps its row.

func TestPanelRowChunksStackedPanelsStandAlone(t *testing.T) {
	widths := []float64{486, 486, 486, 486, 486}
	chunks := panelRowChunks(widths, 506)
	if len(chunks) != 5 {
		t.Fatalf("chunks = %v, want five single-panel rows", chunks)
	}
	for index, chunk := range chunks {
		if len(chunk) != 1 || chunk[0] != index {
			t.Errorf("chunk %d = %v, want panel %d alone", index, chunk, index)
		}
	}
}

func TestPanelRowChunksWrappedRowRepairsToLineLength(t *testing.T) {
	widths := []float64{140.4, 140.4, 140.4, 140.4, 140.4, 140.4}
	chunks := panelRowChunks(widths, 468)
	if len(chunks) != 2 || len(chunks[0]) != 3 || len(chunks[1]) != 3 {
		t.Fatalf("chunks = %v, want two rows of three", chunks)
	}
}

// panelRowChunks packs greedily against ref plus a tiny rounding slack, with no 1.25x ref cliff:
// four 0.30\textwidth panels split at ref (three then one), and an overfull pair splits too; a row
// whose recorded widths fit the reference stays whole.
func TestPanelRowChunksGreedyAgainstReference(t *testing.T) {
	chunks := panelRowChunks([]float64{139.76, 139.76, 139.76, 139.76}, 465.85)
	if len(chunks) != 2 || len(chunks[0]) != 3 || len(chunks[1]) != 1 {
		t.Fatalf("chunks = %v, want three then one", chunks)
	}
	chunks = panelRowChunks([]float64{222.88, 222.88}, 429.11)
	if len(chunks) != 2 || len(chunks[0]) != 1 || len(chunks[1]) != 1 {
		t.Fatalf("chunks = %v, want the overfull pair split", chunks)
	}
	chunks = panelRowChunks([]float64{210, 210}, 429.11)
	if len(chunks) != 1 || len(chunks[0]) != 2 {
		t.Fatalf("chunks = %v, want a fitting row kept", chunks)
	}
}

// Five 486pt panels in one paragraph (papers6/0741's stacked subfigures):
// each panel stands in a row of its own at the recorded width, not scaled
// to a fifth of it (92.72pt) in one row.
func TestStackedFullWidthPanelsKeepRecordedWidth(t *testing.T) {
	width := int64(31969935) // 486pt recorded
	rowSpans := []*paperdoc.Span{}
	images := []*paperdoc.Span{}
	for index := range 5 {
		span := panelImage(string(rune('a'+index)), width)
		images = append(images, span)
		rowSpans = append(rowSpans, span, panelText(" ("+string(rune('a'+index))+")"))
	}
	row := panelPara("row", rowSpans...)
	e := seededImages(images...)
	e.page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Columns: 1}
	blocks, consumed, ok := e.miniPanelBlocks([]*paperdoc.Node{row}, 0, "cap")
	if !ok || consumed != 1 {
		t.Fatalf("blocks ok=%v consumed=%d, want the panel run claimed", ok, consumed)
	}
	block := strings.Join(blocks, "\n")
	if strings.Count(block, "#grid") != 5 {
		t.Fatalf("stacked panels not five rows, grids=%d:\n%s", strings.Count(block, "#grid"), block)
	}
	if !strings.Contains(block, "width: 486.0pt") {
		t.Errorf("panels not at their recorded width:\n%s", block)
	}
	if strings.Contains(block, "92.72pt") {
		t.Errorf("panels shrunk to fit one row:\n%s", block)
	}
}

// Six 0.3\textwidth subfloats in one paragraph (papers6/1281): LaTeX wraps
// them three to a line, so the Typst rows are two rows of three at the
// recorded width, not one row of six at half width.
func TestWrappedSubfloatRowRepairsToTwoRows(t *testing.T) {
	width := int64(9230000) // ~140.29pt recorded
	spans := []*paperdoc.Span{}
	images := []*paperdoc.Span{}
	for index := range 6 {
		span := panelImage(string(rune('a'+index)), width)
		images = append(images, span)
		spans = append(spans, span, panelText(" "))
	}
	row := panelPara("row", spans...)
	e := seededImages(images...)
	blocks, _, ok := e.miniPanelBlocks([]*paperdoc.Node{row}, 0, "cap")
	if !ok {
		t.Fatalf("panel run not claimed")
	}
	block := strings.Join(blocks, "\n")
	if strings.Count(block, "#grid") != 2 {
		t.Fatalf("wrapped subfloats not two rows, grids=%d:\n%s", strings.Count(block, "#grid"), block)
	}
}

// papers/0226: four 230.4pt panels (0.49\textwidth) in one paragraph of a 465.85pt text block. LaTeX set them
// two to a line (460.8pt, its \hfill glue no part of the widths); counting the grid's 6pt gutter (466.8pt)
// stood every panel alone. The chunks follow the recorded widths; the grid fits each with its gutter.
func TestPanelRowChunksIgnoreGridGutter(t *testing.T) {
	chunks := panelRowChunks([]float64{230.4, 230.4, 230.4, 230.4}, 465.85)
	if len(chunks) != 2 || len(chunks[0]) != 2 || len(chunks[1]) != 2 {
		t.Fatalf("chunks = %v, want two rows of two", chunks)
	}
	// Three such panels (691.2pt) exceed the line: a row never takes more than LaTeX's line holds.
	chunks = panelRowChunks([]float64{230.4, 230.4, 230.4}, 465.85)
	if len(chunks) != 2 || len(chunks[0]) != 2 || len(chunks[1]) != 1 {
		t.Fatalf("chunks = %v, want two then one", chunks)
	}
}

// A fitted row with its gutters is never wider than its container, whatever the rounding: to the nearest
// hundredth two 229.925pt columns printed 229.93pt, 0.01pt past the 465.85pt block.
func TestFitWidthsNeverExceedsContainer(t *testing.T) {
	for _, tc := range []struct {
		widths    []float64
		available float64
	}{
		{[]float64{230.4, 230.4}, 465.85},
		{[]float64{109.75, 109.75, 109.75}, 228.7},
		{[]float64{100.333, 200.777, 50.111}, 300.01},
	} {
		fitted := fitWidths(tc.widths, tc.available)
		total := panelGutterPt * float64(len(fitted)-1)
		for _, width := range fitted {
			total += width
		}
		if total > tc.available {
			t.Errorf("fitWidths(%v, %v) = %v: row %.4fpt wider than the container", tc.widths, tc.available, fitted, total)
		}
	}
	if fitted := fitWidths([]float64{230.4, 230.4}, 465.85); fitted[0] != 229.92 {
		t.Errorf("fitted = %v, want 229.92pt columns", fitted)
	}
	// A row that fits keeps its recorded widths.
	if fitted := fitWidths([]float64{109.75, 109.75}, 228.7); fitted[0] != 109.75 || fitted[1] != 109.75 {
		t.Errorf("fitted = %v, want the recorded widths", fitted)
	}
}

// The 0226 row through the minipage path: two grids of two, each image at its fitted column width, the row
// with its gutter inside the text block.
func TestHalfWidthPanelsPairUpInTextBlock(t *testing.T) {
	width := int64(15156118) // 230.4pt recorded
	spans := []*paperdoc.Span{}
	images := []*paperdoc.Span{}
	for index := range 4 {
		span := panelImage(string(rune('a'+index)), width)
		images = append(images, span)
		spans = append(spans, span, panelText(" "))
	}
	e := seededImages(images...)
	e.page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 72.22, Right: 73.93, Columns: 1}
	blocks, _, ok := e.miniPanelBlocks([]*paperdoc.Node{panelPara("row", spans...)}, 0, "cap")
	if !ok {
		t.Fatalf("panel run not claimed")
	}
	block := strings.Join(blocks, "\n")
	if strings.Count(block, "#grid") != 2 || strings.Count(block, "columns: (229.92pt, 229.92pt,)") != 2 {
		t.Fatalf("want two rows of two fitted 229.92pt columns:\n%s", block)
	}
}

// columnPanelCase is the case 20261215-panel-rows on a derived two-column page: a figure* image at
// \textwidth (467.25pt) and a column figure of four 0.48\columnwidth panels (109.75pt) in one paragraph,
// whose caption line LaTeX printed inside the left column when columnLine is true (across the gutter
// otherwise).
func columnPanelCase(columnLine bool) (*exporter, *paperdoc.Node) {
	panel := int64(7219381) // 109.75pt recorded
	wide := int64(30736384) // 467.25pt recorded
	spans := []*paperdoc.Span{}
	images := []*paperdoc.Span{}
	for index := range 4 {
		span := panelImage(string(rune('a'+index)), panel)
		images = append(images, span)
		spans = append(spans, span)
	}
	overview := panelImage("overview", wide)
	head, text := "Figure 2", "Four panels set two to a line."
	row := panelPara("row", spans...)
	nodes := map[string]*paperdoc.Node{
		"row":  row,
		"wide": panelPara("wide", overview),
		"cap":  {ID: "cap", Type: "float_caption", Semantics: &paperdoc.Semantics{PrintedHead: &head}, Children: []string{"capp"}},
		"capp": panelPara("capp", panelText(text)),
		"fig":  {ID: "fig", Type: "figure_float", Children: []string{"row", "cap"}},
	}
	e := seededImages(append(images, overview)...)
	e.ctx = core.New(core.DocFacts{Nodes: nodes, Document: &paperdoc.Document{Nodes: nodes}}, nil)
	e.parents = map[string]string{"row": "fig", "cap": "fig"}
	e.page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 72, Right: 72.75, Top: 72, Bottom: 72, Columns: 2, Gutter: 9.96}
	x := 101.33
	if !columnLine {
		x = 216.5
	}
	words := []pagesetup.LayoutWord{}
	for _, word := range []string{"Figure", "2:", "Four", "panels", "set", "two", "to", "a", "line."} {
		words = append(words, pagesetup.LayoutWord{Text: word, Line: 1, Boxes: [][]float64{{x, 596, x + 20, 604}}})
		x += 20
	}
	heads := pagesetup.WirePage(pagesetup.LayoutPageWire{Width: 612, Height: 792, Words: words}).Heads
	e.page.WideHeads = pagesetup.WideCaptionHeads(heads, e.page)
	e.page.ColumnHeads = pagesetup.ColumnCaptionHeads(heads, e.page)
	return e, row
}

// The column figure's panels are LaTeX's rows of the column: two rows of two at the recorded 109.75pt
// (219.5pt of a 228.7pt column), not one row of four against the figure*'s 467.25pt.
func TestColumnFloatPanelsPackInTheColumn(t *testing.T) {
	e, row := columnPanelCase(true)
	blocks, _, ok := e.miniPanelBlocks([]*paperdoc.Node{row}, 0, "cap")
	if !ok {
		t.Fatalf("panel run not claimed")
	}
	block := strings.Join(blocks, "\n")
	if strings.Count(block, "#grid") != 2 || strings.Count(block, "columns: (109.75pt, 109.75pt,)") != 2 {
		t.Fatalf("want two rows of two 109.75pt panels:\n%s", block)
	}
	// The same float whose caption crossed the gutter: the wide image in the unrelated "wide" paragraph
	// must not widen this column float's reference, so its panels still pack two rows of two.
	e, row = columnPanelCase(false)
	blocks, _, _ = e.miniPanelBlocks([]*paperdoc.Node{row}, 0, "cap")
	if block := strings.Join(blocks, "\n"); strings.Count(block, "#grid") != 2 || strings.Count(block, "columns: (109.75pt, 109.75pt,)") != 2 {
		t.Fatalf("want two rows of two for a column float not matched by its caption:\n%s", block)
	}
}

// Without recorded column captions (one-column pages, a float whose caption matched no line) the reference
// is the old weak one, max(container, widest image), but two things change by design for every document:
// rows break where the recorded widths, not widths plus the grid gutter, exceed the reference (LaTeX's line
// rule), and fitWidths rounds down. A row of two 0.49\textwidth panels that fits the block without the
// gutter now pairs, fitted with its gutter inside the block.
func TestNoColumnHeadsRowsBreakByRecordedWidths(t *testing.T) {
	setup := pagesetup.PageSetup{Width: 612, Height: 792, Left: 72.22, Right: 73.93, Columns: 2, Gutter: 10}
	if setup.ColumnHeads != "" {
		t.Fatal("fixture must carry no column captions")
	}
	chunks := panelRowChunks([]float64{228, 228, 228, 228}, 465.85)
	if len(chunks) != 2 || len(chunks[0]) != 2 {
		t.Fatalf("chunks = %v, want two rows of two (456pt each without the gutter)", chunks)
	}
	if fitted := fitWidths([]float64{228, 228}, 455.85); fitted[0] != 224.92 {
		t.Errorf("fitted = %v, want 224.92pt (rounded down, 455.84pt with the gutter)", fitted)
	}
}

// Six 0.26\textwidth lone subfigures (112.39pt each in a 432.27pt block): LaTeX breaks the line
// before the fourth (4*112.39 = 449.56pt), so the panels pack as two rows of three. A tolerance past
// the reference joined four and left two.
func TestLonePanelsBreakAtRecordedReferenceWidth(t *testing.T) {
	ref := 432.27
	panels := make([]*miniPanel, 6)
	for index := range panels {
		panels[index] = &miniPanel{width: 112.39}
	}
	rows := packMiniLone(panels, ref)
	if len(rows) != 2 || len(rows[0]) != 3 || len(rows[1]) != 3 {
		t.Fatalf("rows = %d with %v panels, want two rows of three", len(rows), panelRowLengths(rows))
	}
	// A row whose recorded widths fit the reference stays together: three panels, and two half-width ones.
	if rows := packMiniLone(panels[:3], ref); len(rows) != 1 || len(rows[0]) != 3 {
		t.Fatalf("three fitting panels = %v, want one row", panelRowLengths(rows))
	}
	half := []*miniPanel{{width: 207.5}, {width: 207.5}}
	if rows := packMiniLone(half, ref); len(rows) != 1 || len(rows[0]) != 2 {
		t.Fatalf("two 207.5pt panels = %v, want one row", panelRowLengths(rows))
	}
}

func panelRowLengths(rows [][]*miniPanel) []int {
	lengths := make([]int, len(rows))
	for index, row := range rows {
		lengths[index] = len(row)
	}
	return lengths
}

// The same six lone subfigure panels through the minipage path: two grids of three columns at
// the recorded 111.97pt (7365591 SP), not a four-column grid and a two-column one.
func TestSixLoneSubfigurePanelsFormTwoRowsOfThree(t *testing.T) {
	width := int64(7365591) // 111.97bp recorded
	parts := []*paperdoc.Node{}
	images := []*paperdoc.Span{}
	for index := range 6 {
		image := panelImage("panel", width)
		images = append(images, image)
		parts = append(parts,
			panelPara("img", image),
			panelPara("subcap", panelText("("+string(rune('a'+index))+") Panel")))
	}
	e := seededImages(images...)
	e.page = pagesetup.PageSetup{Width: 530.27, Height: 792, Left: 49, Right: 49, Columns: 1}
	blocks, consumed, ok := e.miniPanelBlocks(parts, 0, "floatcap")
	if !ok || consumed != len(parts) || len(blocks) != 2 {
		t.Fatalf("blocks = %d, consumed %d, ok %v; want two grid blocks", len(blocks), consumed, ok)
	}
	block := strings.Join(blocks, "\n")
	if strings.Count(block, "#grid") != 2 || strings.Count(block, "columns: (111.97pt, 111.97pt, 111.97pt,)") != 2 {
		t.Fatalf("want two grids of three 111.97pt columns:\n%s", block)
	}
}

// Lone panels of a column float pack against the column width even when a wide figure* elsewhere
// in the document records a text-width image (case 20261215-panel-rows, W4).
func TestMiniLonePanelsIgnoreWideFloatElsewhere(t *testing.T) {
	width := int64(7071904) // 107.51pt recorded
	parts := []*paperdoc.Node{}
	images := []*paperdoc.Span{}
	for index := range 4 {
		image := panelImage("panel", width)
		images = append(images, image)
		parts = append(parts,
			panelPara("img"+string(rune('a'+index)), image),
			panelPara("sub"+string(rune('a'+index)), panelText("("+string(rune('a'+index))+") Panel")))
	}
	wide := panelImage("wide", 34310108) // ~523pt, a figure* at \textwidth
	wideRow := panelPara("wide", wide)
	images = append(images, wide)
	nodes := map[string]*paperdoc.Node{
		"wide": wideRow,
		"fig":  {ID: "fig", Type: "figure_float"},
	}
	parents := map[string]string{}
	for _, part := range parts {
		nodes[part.ID] = part
		parents[part.ID] = "fig"
	}
	e := seededImages(images...)
	e.ctx = core.New(core.DocFacts{Nodes: nodes, Document: &paperdoc.Document{Nodes: nodes}}, nil)
	e.parents = parents
	e.page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Columns: 2, Gutter: 12}
	blocks, consumed, ok := e.miniPanelBlocks(parts, 0, "floatcap")
	if !ok || consumed != len(parts) || len(blocks) != 2 {
		t.Fatalf("blocks = %d, consumed %d, ok %v; want two grid blocks", len(blocks), consumed, ok)
	}
	block := strings.Join(blocks, "\n")
	if strings.Count(block, "columns: (107.51pt, 107.51pt,)") != 2 {
		t.Fatalf("want two rows of two 107.51pt panels in the column:\n%s", block)
	}
}

// recordedRefWidth reads wider images only inside the row's own wide float, never an unrelated
// figure* in the document.
func TestRecordedRefWidthReadsOnlyItsOwnWideFloat(t *testing.T) {
	wideImg := panelImage("full", 34310108)
	rowImg := panelImage("col", 7071904)
	nodes := map[string]*paperdoc.Node{
		"row":     panelPara("row", rowImg),
		"widerow": panelPara("widerow", wideImg),
		"full":    panelPara("full", wideImg),
		"colfig":  {ID: "colfig", Type: "figure_float", Children: []string{"row"}},
		"widefig": {ID: "widefig", Type: "figure_float", Children: []string{"full"}},
	}
	e := seededImages(rowImg, wideImg)
	e.ctx = core.New(core.DocFacts{Nodes: nodes}, nil)
	e.parents = map[string]string{"row": "colfig", "widerow": "widefig", "full": "widefig"}
	e.page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 100, Right: 100, Columns: 2, Gutter: 12}
	ctx := e.panelCtx()
	facts := e.facts()
	column := e.page.ColumnWidthPt()
	if got := recordedRefWidth(ctx, facts, column, nodes["row"]); got != column {
		t.Errorf("column float ref = %v, want its container %v", got, column)
	}
	container := e.page.TextWidthPt()
	if got := recordedRefWidth(ctx, facts, container, nodes["widerow"]); got <= container {
		t.Errorf("wide float ref = %v, want its own wide image wider than %v", got, container)
	}
}

// panelContainerWidth walks up to the float through nested parents, not only a direct parent.
func TestPanelContainerWidthWalksNestedParents(t *testing.T) {
	wide := panelImage("full", 34310108)
	small := panelImage("small", 7071904)
	smallRow := panelPara("smallrow", small)
	nodes := map[string]*paperdoc.Node{
		"row":      panelPara("row", wide),
		"smallrow": smallRow,
		"inner":    {ID: "inner", Type: "paragraph"},
		"full":     panelPara("full", wide),
		"widefig":  {ID: "widefig", Type: "figure_float", Children: []string{"full"}},
		"colfig":   {ID: "colfig", Type: "figure_float", Children: []string{"smallrow"}},
	}
	e := seededImages(wide, small)
	e.ctx = core.New(core.DocFacts{Nodes: nodes}, nil)
	e.parents = map[string]string{"row": "inner", "inner": "widefig"}
	e.page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Columns: 2, Gutter: 12}
	ctx := e.panelCtx()
	if got := panelContainerWidth(ctx, e.facts(), nodes["row"]); got != e.page.TextWidthPt() {
		t.Errorf("nested wide float container = %v, want text width %v", got, e.page.TextWidthPt())
	}
	e.parents = map[string]string{"smallrow": "inner", "inner": "colfig"}
	if got := panelContainerWidth(ctx, e.facts(), smallRow); got != e.page.ColumnWidthPt() {
		t.Errorf("nested column float container = %v, want column width %v", got, e.page.ColumnWidthPt())
	}
}

// PanelGrid fits every emitted row, including a lone wide panel that exceeded a two-column column.
func TestPanelGridFitsWideLonePanel(t *testing.T) {
	e := seededImages()
	e.page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Columns: 2, Gutter: 12}
	node := panelPara("p")
	grid := e.panelGrid([]*floatPanel{{node: node, width: 400}})
	if !strings.Contains(grid, "columns: (251pt,)") {
		t.Errorf("wide lone panel not fitted to the 251pt column:\n%s", grid)
	}
	grid = e.panelGrid([]*floatPanel{{node: node, width: 100}})
	if !strings.Contains(grid, "columns: (100pt,)") {
		t.Errorf("fitting panel changed its recorded width:\n%s", grid)
	}
}

func TestFloatRecordedWidthSPPacksPanelsToTeXContainer(t *testing.T) {
	// 0.18 * 468pt ≈ 84.24pt; three panels side-by-side exceed 0.4 * 468pt = 187.2pt (12288000sp)
	// so wrapfigure packs as [2, 1], whereas full 468pt wide float packs all 3 in one row.
	p1 := panelImage("p1", 5520000)
	p2 := panelImage("p2", 5520000)
	p3 := panelImage("p3", 5520000)
	narrowW := int64(12288000)
	wideW := int64(30670848)
	nodes := map[string]*paperdoc.Node{
		"narrowRow": panelPara("narrowRow", p1, p2, p3),
		"wideRow":   panelPara("wideRow", p1, p2, p3),
		"wrapfig":   {ID: "wrapfig", Type: "figure_float", Children: []string{"narrowRow"}, Semantics: &paperdoc.Semantics{WidthSP: &narrowW}},
		"widefig":   {ID: "widefig", Type: "figure_float", Children: []string{"wideRow"}, Semantics: &paperdoc.Semantics{WidthSP: &wideW}},
	}
	e := seededImages(p1, p2, p3)
	e.ctx = core.New(core.DocFacts{Nodes: nodes}, nil)
	e.parents = map[string]string{"narrowRow": "wrapfig", "wideRow": "widefig"}
	e.page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 72, Right: 72, Columns: 1}
	ctx := e.panelCtx()
	facts := e.facts()

	if got := panelContainerWidth(ctx, facts, nodes["narrowRow"]); got != 186.8 {
		t.Fatalf("narrow container = %v, want 186.8", got)
	}
	narrowGrid := PanelGrid(ctx, core.Env{}, facts, rowPanels(ctx, nodes["narrowRow"]))
	if strings.Count(narrowGrid, "#grid(") != 2 {
		t.Errorf("narrow wrapfigure should split 3 panels into 2 rows:\n%s", narrowGrid)
	}

	wideContainer := panelContainerWidth(ctx, facts, nodes["wideRow"])
	if wideContainer != 466.25 {
		t.Fatalf("wide container = %v, want 466.25", wideContainer)
	}
	wideGrid := PanelGrid(ctx, core.Env{}, facts, rowPanels(ctx, nodes["wideRow"]))
	if strings.Count(wideGrid, "#grid(") != 1 {
		t.Errorf("wide float should keep 3 panels in 1 row:\n%s", wideGrid)
	}
}

// Lone panels (one image paragraph each) are packed with their gutters against the same container
// PanelGrid fits to, so every lone row of two or more panels fits it and is emitted at recorded widths.
func TestLonePanelRowsFitTheirContainer(t *testing.T) {
	for _, tc := range []struct {
		widths    []float64
		container float64
	}{
		{[]float64{107.51, 107.51, 107.51, 107.51}, 245.3},
		{[]float64{120, 60, 200, 90, 90, 30}, 250},
		{[]float64{230.4, 230.4, 230.4}, 465.85},
	} {
		panels := make([]*floatPanel, len(tc.widths))
		for index, width := range tc.widths {
			panels[index] = &floatPanel{width: width}
		}
		for _, row := range packPanels(panels, tc.container) {
			total := panelGutterPt * float64(len(row)-1)
			widths := make([]float64, len(row))
			for index, panel := range row {
				total += panel.width
				widths[index] = panel.width
			}
			if len(row) > 1 && total > tc.container {
				t.Errorf("lone row %v is %.2fpt, wider than its %.2fpt container", widths, total, tc.container)
			}
			if chunks := panelRowChunks(widths, tc.container); len(chunks) != 1 {
				t.Errorf("lone row %v split again into %v", widths, chunks)
			}
		}
	}
}

func topHeaderPara(id, text string) *paperdoc.Node {
	return &paperdoc.Node{
		ID:      id,
		Type:    "paragraph",
		Content: []*paperdoc.Span{{Type: "text", Text: &text}},
	}
}

func TestTopCaptionPanelRowsPacksIntoSingleRow(t *testing.T) {
	imgSpan := panelImage("im1", 5196759) // ~79.0pt
	wideW := int64(32620000)              // ~496pt
	h0 := topHeaderPara("h0", "Ground truth")
	p0 := panelPara("p0", imgSpan)
	h1a := topHeaderPara("h1a", "FUTON (ours)")
	h1b := topHeaderPara("h1b", "PSNR=38.34 dB")
	p1 := panelPara("p1", imgSpan)
	h2a := topHeaderPara("h2a", "WIRE")
	h2b := topHeaderPara("h2b", "PSNR=34.95 dB")
	p2 := panelPara("p2", imgSpan)
	h3a := topHeaderPara("h3a", "Gauss")
	h3b := topHeaderPara("h3b", "PSNR=29.46 dB")
	p3 := panelPara("p3", imgSpan)
	h4a := topHeaderPara("h4a", "SIREN")
	h4b := topHeaderPara("h4b", "PSNR=28.18 dB")
	p4 := panelPara("p4", imgSpan)
	h5a := topHeaderPara("h5a", "ReLU+PE")
	h5b := topHeaderPara("h5b", "PSNR=27.86 dB")
	p5 := panelPara("p5", imgSpan)
	capNode := &paperdoc.Node{ID: "cap", Type: "float_caption"}
	parts := []*paperdoc.Node{h0, p0, h1a, h1b, p1, h2a, h2b, p2, h3a, h3b, p3, h4a, h4b, p4, h5a, h5b, p5, capNode}
	nodes := map[string]*paperdoc.Node{
		"fig": {ID: "fig", Type: "figure_float", Semantics: &paperdoc.Semantics{WidthSP: &wideW}},
	}
	parents := map[string]string{}
	for _, n := range parts {
		nodes[n.ID] = n
		parents[n.ID] = "fig"
	}
	e := seededImages(imgSpan)
	e.ctx = core.New(core.DocFacts{Nodes: nodes}, nil)
	e.parents = parents
	e.page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 58, Right: 58, Columns: 2, Gutter: 12}

	rows, consumed, ok := e.panelRows(parts, 0, "cap")
	if !ok {
		t.Fatal("PanelRows did not recognize top-captioned panels")
	}
	if consumed != 17 {
		t.Fatalf("consumed = %d, want 17", consumed)
	}
	if len(rows) != 1 || len(rows[0]) != 6 {
		t.Fatalf("got %d rows, want 1 row of 6", len(rows))
	}
	grid := e.panelGrid(rows[0])
	if !strings.Contains(grid, "Ground truth") || !strings.Contains(grid, "FUTON (ours)") {
		t.Errorf("grid missing top headers:\n%s", grid)
	}
	if strings.Contains(grid, "width: 79pt") {
		t.Errorf("grid image was not scaled down to fit 496pt with gutters:\n%s", grid)
	}
}

func TestTopCaptionPanelRowsRejectsSingleOrNonHeader(t *testing.T) {
	imgSpan := panelImage("im1", 5196759)
	nodes := map[string]*paperdoc.Node{
		"h0": topHeaderPara("h0", "Only header"),
		"p0": panelPara("p0", imgSpan),
		"h1": topHeaderPara("h1", "Prose one"),
		"h2": topHeaderPara("h2", "Prose two"),
		"h3": topHeaderPara("h3", "Prose three"),
		"h4": topHeaderPara("h4", "Prose four"),
		"p1": panelPara("p1", imgSpan),
	}
	e := seededImages(imgSpan)
	e.ctx = core.New(core.DocFacts{Nodes: nodes}, nil)
	e.page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 72, Right: 72, Columns: 1}
	if _, _, ok := e.panelRows([]*paperdoc.Node{nodes["h0"], nodes["p0"]}, 0, ""); ok {
		t.Error("single top-captioned panel accepted as a row")
	}
	if _, _, ok := e.panelRows([]*paperdoc.Node{nodes["h1"], nodes["h2"], nodes["h3"], nodes["h4"], nodes["p1"]}, 0, ""); ok {
		t.Error("more than three header paragraphs before an image accepted as top-captioned")
	}
}
