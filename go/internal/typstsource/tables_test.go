package typstsource

import (
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/typstfloats"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
	"github.com/sarielhp/relatex/internal/typstsource/typsttables"
)

// renderGrid writes a document holding one paragraph with the grid, as a table.
func renderGrid(t *testing.T, grid map[string]any) string {
	t.Helper()
	paragraph := map[string]any{
		"id": "p1", "type": "paragraph",
		"content": []any{tablefixture.Span("g1", grid)},
	}
	document := testDocument([]map[string]any{paragraph}, nil, nil)
	output, _ := renderTest(t, document)
	return output
}

func fixtureCell(text string) tablefixture.Cell { return tablefixture.Cell{Text: text} }

// emptyGrid is a grid recording no width or height: it marks a float as holding
// a tabular (holdsTable) without adding any recorded float height.
func emptyGrid() *paperdoc.Grid {
	return &paperdoc.Grid{Extra: map[string]any{"width_sp": int64(0)}}
}

// The rules a grid records are the rules the Typst table carries: booktabs' heavy top
// and bottom rules (0.8pt) and light midrule (0.5pt), a per-row \hline (0.4pt), a full
// vertical rule and one spanning only the lower rows, each with its range.
func TestTableWritesRecordedRules(t *testing.T) {
	rows := [][]tablefixture.Cell{
		{fixtureCell("a"), fixtureCell("b"), fixtureCell("c")},
		{fixtureCell("d"), fixtureCell("e"), fixtureCell("f")},
		{fixtureCell("g"), fixtureCell("h"), fixtureCell("i")},
	}
	rules := []tablefixture.Rule{
		{At: 0, Thickness: tablefixture.Heavy},
		{At: 1, Thickness: tablefixture.Light},
		{At: 2, Thickness: tablefixture.Array},
		{At: 3, Thickness: tablefixture.Heavy},
		{Vertical: true, At: 1, Thickness: tablefixture.Array},
		{Vertical: true, At: 2, Thickness: tablefixture.Array, From: 1},
	}
	output := renderGrid(t, tablefixture.Grid(rows, rules))
	for _, want := range []string{
		"table.hline(start: 0, end: 3, stroke: 0.8pt)",
		"table.hline(y: 1, start: 0, end: 3, stroke: 0.5pt)",
		"table.hline(y: 2, start: 0, end: 3, stroke: 0.4pt)",
		"table.hline(y: 3, start: 0, end: 3, stroke: 0.8pt)",
		"table.vline(x: 1, start: 0, end: 3, stroke: 0.4pt)",
		"table.vline(x: 2, start: 1, end: 3, stroke: 0.4pt)",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in:\n%s", want, output)
		}
	}
	if strings.Contains(output, "stroke: none,\n  table.hline(),") {
		t.Errorf("the fixed top rule is still written:\n%s", output)
	}
}

// A double rule (\hline\hline) is two lines with the gap between them as an empty
// row of the gap's height. The grid is the layout's own shape for it: the row below
// lies the row gap lower, and the two lines sit at the boundary and at its far side.
func TestTableDoubleRuleGetsItsGapRow(t *testing.T) {
	rows := [][]tablefixture.Cell{
		{fixtureCell("a"), fixtureCell("b")},
		{fixtureCell("c"), fixtureCell("d")},
	}
	grid := tablefixture.Grid(rows, nil)
	fragment := grid["native_fragments"].([]any)[0].(map[string]any)
	natives := fragment["rows"].([]any)
	second := natives[1].(map[string]any)
	origin := second["origin_sp"].([]any)
	rowGap := float64(183_500)
	second["origin_sp"] = []any{origin[0], origin[1].(float64) + rowGap}
	first := natives[0].(map[string]any)
	left, top := first["origin_sp"].([]any)[0].(float64), first["origin_sp"].([]any)[1].(float64)
	line := int64(26_214)
	rule := func(y float64) map[string]any {
		return map[string]any{
			"rect_sp": []any{left, top + y, 4_000_000, line},
			"math":    false, "in_row": false,
		}
	}
	fragment["rules"] = []any{rule(700_000), rule(700_000 + rowGap - float64(line))}
	output := renderGrid(t, grid)
	// The gap between the lines is 183500 - 2*26214 sp = 2pt here.
	for _, want := range []string{
		"rows: (auto, 2pt, auto)",
		"table.hline(y: 1, start: 0, end: 2, stroke: 0.4pt)",
		"table.hline(y: 2, start: 0, end: 2, stroke: 0.4pt)",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in:\n%s", want, output)
		}
	}
}

