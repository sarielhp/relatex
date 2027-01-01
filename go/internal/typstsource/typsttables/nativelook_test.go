package typsttables

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

const pointSP = 65536.0

func nativeRow(row, top, height float64) map[string]any {
	return map[string]any{"row": row, "origin_sp": []any{0.0, top * pointSP}, "height": height * pointSP, "depth": 0.0}
}

func nativeRule(top, width, height float64) map[string]any {
	return map[string]any{"rect_sp": []any{0.0, top * pointSP, width * pointSP, height * pointSP}}
}

func nativeGrid(fragments ...any) *paperdoc.Grid {
	return &paperdoc.Grid{Extra: map[string]any{"native_fragments": fragments}}
}

// The space between a row and the rule next to it is the row's; between two rows with no rule it is the lower one's; a
// fill behind a cell is no rule.
func TestRecordedRowSpaces(t *testing.T) {
	spaces := recordedRowSpaces(nativeGrid(map[string]any{
		"rows": []any{nativeRow(0, 100, 10), nativeRow(1, 116, 10), nativeRow(2, 130, 10)},
		"rules": []any{nativeRule(96, 200, 1), nativeRule(112, 200, 0.5), nativeRule(112, 200, 12),
			map[string]any{"rect_sp": []any{0.0, 127 * pointSP, 20 * pointSP, 0.4 * pointSP}, "math": true}},
	}))
	want := map[int]rowSpace{0: {above: 3, below: 2}, 1: {above: 3.5}, 2: {above: 4}}
	for row, space := range want {
		if spaces[row] != space {
			t.Errorf("row %d has space %+v, want %+v", row, spaces[row], space)
		}
	}
}

// An empty row the next one was moved up over (\[-12pt]) is as high as the way to that row.
func TestRowBoxOfAnOverlappedRow(t *testing.T) {
	spaces := recordedRowSpaces(nativeGrid(map[string]any{"rows": []any{nativeRow(0, 100, 14), nativeRow(1, 102, 14), nativeRow(2, 116, 14)}}))
	geometry := &tableGeometry{scale: 1, spaces: spaces, rows: map[int]rowMetrics{0: {total: 14}, 1: {total: 14}}}
	if first, second := geometry.rowBox(0), geometry.rowBox(1); first != "#box(height: 2pt)" || second != "#box(height: 14pt)" {
		t.Errorf("row boxes = %q, %q, want 2pt and 14pt", first, second)
	}
}

// A cell whose text stands otherwise than most of the table is turned; a table turned whole has no turned cell but the
// ones turned in it.
func TestRecordedTurns(t *testing.T) {
	up := []any{0.0, 1.0, -1.0, 0.0, 0.0, 0.0}
	glyph := func(cell float64, transform ...any) map[string]any {
		record := map[string]any{"cell": cell}
		if transform != nil {
			record["transform"] = transform
		}
		return record
	}
	level := recordedTurns(nativeGrid(map[string]any{"glyphs": []any{glyph(1, up), glyph(1, up), glyph(2), glyph(2), glyph(3)}}))
	if len(level) != 1 || level[1] != 90 {
		t.Errorf("turns = %v, want cell 1 at 90", level)
	}
	sideways := recordedTurns(nativeGrid(map[string]any{"glyphs": []any{glyph(1, up), glyph(2, up), glyph(3, up, []any{0.5, 0.866, -0.866, 0.5, 0.0, 0.0})}}))
	if len(sideways) != 1 || sideways[3] != 60 {
		t.Errorf("turns in a sideways table = %v, want cell 3 at 60", sideways)
	}
	// Every text turned, but each by a matrix of its own: names beside pictures, in a level table (papers3/0615).
	other := []any{0.0, 1.0, -1.0, 0.0, 40.0, 0.0}
	if names := recordedTurns(nativeGrid(map[string]any{"glyphs": []any{glyph(1, up), glyph(1, up), glyph(2, other)}})); len(names) != 2 || names[2] != 90 {
		t.Errorf("turned names of a level table = %v, want both at 90", names)
	}
	if long := recordedTurns(nativeGrid(map[string]any{"glyphs": []any{glyph(1, up), glyph(1, up), glyph(2)}})); len(long) != 1 || long[1] != 90 {
		t.Errorf("turns of one long name beside a level text = %v, want cell 1 at 90", long)
	}
	// The text of a column template (@{=}) is of no cell (papers3/0655).
	template := map[string]any{"transform": []any{up}}
	if turns := recordedTurns(nativeGrid(map[string]any{"glyphs": []any{glyph(1), template, template}})); len(turns) != 0 {
		t.Errorf("turns beside a column template = %v, want none", turns)
	}
}

