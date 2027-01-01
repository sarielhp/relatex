package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/typstfloats"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
	"github.com/sarielhp/relatex/internal/typstsource/typsttables"
)

// tallTestGrid: a breakable grid of ~610pt model height (two rows of ~305pt).
func tallTestGrid(first, second string) *paperdoc.Grid {
	rows := [][]tablefixture.Cell{{fixtureCell(first), fixtureCell(second)}, {fixtureCell("c"), fixtureCell("d")}}
	gmap := tablefixture.Grid(rows, nil)
	for _, c := range gmap["cells"].([]any) {
		cell := c.(map[string]any)
		cell["height_sp"] = int64(20_000_000) // ~305pt a row
		cell["depth_sp"] = int64(0)
	}
	doc := testDocument([]map[string]any{{"id": "p1", "type": "paragraph",
		"content": []any{tablefixture.Span("g1", gmap)}}}, nil, nil)
	grid := paperdoc.FromMap(doc).Nodes["p1"].Content[0].Grid
	if !typsttables.TableBreakable(grid) || typsttables.TableModelHeight(grid) <= 600 {
		panic("tallTestGrid: the fixture grid must be breakable and over 600pt")
	}
	return grid
}

// A top-level breakable table (a longtable, a tall tabular LaTeX broke across
// pages) a page's worth of recorded float heights away from a figure spanning
// the columns is not set whole or scaled: the wide float elsewhere in the
// document is no neighbour of its block, however wide it stands (T46 round 5).
// The same table beside the wide float is set whole (the next test), as
// papers5/1210's top-level tables beside its wide figures must be to compile.
func TestTopLevelBreakableTableBreaksBesideADocumentWideFloat(t *testing.T) {
	var env core.Env
	grid := tallTestGrid("a", "b")
	w, h := int64(40_000_000), int64(10_000_000)
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"fig1", "m1", "m2", "m3", "body"}},
		"fig1": {ID: "fig1", Type: "figure_float", Children: []string{"fc"}},
		"fc": {ID: "fc", Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "image", WidthSP: &w, HeightSP: &h}, {Grid: emptyGrid()}}},
		"body": {ID: "body", Type: "paragraph", Content: []*paperdoc.Span{{Grid: grid}}},
	}
	// Three intervening floats of ~300pt recorded height each separate the wide
	// figure from the table's block by more than the 648pt text height.
	for _, id := range []string{"m1", "m2", "m3"} {
		nodes[id] = &paperdoc.Node{ID: id, Type: "figure_float", Children: []string{id + "b"}}
		nodes[id+"b"] = &paperdoc.Node{ID: id + "b", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image",
			WidthSP: new(int64(4_000_000)), HeightSP: new(int64(19_660_800))}, {Grid: emptyGrid()}}}
	}
	e := headTestExporter(nodes)
	e.ctx.Page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Top: 72, Bottom: 72, Columns: 2, Gutter: 12, Derived: true}
	if !strings.Contains(typstfloats.WideFloatOptions(e.ctx, nodes["fig1"]), "parent") {
		t.Fatal("the fixture figure must span the columns")
	}
	if got := typstfloats.ParentNeighbours(e.ctx, env, "", ""); len(got) != 0 {
		t.Fatalf("an anchorless top-level table's neighbours = %v, want none", got)
	}
	if got := typstfloats.ParentNeighbours(e.ctx, env, "", "body"); len(got) != 0 {
		t.Fatalf("a far top-level table's neighbours = %v, want none (the wide float is out of reach)", got)
	}
	if typstfloats.ParentFloatedIn(e.ctx, env, "", "body") {
		t.Error("a top-level table far from a document-wide float must not be parent-floated by it")
	}
	rendered := typstinline.Table(e.ctx, env, grid)
	if !strings.Contains(rendered, "#table(") {
		t.Fatalf("the top-level table did not render as a table:\n%s", rendered)
	}
	for _, banned := range []string{"#layout(", "scale(", "breakable: false"} {
		if strings.Contains(rendered, banned) {
			t.Errorf("a far top-level breakable table must still break, found %q in:\n%s", banned, rendered)
		}
	}
	if gridScaled(e.ctx, env, grid) {
		t.Error("a top-level grid far from a wide float is never scaled")
	}
	tableScaleReport(e.ctx, env, "body")
	if len(e.ctx.Losses.All()) != 0 {
		t.Errorf("a far top-level table was reported scaled: %v", e.ctx.Losses.All())
	}
}