// A stacked cell (\multirowcell, a nested tabular) writes its lines without the
// fixed top and bottom rules a lone table gets.
func TestNestedTabularHasNoFixedRules(t *testing.T) {
	rows := [][]tablefixture.Cell{
		{{Stacked: []string{"one", "two"}}, fixtureCell("b")},
		{fixtureCell("c"), fixtureCell("d")},
	}
	output := renderGrid(t, tablefixture.Grid(rows, nil))
	if !strings.Contains(output, "[#table( columns: 1, align: (left,), stroke: none, [one], [two], )]") {
		t.Errorf("the nested tabular gained rules of its own:\n%s", output)
	}
}

// A layout tabular whose author drew no rules prints none: a rich grid records
// every rule, so an empty rule list is the author's drawing, not missing data
// (papers3/0587's rule-less layout tables printed booktabs rules).
func TestRulelessRichGridPrintsNoRules(t *testing.T) {
	rows := [][]tablefixture.Cell{
		{fixtureCell("a"), fixtureCell("b")},
		{fixtureCell("c"), fixtureCell("d")},
	}
	output := renderGrid(t, tablefixture.Grid(rows, nil))
	if strings.Contains(output, "table.hline") || strings.Contains(output, "table.vline") {
		t.Errorf("ruleless table printed rules:\n%s", output)
	}
	if !strings.Contains(output, "[a]") || !strings.Contains(output, "[d]") {
		t.Errorf("cells missing:\n%s", output)
	}
}

