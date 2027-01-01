package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// The columns of a table take their widths from what they hold, the printed width at least; Markdown's tables keep the printed one.
func TestColumnsGrowWithTheirEntries(t *testing.T) {
	grid := tablefixture.Grid([][]tablefixture.Cell{{{Text: "across", Colspan: 2}}, {{Text: "a"}, {Text: "b"}}}, nil)
	page := testPaper(nil, nil).richTableSpan(testSpan(tableSpan("t", grid)))
	for part, want := range map[string]int{
		"width:max-content;border-collapse:collapse;border-spacing:0;table-layout:auto;": 1,
		"border:0;width:": 1, "min-width:0": 0, "<col data-width-sp": 2,
	} {
		if got := strings.Count(page, part); got != want {
			t.Errorf("%s: %d, want %d in %s", part, got, want, page)
		}
	}
	paper := testPaper(nil, nil)
	paper.PixelTables()
	if page := paper.richTableSpan(testSpan(tableSpan("t", grid))); !strings.Contains(page, "table-layout:fixed;") || strings.Contains(page, "max-content") {
		t.Errorf("a table of Markdown: %s", page)
	}
}

// tallRowGrid is a row with its baseline 1.5 em below its top.
func tallRowGrid(cells ...tablefixture.Cell) map[string]any {
	grid := tablefixture.Grid([][]tablefixture.Cell{cells}, nil)
	fragment := asMap(listOf(grid["native_fragments"])[0])
	row := asMap(listOf(fragment["rows"])[0])
	row["height"], row["depth"] = int64(983_040), int64(471_864)
	top, _ := numberOf(listOf(row["origin_sp"])[1])
	base := int64(top) + 983_040
	glyphs := []any{}
	for _, entry := range listOf(row["cells"]) {
		glyphs = append(glyphs, map[string]any{"cell": asMap(entry)["cell"], "baseline_sp": []any{int64(0), base}, "size_sp": int64(655_360)})
	}
	fragment["glyphs"] = glyphs
	return grid
}

func TestALineOfAHighRowIsLoweredToItsBaseline(t *testing.T) {
	page := testPaper(nil, nil).richTableSpan(testSpan(tableSpan("t", tallRowGrid(tablefixture.Cell{Text: "a"}, tablefixture.Cell{Text: "b"}))))
	if got := strings.Count(page, `<div data-cell-content data-lead="line"`); got != 2 {
		t.Errorf("%d lines are lowered: %s", got, page)
	}
	if got := strings.Count(page, ";--lead:1.5rem"); got != 2 {
		t.Errorf("%d lines have the printed place: %s", got, page)
	}
}

// The space TeX read before a paragraph of a cell is not printed.
func TestAParagraphOfACellBeginsWithoutASpace(t *testing.T) {
	p := &Paper{doc: &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"p1": {ID: "p1", Type: "cell_paragraph", Range: []int64{0, 1}}, "p2": {ID: "p2", Type: "cell_paragraph", Range: []int64{1, 2}},
	}}}
	cell := &paperdoc.Cell{Children: []string{"p1", "p2"}, Content: []*paperdoc.Span{{Type: "text", Text: new("First")}, {Type: "text", Text: new(" Second")}}}
	shown := p.cellBlocks(cell)
	if !strings.Contains(shown, `id="p1" style="margin:0">`) || !strings.Contains(shown, `id="p2" style="margin:0;white-space:normal">`) {
		t.Errorf("the paragraphs are %s", shown)
	}
}

// A cell whose text begins a \quad behind the edge of its column stands so on the page; the space a formula begins with is in the formula.
func TestACellKeepsTheSpaceSetBeforeItsText(t *testing.T) {
	grid := tablefixture.Grid([][]tablefixture.Cell{{{Text: "wide enough"}, {Text: "b"}}}, nil)
	fragment := asMap(listOf(grid["native_fragments"])[0])
	row := asMap(listOf(fragment["rows"])[0])
	entry := asMap(listOf(row["cells"])[0])
	origin, _ := numberOf(listOf(row["origin_sp"])[0])
	start, _ := numberOf(entry["left"])
	entry["width"] = int64(2_000_000)
	fragment["glyphs"] = []any{map[string]any{"cell": entry["cell"], "size_sp": int64(655_360), "width_sp": int64(65_536),
		"baseline_sp": []any{int64(origin + start + 655_360), int64(0)}}}
	page := testPaper(nil, nil).richTableSpan(testSpan(tableSpan("t", grid)))
	if got := strings.Count(page, "box-sizing:border-box;padding-left:1rem"); got != 1 {
		t.Errorf("%d cells keep their space: %s", got, page)
	}
	for mathml, want := range map[string]bool{
		`<math id="a"><semantics><mrow><mspace width="12pt"/><mi>x</mi></mrow></semantics></math>`: true,
		`<math id="a"><mrow><mphantom><mn>0</mn></mphantom><mn>4</mn></mrow></math>`:               true,
		`<math id="a"><mrow><mi>x</mi><mspace width="12pt"/></mrow></math>`:                        false,
	} {
		if startSpace.MatchString(mathml) != want {
			t.Errorf("a formula that begins with a space, %v: %s", want, mathml)
		}
	}
}

// A text that stands out of its cell is moved by the space before it, which gives its column no width (books/0003).
func TestATextOutsideItsCellIsMoved(t *testing.T) {
	scale := testPaper(nil, nil).tableScale()
	for _, test := range []struct {
		alignment string
		indent    tablemodel.CellIndent
		want      string
	}{
		{"l", tablemodel.CellIndent{Left: 786_432}, ";position:relative;left:" + scale.Length(786_432)},
		{"c", tablemodel.CellIndent{Left: 786_432}, ";position:relative;left:" + scale.Length(393_216)},
		{"r", tablemodel.CellIndent{Right: 786_432}, ";position:relative;right:" + scale.Length(786_432)},
		{"l", tablemodel.CellIndent{}, ""},
	} {
		if got := movedText(scale, test.indent, map[string]any{"alignment": test.alignment}); got != test.want {
			t.Errorf("%s %+v: %q, want %q", test.alignment, test.indent, got, test.want)
		}
	}
}