// A table with no row of one line takes its strut from the distance of its lines.
func TestStrutOfLines(t *testing.T) {
	grid := nativeGrid(map[string]any{"glyphs": []any{
		map[string]any{"cell": 1.0, "baseline_sp": []any{0.0, 10 * pointSP}},
		map[string]any{"cell": 1.0, "baseline_sp": []any{0.0, 13 * pointSP}},
		map[string]any{"cell": 1.0, "baseline_sp": []any{0.0, 22 * pointSP}},
		map[string]any{"cell": 1.0, "baseline_sp": []any{0.0, 34 * pointSP}},
		map[string]any{"cell": 1.0, "baseline_sp": []any{0.0, 46 * pointSP}},
		map[string]any{"baseline_sp": []any{0.0, 52 * pointSP}}, // a column template's
	}})
	pitch := linePitchOf(cellBaselines(grid))
	if pitch != 12 {
		t.Fatalf("line pitch = %v, want 12", pitch)
	}
	height, depth, ok := strutOfLines(map[int]rowMetrics{0: {height: 8.5, depth: 30}, 1: {height: 9, depth: 18}}, pitch)
	if !ok || height != 8.5 || depth != 3.5 {
		t.Errorf("strut = %v, %v, %v, want 8.5, 3.5, true", height, depth, ok)
	}
	if _, _, ok := strutOfLines(map[int]rowMetrics{0: {height: 30, depth: 30}}, pitch); ok {
		t.Error("a row taller than a line gave a strut")
	}
}

// A table in the text of a two-column page that is wider than a column goes across the columns, and one that LaTeX
// broke gets pages of one column; the text's own column holds any other.
func TestWideTableInTheTextLeavesItsColumn(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	ctx.Page = pagesetup.PageSetup{Columns: 2, Width: 612, Height: 792, Left: 54, Right: 54, Top: 72, Bottom: 72, Gutter: 24}
	grid := func(width float64, fragments int) *paperdoc.Grid {
		made := insetGrid(2, insetCell(0, 0, 1, 8*65536, 3*65536, 6*65536), insetCell(0, 1, 1, 8*65536, 3*65536, 6*65536))
		made.Extra["width_sp"] = width * pointSP
		list := make([]any, fragments)
		for index := range list {
			list[index] = map[string]any{}
		}
		made.Extra["native_fragments"] = list
		return made
	}
	for _, trial := range []struct {
		name      string
		width     float64
		fragments int
		env       core.Env
		want      string
	}{
		{"a table of the column's width", 240, 1, core.Env{}, "#block(breakable: false)[#table("},
		{"a table wider than the column", 400, 1, core.Env{}, "#ltd-float(648pt, placement: auto, scope: \"parent\")["},
		{"a wide table that LaTeX broke", 400, 2, core.Env{}, "#page(columns: 1)["},
		{"a wide table in a float across the columns", 400, 2, core.Env{FloatDepth: 1, Wide: true}, "#table("},
		{"a table in a float of its column", 230, 1, core.Env{FloatDepth: 1, FloatWidthPt: 240}, "#block(breakable: false)[#table("},
		{"a wide table that LaTeX shrank to its float", 480, 1, core.Env{FloatDepth: 1, FloatWidthPt: 240}, "#block(breakable: false)[#block[#set text(size: 5pt); #table(\n  columns: (239.1fr, 239.1fr"},
	} {
		if out := Table(ctx, trial.env, grid(trial.width, trial.fragments)); !strings.HasPrefix(out, trial.want) {
			t.Errorf("%s: got %.90q, want the prefix %q", trial.name, out, trial.want)
		}
	}
}