// A breakable table inside a float beside a float spanning the columns is set
// whole on one page, scaled to the page height when it runs taller: a page
// break inside such a table trips Typst 0.15.1's PDF tag builder ("parent
// group", papers5/1210). Without the wide float, or outside any float, the
// table keeps its breakable form, and a page-fitting table is never scaled
// (it just draws the measure).
func TestBreakableTableScalesToPageWithAParentFloat(t *testing.T) {
	var env core.Env
	rows := [][]tablefixture.Cell{{fixtureCell("a"), fixtureCell("b")}, {fixtureCell("c"), fixtureCell("d")}}
	gmap := tablefixture.Grid(rows, nil)
	for _, c := range gmap["cells"].([]any) {
		cell := c.(map[string]any)
		cell["height_sp"] = int64(20_000_000) // ~305pt a row: past the 350pt threshold together
		cell["depth_sp"] = int64(0)
	}
	doc := testDocument([]map[string]any{{"id": "p1", "type": "paragraph",
		"content": []any{tablefixture.Span("g1", gmap)}}}, nil, nil)
	grid := paperdoc.FromMap(doc).Nodes["p1"].Content[0].Grid
	if !typsttables.TableBreakable(grid) {
		t.Fatal("the fixture grid must be breakable")
	}
	page := pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Top: 72, Bottom: 72, Columns: 2, Gutter: 12}
	plain := headTestExporter(map[string]*paperdoc.Node{
		"root":    {ID: "root", Type: "document", Children: []string{"section"}},
		"section": {ID: "section", Type: "section"},
	})
	plain.ctx.Page = page
	if typstfloats.ParentFloated(plain.ctx, env) {
		t.Fatal("no float: parentFloated must be false")
	}
	// The exporter the table renders through: the grid's own document is the probe's;
	// table() reads only the grid and page state here.
	if rendered := typstinline.Table(plain.ctx, env, grid); strings.Contains(rendered, "#layout(") || strings.Contains(rendered, "breakable: false") {
		t.Errorf("without a parent float the table stays breakable and plain: %s", rendered)
	}
	w, h := int64(40_000_000), int64(10_000_000)
	wide := headTestExporter(map[string]*paperdoc.Node{
		"root":    {ID: "root", Type: "document", Children: []string{"section"}},
		"section": {ID: "section", Type: "section", Children: []string{"fig1"}},
		// The wide figure wraps a tabular, as papers5/1210's does, so it holds a table.
		"fig1": {ID: "fig1", Type: "figure_float", Children: []string{"fc"}},
		"fc": {ID: "fc", Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "image", WidthSP: &w, HeightSP: &h}, {Grid: emptyGrid()}}},
	})
	wide.ctx.Page = page
	// At the top level with no anchor block holding the grid in this hand-built page,
	// the document's wide float is no neighbour: it still breaks (for the anchored
	// far/near cases see TestTopLevelBreakableTableBreaksBesideADocumentWideFloat and
	// TestTopLevelTableBesideANearWideFloatIsSetWhole).
	if typstfloats.ParentFloated(wide.ctx, env) {
		t.Fatal("an anchorless top-level table has no parent neighbour, however wide a float stands in the document")
	}
	if rendered := typstinline.Table(wide.ctx, env, grid); strings.Contains(rendered, "#layout(") || strings.Contains(rendered, "scale(") {
		t.Errorf("an anchorless top-level breakable table must not be scaled whole: %s", rendered)
	}
	// The same wide float beside the float holding the table does set it whole.
	beside := headTestExporter(map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"fig1", "tf"}},
		"fig1": wide.ctx.Doc.Nodes["fig1"],
		"fc":   wide.ctx.Doc.Nodes["fc"],
		"tf":   {ID: "tf", Type: "table_float", Children: []string{"tb"}},
		"tb":   {ID: "tb", Type: "paragraph", Content: []*paperdoc.Span{{Grid: grid}}},
	})
	beside.ctx.Page = page
	env.TableFloat = beside.ctx.Doc.Nodes["tf"]
	if !typstfloats.ParentFloated(beside.ctx, env) {
		t.Fatal("a figure wider than a column beside the table's float must float across the columns")
	}
	// Its recorded rows (610pt) fit the layout's 648pt: LaTeX printed it whole at its size,
	// so it is set whole at its natural size, never shrunk (W1, case 20261215-table-vscale).
	if fits := typstinline.Table(beside.ctx, env, grid); !strings.HasPrefix(fits, "#block(breakable: false)[#table(") || strings.Contains(fits, "scale(") {
		t.Errorf("a parent-float table LaTeX fit must be set whole, unscaled:\n%s", fits)
	}
	// Rows recorded taller than the layout (2 x 350pt) are shrunk to it, and reported.
	for _, cell := range grid.Cells {
		cell.Extra["height_sp"] = int64(23_000_000)
	}
	rendered := typstinline.Table(beside.ctx, env, grid)
	for _, want := range []string{
		"#block(breakable: false)[#layout(size => { let m = measure(block(width: size.width, [",
		"])); let lim = 648pt; if m.height > lim { let f = lim / m.height; align(center, scale(x: f * 100%, y: f * 100%, reflow: true, block(width: size.width, [",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("parent-float table misses %q in:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "scale(y:") {
		t.Errorf("a shrink must scale both axes (y-only distorts glyphs):\n%s", rendered)
	}
	if got := typsttables.TableScaleLimit(beside.ctx, env); got != 792-72-72 {
		t.Errorf("scale limit without a float caption = %v, want the layout height (648)", got)
	}
	// A table recorded as LaTeX broke: its rows on two pages, so it is left to break as LaTeX did.
	broke := paperdoc.FromMap(doc).Nodes["p1"].Content[0].Grid
	for index, c := range broke.Cells {
		c.Extra = map[string]any{"page": int64(3 + index/2)}
	}
	if !LatexBrokeTest(broke) {
		t.Errorf("rows on two recorded pages: latexBroke must be true")
	}
	// The float's own caption is reserved under the whole table: one line at its recorded
	// size (here the page's 10pt normalsize on LaTeX's 12pt baseline, no measured pitch),
	// and no parent float stands beside this hand-built float to add its lines.
	tall := &paperdoc.Node{ID: "t1", Type: "table_float", Children: []string{"cap", "body"}}
	stored := hosted(core.DocFacts{Nodes: map[string]*paperdoc.Node{
		"cap":  {ID: "cap", Type: "float_caption"},
		"body": {ID: "body", Type: "paragraph"},
	}}, &testWriter{})
	stored.ctx.Page = pagesetup.PageSetup{TextSize: 10}
	env = core.Env{TableFloat: tall}
	if got := typstfloats.WholeTableReserve(stored.ctx, env); got != 12 {
		t.Errorf("reserve = %v, want its own caption line (12)", got)
	}
}

// LatexBrokeTest reports whether LaTeX set a grid over more than one page: each of its cells
// records the page it printed on (page).
func LatexBrokeTest(grid *paperdoc.Grid) bool {
	first, last := int64(0), int64(0)
	for _, cell := range grid.Cells {
		page, ok := cell.Extra["page"].(int64)
		if !ok || page == 0 {
			continue
		}
		if first == 0 || page < first {
			first = page
		}
		last = max(last, page)
	}
	return first != 0 && last > first
}

// A table a whole-table layout shrinks is reported: the layout scales it only when its recorded
// height runs past the page space under its float's caption reserve, and the loss names the table
// and the ratio. A table that fits, or one set without a parent float, is not reported.
func TestScaledWholeTableIsReported(t *testing.T) {
	var env core.Env
	rows := [][]tablefixture.Cell{{fixtureCell("Regression"), fixtureCell("value")}, {fixtureCell("x"), fixtureCell("1")}}
	gmap := tablefixture.Grid(rows, nil)
	for index, c := range gmap["cells"].([]any) {
		cell := c.(map[string]any)
		cell["height_sp"] = int64(22_000_000) // ~336pt a row: ~671pt together, past the 648pt layout
		cell["depth_sp"] = int64(0)
		cell["id"] = "c" + string(rune('a'+index))
	}
	doc := testDocument([]map[string]any{{"id": "tf", "type": "float_body", "children": []any{"body"}}},
		[]map[string]any{{"id": "body", "type": "paragraph", "content": []any{tablefixture.Span("g1", gmap)}}}, nil)
	doc["nodes"].(map[string]any)["sfl"] = map[string]any{"id": "sfl", "type": "figure_float", "children": []any{"sflb"}}
	doc["nodes"].(map[string]any)["sflb"] = map[string]any{"id": "sflb", "type": "paragraph", "content": []any{
		map[string]any{"type": "image", "width_sp": int64(40_000_000), "height_sp": int64(10_000_000)}}}
	// The wide float must count as one a table can stand beside (floatOrder's table): its caption
	// head is printed across the gutter, as the caption of the float carrying the table is.
	doc["nodes"].(map[string]any)["sflc"] = map[string]any{"id": "sflc", "type": "float_caption",
		"semantics": map[string]any{"kind": "caption", "printed_head": "Figure 1"}}
	doc["nodes"].(map[string]any)["sfl"] = map[string]any{"id": "sfl", "type": "figure_float", "children": []any{"sflb", "sflc"}}
	grid := paperdoc.FromMap(doc).Nodes["body"].Content[0].Grid
	if !typsttables.TableBreakable(grid) || typsttables.TableModelHeight(grid) <= 600 {
		t.Fatalf("the fixture grid must be breakable and tall: %v (%d cells, heights %v)", typsttables.TableModelHeight(grid), len(grid.Cells), grid.Cells[0].Extra)
	}
	page := pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Top: 72, Bottom: 72, Columns: 2, Gutter: 12, Derived: true, TextSize: 10}
	e := headTestExporter(map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"sfl", "tf"}},
		"sfl":  {ID: "sfl", Type: "figure_float", Children: []string{"sflb", "sflc"}},
		// The wide figure wraps a tabular (an empty grid records no height), as papers5/1210's does.
		"sflb": {ID: "sflb", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image",
			WidthSP: new(int64(40_000_000)), HeightSP: new(int64(10_000_000))}, {Grid: emptyGrid()}}},
		"sflc":  {ID: "sflc", Type: "float_caption", Semantics: &paperdoc.Semantics{PrintedHead: new("Figure 1")}},
		"tf":    {ID: "tf", Type: "figure_float"},
		"caps":  {ID: "caps", Type: "float_caption"},
		"cbody": {ID: "cbody", Type: "paragraph"},
		"body":  {ID: "body", Type: "paragraph", Content: []*paperdoc.Span{{Grid: grid}}},
	})
	e.ctx.Page = page
	e.ctx.Page.WideHeads = "|Figure 1|"
	installUnits(e.ctx)
	e.ctx.Doc.Nodes["tf"] = &paperdoc.Node{ID: "tf", Type: "table_float"}
	e.ctx.Doc.Nodes["sfl"] = &paperdoc.Node{ID: "sfl", Type: "figure_float", Children: []string{"sflb", "sflc"}}
	env.TableFloat = &paperdoc.Node{ID: "tf", Type: "table_float", Children: []string{"cbody", "caps"}}
	tableScaleReport(e.ctx, env, "body")
	if len(e.ctx.Losses.All()) != 1 {
		t.Fatalf("losses = %v, want one scaled-table report (height %v, limit %v, parent %v)", e.ctx.Losses.All(),
			typsttables.TableModelHeight(grid), typsttables.TableScaleLimit(e.ctx, env), typstfloats.ParentFloated(e.ctx, env))
	}
	loss := e.ctx.Losses.All()[0]
	for _, want := range []string{"Regression", "scaled to", "% of its recorded height"} {
		if !strings.Contains(loss.Reason, want) {
			t.Errorf("loss %q misses %q", loss.Reason, want)
		}
	}
	if loss.Node != "Regression" {
		t.Errorf("loss node = %q, want the table's words", loss.Node)
	}
	// The reserve takes the table float's caption line and the neighbouring wide float's
	// caption line (12pt each at the page's 10pt normalsize) off the 648pt layout: the
	// reported ratio is the scale limit over the recorded height.
	if got := typsttables.TableScaleLimit(e.ctx, env); got != 648-24 {
		t.Errorf("scale limit = %v, want the layout height under both caption lines (624)", got)
	}
	if !strings.Contains(loss.Reason, strconv.FormatFloat(strtext.RubyRound(100*typsttables.TableScaleLimit(e.ctx, env)/typsttables.TableModelHeight(grid)), 'f', -1, 64)+"%") {
		t.Errorf("loss %q does not report the ratio under the caption reserve", loss.Reason)
	}
	// A table outside a float is never scaled: only a table inside a float gets the whole-table
	// layout, and the report is made for the float's table (wholeTable requires tableDepth 1),
	// so the report made outside a float is nothing.
	e.ctx.Losses.Reset()
	env.TableFloat = nil
	e.ctx.Page = pagesetup.PageSetup{}
	installUnits(e.ctx)
	tableScaleReport(e.ctx, env, "body")
	if len(e.ctx.Losses.All()) != 0 {
		t.Errorf("a table outside a float was reported: %v", e.ctx.Losses.All())
	}
}