// The same top-level table immediately beside the wide figure is set whole: a
// page break in it beside the parent float trips the tag builder exactly as a
// break inside a float does (papers5/1210's top-level tables).
func TestTopLevelTableBesideANearWideFloatIsSetWhole(t *testing.T) {
	var env core.Env
	grid := tallTestGrid("a", "b")
	w, h := int64(40_000_000), int64(10_000_000)
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"fig1", "body"}},
		"fig1": {ID: "fig1", Type: "figure_float", Children: []string{"fc"}},
		"fc": {ID: "fc", Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "image", WidthSP: &w, HeightSP: &h}, {Grid: emptyGrid()}}},
		"body": {ID: "body", Type: "paragraph", Content: []*paperdoc.Span{{Grid: grid}}},
	}
	e := headTestExporter(nodes)
	e.ctx.Page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Top: 72, Bottom: 72, Columns: 2, Gutter: 12, Derived: true}
	if neighbours := typstfloats.ParentNeighbours(e.ctx, env, "", "body"); len(neighbours) != 1 || neighbours[0].ID != "fig1" {
		t.Fatalf("a near top-level table's neighbours = %v, want the wide figure", neighbours)
	}
	rendered := typstinline.Table(e.ctx, env, grid)
	if !strings.HasPrefix(rendered, "#block(breakable: false)[") {
		t.Errorf("a top-level table beside a near wide float must be set whole:\n%s", rendered)
	}
	// Too tall for a page, it is scaled to a whole column and moves on from one the figure shortened.
	for _, cell := range grid.Cells {
		cell.Extra["height_sp"] = int64(23_000_000)
	}
	rendered = typstinline.Table(e.ctx, env, grid)
	if !strings.HasPrefix(rendered, "#ltd-float(648pt, placement: none)[#block(breakable: false)[#layout(") || strings.Contains(rendered, "size.height") {
		t.Errorf("a tall top-level table must take the room of a whole column:\n%s", rendered)
	}
}

// holdsTable finds a grid span at or under the float, and nothing else: a figure
// holding only an image does not hold a table, however well its ids are known,
// so floatOrder does not mark it table-bearing (T46 round 5). Whether it counts
// as a neighbour is by parent scope alone (below).
func TestHoldsTableFindsOnlyGrids(t *testing.T) {
	var env core.Env
	w, h := int64(40_000_000), int64(10_000_000)
	nodes := map[string]*paperdoc.Node{
		"root":  {ID: "root", Type: "document", Children: []string{"fimg", "ftab", "fnest", "tf"}},
		"fimg":  {ID: "fimg", Type: "figure_float", Children: []string{"imgb"}},
		"imgb":  {ID: "imgb", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image", WidthSP: &w, HeightSP: &h}}},
		"ftab":  {ID: "ftab", Type: "figure_float", Children: []string{"tabb"}},
		"tabb":  {ID: "tabb", Type: "paragraph", Content: []*paperdoc.Span{{Grid: emptyGrid()}}},
		"fnest": {ID: "fnest", Type: "figure_float", Children: []string{"wrap"}},
		"wrap":  {ID: "wrap", Type: "paragraph", Children: []string{"nestb"}},
		"nestb": {ID: "nestb", Type: "paragraph", Content: []*paperdoc.Span{{Grid: emptyGrid()}}},
		"tf":    {ID: "tf", Type: "table_float", Children: []string{"tb"}},
		"tb":    {ID: "tb", Type: "paragraph", Content: []*paperdoc.Span{{Grid: emptyGrid()}}},
	}
	e := headTestExporter(nodes)
	if typstfloats.HoldsTable(e.ctx, nodes["fimg"]) {
		t.Error("a figure float with no table (an image only) must not hold a table")
	}
	if !typstfloats.HoldsTable(e.ctx, nodes["ftab"]) {
		t.Error("a figure wrapping a tabular must hold a table")
	}
	if !typstfloats.HoldsTable(e.ctx, nodes["fnest"]) {
		t.Error("a grid under a nested block must count as held")
	}
	if typstfloats.HoldsTable(e.ctx, nil) {
		t.Error("no float holds no table")
	}
	if typstfloats.HoldsTable(e.ctx, &paperdoc.Node{ID: "gone", Type: "figure_float", Children: []string{"missing"}}) {
		t.Error("a float whose body ids are unknown holds no table, and must not fail")
	}
	items, _ := typstfloats.FloatOrder(e.ctx, env)
	byBlock := map[string]typstfloats.FloatItem{}
	for _, item := range items {
		byBlock[item.Block] = item
	}
	if byBlock["fimg"].Table {
		t.Error("floatOrder: an image-only figure must not be table-bearing")
	}
	if !byBlock["ftab"].Table || !byBlock["tf"].Table {
		t.Errorf("floatOrder: a figure wrapping a tabular and a table float must be table-bearing: %+v", items)
	}
	// The neighbour consequence is by parent scope, not by holding a table: the
	// image-only wide figure beside the table float still sets its table whole
	// (papers5/1210's wide image figures beside its tables trip the tag builder
	// when those tables break), and giving it a tabular changes nothing there.
	e.ctx.Page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Top: 72, Bottom: 72, Columns: 2, Gutter: 12, Derived: true}
	env.TableFloat = nodes["tf"]
	if !strings.Contains(typstfloats.WideFloatOptions(e.ctx, nodes["fimg"]), "parent") {
		t.Fatal("the fixture figure must span the columns")
	}
	if !typstfloats.ParentFloated(e.ctx, env) {
		t.Error("an image-only wide figure beside the table's float must set its table whole")
	}
	nodes["imgb"].Content = append(nodes["imgb"].Content, &paperdoc.Span{Grid: emptyGrid()})
	installUnits(e.ctx)
	if !typstfloats.ParentFloated(e.ctx, env) {
		t.Error("a wide figure wrapping a tabular beside the table's float must set its table whole")
	}
}