// The authors' table under an untyped title stays there; one after the first section is a table of the text.
func TestTableBeforeTheSectionsIsNotMoved(t *testing.T) {
	grid := &paperdoc.Grid{}
	nodes := map[string]*paperdoc.Node{
		"root":    {ID: "root", Type: "document", Children: []string{"title", "section"}},
		"title":   {ID: "title", Type: "paragraph", Content: []*paperdoc.Span{{Type: "table", Grid: grid}}},
		"section": {ID: "section", Type: "section"},
	}
	ctx := core.New(core.DocFacts{Nodes: nodes, Document: &paperdoc.Document{Root: "root", Nodes: nodes}}, nil)
	if !beforeSections(ctx, grid) || beforeSections(ctx, &paperdoc.Grid{}) {
		t.Error("only the grid before the first section is title matter")
	}
	nodes["root"].Children = []string{"section", "title"}
	if beforeSections(ctx, grid) {
		t.Error("a grid after the first section was read as title matter")
	}
}

// A table of formulas takes its size from the glyphs LaTeX printed; the scripts do not count against it.
func TestTableOfFormulasTakesTheSizeOfItsGlyphs(t *testing.T) {
	glyphs := []any{}
	for range 9 {
		glyphs = append(glyphs, map[string]any{"size_sp": 7 * pointSP}, map[string]any{"size_sp": 7 * pointSP}, map[string]any{"size_sp": 5 * pointSP})
	}
	grid := nativeGrid(map[string]any{"glyphs": glyphs})
	if size, share := nativeTextSP(grid); size != 7*65536 || share != 1 {
		t.Errorf("size = %v at share %v, want 7pt at 1", size, share)
	}
	if size, _ := nativeTextSP(&paperdoc.Grid{}); size != 0 {
		t.Errorf("a grid with no record has size %v", size)
	}
}

// In the one column of a paper LaTeX set in two, a table of formulas as wide as the column is set a little smaller:
// Typst sets its formulas wider than LaTeX, and they do not break (papers5/1407 Table VIII).
func TestTableOfFormulasFitsTheNarrowedColumn(t *testing.T) {
	grid := nativeGrid(map[string]any{"glyphs": []any{map[string]any{"size_sp": 10 * pointSP}}})
	grid.Extra["width_sp"] = 447.0 * 65781.76
	formulas := []*paperdoc.Cell{{Content: []*paperdoc.Span{{Type: "math"}}}}
	ctx := &core.Ctx{Page: pagesetup.PageSetup{Width: 612, Left: 82, Right: 82, Columns: 1, Derived: true}}
	if fit := tableFit(ctx, core.Env{}, grid, formulas, 1); fit != nil {
		t.Errorf("fitted in LaTeX's own column: %+v", fit)
	}
	ctx.Page.Note = "narrowed"
	if fit := tableFit(ctx, core.Env{}, grid, formulas, 1); fit == nil || fit.size < 9.4 || fit.size > 9.6 {
		t.Errorf("fit = %+v, want 9.5pt", fit)
	}
}

// Rows about two lines high or more show no single line, turned heads and rows centred on two lines alike.
func TestRowsOfLines(t *testing.T) {
	rows := map[int]rowMetrics{0: {total: 51.6}, 1: {total: 20}, 2: {total: 16}, 3: {total: 10}}
	if got := rowsOfLines(rows, 10); len(got) != 2 || !got[0] || !got[1] {
		t.Errorf("rows of several lines: %v, want 0 and 1", got)
	}
	if got := rowsOfLines(rows, 0); len(got) != 0 {
		t.Errorf("without a line distance: %v", got)
	}
}