// gridName keeps a table's whole first-cell words: a scaled-table loss report names the
// table by them in full, never cut at an arbitrary length.
func TestGridNameKeepsTheWholeFirstCell(t *testing.T) {
	name := "Spectral Lines Detected Toward Continuum Sources in the Main Core of the Region"
	grid := &paperdoc.Grid{Cells: []*paperdoc.Cell{{Content: []*paperdoc.Span{{Type: "text", Text: new(name)}}}}}
	if got := gridName(grid); got != name {
		t.Errorf("gridName = %q, want the whole first cell %q", got, name)
	}
}

// The reserve counts each float that can share the table's pages once, at its caption's
// recorded size: a wide float holding the tabular is its own neighbour, not two.
func TestWholeTableReserveCountsEachFloatOnceAtItsRecordedSize(t *testing.T) {
	var env core.Env
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"w"}},
		"w":    {ID: "w", Type: "figure_float", Children: []string{"wb", "wc"}, Caption: new(int64(0))},
		// The wide float wraps a tabular, so it is a table-bearing neighbour of itself.
		"wb": {ID: "wb", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image",
			WidthSP: new(int64(40_000_000)), HeightSP: new(int64(10_000_000))}, {Grid: emptyGrid()}}},
		"wc": {ID: "wc", Type: "float_caption", Semantics: &paperdoc.Semantics{PrintedHead: new("Figure 1"), Kind: new("figure")},
			Content: []*paperdoc.Span{{Type: "text", Text: new("Figure 1. Spectra."),
				Style: &paperdoc.Style{SizeSP: new(int64(589_824))}}}}, // a 9pt caption face
	}
	e := headTestExporter(nodes)
	e.ctx.Page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Top: 72, Bottom: 72, Columns: 2, Gutter: 12, Derived: true,
		TextSize: 10, WideHeads: "|Figure 1|"}
	env.TableFloat = nodes["w"]
	// 9pt on the documented 6/5 baseline, counted once for the float itself.
	if got := typstfloats.WholeTableReserve(e.ctx, env); got < 10.7 || got > 10.9 {
		t.Errorf("reserve = %v, want one 9pt caption line (~10.8)", got)
	}
}