// A float with no recorded height consumes none of the reach: intervening floats
// whose spans record no height, and a wide candidate recording none itself, leave
// the page's worth of recorded height untouched, so the candidate still counts
// (the reach errs towards counting a parent float; T46 round 5).
func TestParentReachAcrossFloatsWithNoRecordedHeight(t *testing.T) {
	var env core.Env
	w := int64(40_000_000)
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"w", "m1", "m2", "m3", "t"}},
		// Wide by its image's width, but the image records no height and the grid span none either.
		"w":  {ID: "w", Type: "figure_float", Children: []string{"wb"}},
		"wb": {ID: "wb", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image", WidthSP: &w}, {Grid: emptyGrid()}}},
		"t":  {ID: "t", Type: "table_float", Children: []string{"tb"}},
		"tb": {ID: "tb", Type: "paragraph", Content: []*paperdoc.Span{{Grid: emptyGrid()}}},
	}
	for _, id := range []string{"m1", "m2", "m3"} {
		nodes[id] = &paperdoc.Node{ID: id, Type: "figure_float", Children: []string{id + "b"}}
		nodes[id+"b"] = &paperdoc.Node{ID: id + "b", Type: "paragraph",
			Content: []*paperdoc.Span{{Type: "text", Text: new("x")}}}
	}
	e := headTestExporter(nodes)
	e.ctx.Page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Top: 72, Bottom: 72, Columns: 2, Gutter: 12, Derived: true}
	for _, id := range []string{"w", "m1", "m2", "m3"} {
		if got := typstfloats.FloatRecordedHeight(e.ctx, id); got != 0 {
			t.Fatalf("%s recorded height = %v, want 0 (the fixture records none)", id, got)
		}
	}
	if !strings.Contains(typstfloats.WideFloatOptions(e.ctx, nodes["w"]), "parent") {
		t.Fatal("the fixture wide float must span the columns")
	}
	env.TableFloat = nodes["t"]
	neighbours := typstfloats.ParentNeighbours(e.ctx, env, "t", "")
	if len(neighbours) != 1 || neighbours[0].ID != "w" {
		t.Fatalf("neighbours across unmeasured floats = %v, want only the wide float", neighbours)
	}
	if !typstfloats.ParentFloated(e.ctx, env) {
		t.Error("a wide float across floats with no recorded height must still set the table whole")
	}
}

// Two tables in one float are each set whole beside a parent neighbour, their
// recorded heights sum in the float's height, and the float's caption reserve is
// kept once for the float, not once per table (T46 round 5).
func TestTwoTablesInOneFloatAreEachSetWholeWithOneCaptionReserve(t *testing.T) {
	var env core.Env
	first, second := tallTestGrid("a", "b"), tallTestGrid("e", "f")
	w, h := int64(40_000_000), int64(10_000_000)
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"wf", "tf"}},
		"wf":   {ID: "wf", Type: "figure_float", Children: []string{"wb"}},
		"wb": {ID: "wb", Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "image", WidthSP: &w, HeightSP: &h}, {Grid: emptyGrid()}}},
		"tf": {ID: "tf", Type: "table_float", Children: []string{"tb", "cap"}},
		"tb": {ID: "tb", Type: "paragraph", Content: []*paperdoc.Span{
			{Grid: first}, {Grid: second}}},
		"cap": {ID: "cap", Type: "float_caption"},
	}
	e := headTestExporter(nodes)
	e.ctx.Page = pagesetup.PageSetup{Width: 612, Height: 792, Left: 49, Right: 49, Top: 72, Bottom: 72, Columns: 2, Gutter: 12, Derived: true, TextSize: 10}
	env.TableFloat = nodes["tf"]
	if !typstfloats.HoldsTable(e.ctx, nodes["tf"]) {
		t.Fatal("a float holding two tabulars must hold a table")
	}
	wantHeight := 12 + typsttables.TableModelHeight(first) + typsttables.TableModelHeight(second)
	if got := typstfloats.FloatRecordedHeight(e.ctx, "tf"); got < wantHeight-0.01 || got > wantHeight+0.01 {
		t.Errorf("two tables' recorded height = %v, want both grids plus the caption line (%v)", got, wantHeight)
	}
	if got := typstfloats.WholeTableReserve(e.ctx, env); got != 12 {
		t.Errorf("reserve = %v, want the float's one caption line (12), not one per table", got)
	}
	if !typstfloats.ParentFloated(e.ctx, env) {
		t.Fatal("the wide neighbour must set the float's tables whole")
	}
	for name, grid := range map[string]*paperdoc.Grid{"first": first, "second": second} {
		rendered := typstinline.Table(e.ctx, env, grid)
		if !strings.HasPrefix(rendered, "#block(breakable: false)[") {
			t.Errorf("the %s table in a float with two tables was not set whole beside the wide float:\n%s", name, rendered)
		}
	}
}