// A wide float a page's worth of recorded float height away from a breakable table no longer
// sets that table whole: the parent reach is the table's neighbouring floats within one page
// of recorded height, not the whole document and not a count of floats.
func TestParentFloatScopeIsTheTablesNeighbours(t *testing.T) {
	var env core.Env
	intervening := 5
	wide := map[string]any{"id": "w", "type": "figure_float", "children": []any{"wi", "wc"}}
	img := map[string]any{"id": "wi", "type": "paragraph", "content": []any{map[string]any{"type": "image",
		"width_sp": int64(40_000_000), "height_sp": int64(10_000_000)}}}
	par := func(id string) map[string]any {
		return map[string]any{"id": id, "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "x"}}}
	}
	// The table float is written after the wide float and several captioned figures: out of scope.
	figures := []map[string]any{wide}
	bodies := []map[string]any{img, {"id": "wc", "type": "float_caption", "semantics": map[string]any{
		"kind": "caption", "printed_head": "Figure 1"}}}
	for at := 1; at <= intervening; at++ {
		id := "f" + strconv.Itoa(at)
		figures = append(figures, map[string]any{"id": id, "type": "figure_float", "children": []any{id + "b"}})
		bodies = append(bodies, par(id+"b"))
	}
	figures = append(figures, map[string]any{"id": "t", "type": "table_float", "children": []any{"tb"}})
	bodies = append(bodies, map[string]any{"id": "tb", "type": "paragraph",
		"content": []any{tablefixture.Span("g1", smallGrid())}})
	doc := testDocument(figures, bodies, nil)
	// A two-column page derived from layout, as the writer sets one: the wide figure (400pt)
	// is over 1.25 columns.
	parsed := paperdoc.FromMap(doc)
	e := &testWriter{}
	e.ctx = core.New(core.DocFacts{Document: parsed, Nodes: parsed.Nodes}, driver{})
	installUnits(e.ctx)
	// The figures' captions print heads the layout set across the gutter (wideFloatOptions'
	// wideByCaption): each figure then spans the columns too, and the neighbour relation alone
	// decides the scope.
	for at := 1; at <= intervening; at++ {
		id := "f" + strconv.Itoa(at)
		// Every figure prints its own head, so each prints a numbered float between the wide
		// one and the table; none of these heads is set across the gutter.
		head := "Figure " + strconv.Itoa(at+1)
		caption := &paperdoc.Node{ID: id + "c", Type: "float_caption",
			Semantics: &paperdoc.Semantics{PrintedHead: &head, Kind: new("figure")}}
		e.ctx.Doc.Nodes[id] = &paperdoc.Node{ID: id, Type: "figure_float", Children: []string{id + "b", id + "c"}, Caption: new(int64(at))}
		e.ctx.Doc.Nodes[id+"c"] = caption
	}
	// The figures' bodies carry a 300pt image (~313pt with its caption line), so each counts
	// as a table-bearing float beside the table being written (floatOrder's table) and as
	// 300pt of recorded height between the wide float and a farther table; only the wide
	// float floats across. The page's text height is 648pt (792 - 72 - 72).
	for at := 1; at <= intervening; at++ {
		id := "f" + strconv.Itoa(at)
		// An empty grid marks the body table-bearing (holdsTable) and records no height.
		e.ctx.Doc.Nodes[id+"b"] = &paperdoc.Node{ID: id + "b", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image",
			WidthSP: new(int64(4_000_000)), HeightSP: new(int64(19_660_800))}, {Grid: emptyGrid()}}}
	}
	e.ctx.Doc.Nodes["w"] = &paperdoc.Node{ID: "w", Type: "figure_float", Children: []string{"wi", "wc"}, Caption: new(int64(0))}
	e.ctx.Doc.Nodes["wi"].Content = append(e.ctx.Doc.Nodes["wi"].Content, &paperdoc.Span{Grid: emptyGrid()})
	e.ctx.Doc.Nodes["wc"] = &paperdoc.Node{ID: "wc", Type: "float_caption",
		Semantics: &paperdoc.Semantics{PrintedHead: new("Figure 1"), Kind: new("figure")}}
	e.ctx.Page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Top: 72, Bottom: 72, Columns: 2, Gutter: 12, Derived: true,
		WideHeads: "|Figure 1|"}
	reset := func() {
		installUnits(e.ctx)
	}
	env.TableFloat = &paperdoc.Node{ID: "t", Type: "table_float"}
	if typstfloats.ParentFloated(e.ctx, env) {
		t.Errorf("a wide float %d floats and a page of recorded heights away must not set the table whole", intervening)
	}
	reset()
	env.TableFloat = &paperdoc.Node{ID: "f1", Type: "figure_float"}

	if !typstfloats.ParentFloated(e.ctx, env) {
		t.Errorf("a wide float beside the float being written must set its table whole")
	}
	// A wide float one 300pt figure away still reaches: 300pt and the wide float's own
	// recorded height fit the 648pt text height.
	reset()
	env.TableFloat = &paperdoc.Node{ID: "f2", Type: "figure_float"}

	if !typstfloats.ParentFloated(e.ctx, env) {
		t.Errorf("a wide float one intervening figure away must still set the table whole")
	}
	// Two intervening figures put the wide float past one page of recorded height
	// (2 x 313pt plus the wide float's own height over 648pt): outside the reach.
	reset()
	env.TableFloat = &paperdoc.Node{ID: "f3", Type: "figure_float"}

	if typstfloats.ParentFloated(e.ctx, env) {
		t.Errorf("a wide float two intervening figures away must not set the table whole")
	}
}

// smallGrid: a breakable grid (a table float's body), small enough to float in a column.
func smallGrid() map[string]any {
	rows := [][]tablefixture.Cell{{fixtureCell("a"), fixtureCell("b")}, {fixtureCell("c"), fixtureCell("d")}}
	gmap := tablefixture.Grid(rows, nil)
	for _, c := range gmap["cells"].([]any) {
		cell := c.(map[string]any)
		cell["height_sp"] = int64(20_000_000)
		cell["depth_sp"] = int64(0)
	}
	gmap["width_sp"] = int64(4_000_000) // ~61pt: a column-wide table
	return gmap
}

func TestSplitParagraphCaptionKeepsItsText(t *testing.T) {
	float := map[string]any{"id": "f1", "type": "table_float", "children": []any{"f1-body", "c1"}}
	caption := map[string]any{
		"id": "c1", "type": "float_caption", "children": []any{"c1-head", "c1-text"},
		"semantics": map[string]any{"kind": "caption", "printed_head": "TABLE I"},
	}
	head := map[string]any{"id": "c1-head", "type": "paragraph", "content": []any{text("TABLE I")}}
	body := map[string]any{"id": "c1-text", "type": "paragraph", "content": []any{text("Individual techniques")}}
	table := map[string]any{"id": "f1-body", "type": "paragraph", "content": []any{text("cells")}}
	document := testDocument([]map[string]any{float}, []map[string]any{caption, head, body, table}, nil)
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "caption: [Individual techniques]") {
		t.Errorf("caption text lost:\n%s", output)
	}
	if strings.Contains(output, "caption: []") {
		t.Errorf("empty caption:\n%s", output)
	}
}

// A table wider than the text width (papers5/1289's \resizebox{\linewidth}
// table, papers4/1035's Table I) is fitted to the text width: its columns keep
// the recorded proportions as fr tracks and its text takes the recorded size
// scaled by the same factor, instead of running past both margins.
func TestWideTableFitsTheTextWidth(t *testing.T) {
	rows := [][]tablefixture.Cell{
		{fixtureCell("a"), fixtureCell("b"), fixtureCell("c")},
		{fixtureCell("d"), fixtureCell("e"), fixtureCell("f")},
	}
	grid := tablefixture.Grid(rows, nil)
	// 600pt of recorded width over the 453.54pt text width, in the model's shape.
	column := int64(200 * 65536)
	grid["column_widths_sp"] = []any{column, column, column}
	grid["width_sp"] = 3 * column
	output := renderGrid(t, grid)
	for _, want := range []string{
		"#block[#set text(size: ",
		"columns: (199.25fr, 199.25fr, 199.25fr)",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("fitted table missing %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "columns: 3,") {
		t.Errorf("wide table still at its natural width:\n%s", output)
	}
	// A table of the text width keeps the shape it had.
	normal := tablefixture.Grid(rows, nil)
	if out := renderGrid(t, normal); strings.Contains(out, "#block[#set text(size: ") || strings.Contains(out, "fr,") {
		t.Errorf("narrow table fitted:\n%s", out)
	}
}
