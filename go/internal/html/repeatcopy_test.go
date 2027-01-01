package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// repeatedHeadGrid is a longtable whose head row (a formula and a text cell) is printed on each
// page's fragment: rows [0 1] on page 1, [0 2] on page 2 (papers2/0351 Table 1).
func repeatedHeadGrid(pages ...[]int) map[string]any {
	grid := tablefixture.Grid([][]tablefixture.Cell{
		{{Math: true}, {Text: "Name"}}, {{Text: "a"}, {Text: "b"}}, {{Text: "c"}, {Text: "d"}},
	}, nil)
	natives := listOf(asMap(listOf(grid["native_fragments"])[0])["rows"])
	fragments := []any{}
	for page, rows := range pages {
		printed := []any{}
		for _, row := range rows {
			printed = append(printed, natives[row])
		}
		fragments = append(fragments, map[string]any{"page": int64(page + 1), "rows": printed, "rules": []any{}})
	}
	grid["native_fragments"] = fragments
	return grid
}

func repeatedHeadNodes() map[string]any {
	return map[string]any{"n-fixture-0-0": map[string]any{"id": "n-fixture-0-0", "type": "math",
		"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>n</mi><mi>down</mi></msub></math>`, "children": []any{}}}
}

// A head row printed again on a later page (a display row's occurrence past the first) shows its
// formula without an id: each anchor is on the page once, at the row's first print (regression:
// papers2/0351 "Browser changed or duplicated anchors" once its longtable* became a grid).
func TestRepeatedRowFormulaHasOneAnchor(t *testing.T) {
	page := testPaper(nil, repeatedHeadNodes()).richTableSpan(testSpan(tableSpan("t", repeatedHeadGrid([]int{0, 1}, []int{0, 2}))))
	if count := strings.Count(page, "<math"); count != 2 {
		t.Fatalf("formulas shown = %d, want 2 (the head on each page)", count)
	}
	if count := strings.Count(page, "id='n-fixture-0-0'"); count != 1 {
		t.Errorf("formula anchors = %d, want 1", count)
	}
	// The copy names the formula it copies, so the browser reads the head's two prints as one cell.
	if count := strings.Count(page, `<span data-repeat-of="n-fixture-0-0" data-kind="math">`); count != 1 {
		t.Errorf("copies naming their formula = %d, want 1", count)
	}
	first, repeat := strings.Index(page, `data-occurrence="0"`), strings.Index(page, `data-occurrence="1"`)
	if anchor := strings.Index(page, "id='n-fixture-0-0'"); anchor < first || anchor > repeat {
		t.Errorf("the anchor is not in the head's first print")
	}
}

// A table printed on one page shows every formula once, with its id.
func TestUnrepeatedRowFormulaKeepsItsAnchor(t *testing.T) {
	page := testPaper(nil, repeatedHeadNodes()).richTableSpan(testSpan(tableSpan("t", repeatedHeadGrid([]int{0, 1, 2}))))
	if strings.Count(page, "<math") != 1 || strings.Count(page, "id='n-fixture-0-0'") != 1 || strings.Contains(page, "data-repeat-of") {
		t.Errorf("a single print lost its formula's anchor")
	}
}

func TestRepeatedRowNoteHasOneReturnTarget(t *testing.T) {
	for _, pages := range [][][]int{{{0, 1, 2}}, {{0, 1}, {0, 2}}} {
		grid := repeatedHeadGrid(pages...)
		cell := asMap(listOf(grid["cells"])[1])
		cell["content"] = append(listOf(cell["content"]), map[string]any{
			"type": "note_reference", "callsite": "c1", "target": "n1", "text": "1",
		})
		paper := testPaper(nil, repeatedHeadNodes())
		page := paper.richTableSpan(testSpan(tableSpan("t", grid)))
		note := testNode(map[string]any{"type": "note", "number": "1", "labels": []any{}, "callsites": []any{map[string]any{"id": "c1"}}})
		page += paper.noteNode("n1", note)
		for part, want := range map[string]int{
			`id="c1"`: 1, `href="#c1"`: 1, `href="#n1"`: len(pages),
			`role="doc-noteref"`: len(pages), `data-repeat-of="c1"`: len(pages) - 1,
		} {
			if got := strings.Count(page, part); got != want {
				t.Errorf("%d pages: %s occurs %d times, want %d", len(pages), part, got, want)
			}
		}
		if len(pages) > 1 && strings.Index(page, `id="c1"`) > strings.Index(page, `data-occurrence="1"`) {
			t.Error("footnote link should return to the first print")
		}
	}
}

func TestRepeatedPictureSharesOnlyTheDescription(t *testing.T) {
	for _, inline := range []bool{false, true} {
		img := figure("plot.pdf", "10")
		if inline {
			img.span["source"] = "rendered/plot.pdf"
			fetchMap(img.asset, "representations")["html"] = mediamodel.Encoded([]byte(labelledCrop), "image/svg+xml")
		}
		img.span["alt"], img.span["long_description"], img.span["description_details"] = "Trend", "Falls", "One step"
		doc := figurePaper(img)
		grid := repeatedHeadGrid([]int{0, 1}, []int{0, 2}, []int{0})
		asMap(listOf(grid["cells"])[1])["content"] = fetchList(fetchMap(fetchMap(doc, "nodes"), "n-0"), "content")
		p := testPaper(doc, repeatedHeadNodes())
		p.figures, _ = figures.Plan("../../..", doc)
		page := p.withLongDescriptions(func() string { return p.richTableSpan(testSpan(tableSpan("t", grid))) })
		for part, count := range map[string]int{
			`id="n-0-image"`: 1, `id="n-0-image-print-2"`: 1, `id="n-0-image-print-3"`: 1,
			`id="n-0-image-summary"`: 1, `id="n-0-image-more"`: 1,
			`id="n-0-image-description"`: 1, `id="n-0-image-details"`: 1,
			`aria-describedby="n-0-image-description" aria-details="n-0-image-details"`: 3,
		} {
			if got := strings.Count(page, part); got != count {
				t.Errorf("inline %t: %s occurs %d times, want %d", inline, part, got, count)
			}
		}
		if inline && (strings.Count(page, `id="n-0-image-font_1_1"`) != 1 ||
			!strings.Contains(page, `xlink:href="#n-0-image-print-3-font_1_1"`)) {
			t.Error("a printed SVG reused the first one's fragment IDs")
		}
	}
}

// A table nested in a head row printed twice records its row once per print: each printed head
// shows it once, the first under the table's id, the copy naming it.
func TestNestedTableInRepeatedHeadShowsItsRowsOncePerPrint(t *testing.T) {
	nested := tablefixture.Grid([][]tablefixture.Cell{{{Text: "Inner"}}}, nil)
	row := listOf(asMap(listOf(nested["native_fragments"])[0])["rows"])
	nested["native_fragments"] = []any{
		map[string]any{"page": int64(1), "rows": row, "rules": []any{}},
		map[string]any{"page": int64(2), "rows": row, "rules": []any{}},
	}
	outer := repeatedHeadGrid([]int{0, 1}, []int{0, 2})
	asMap(listOf(outer["cells"])[0])["content"] = []any{tableSpan("inner", nested)}
	page := testPaper(nil, repeatedHeadNodes()).richTableSpan(testSpan(tableSpan("t", outer)))
	for part, want := range map[string]int{">Inner<": 2, ` id="inner"`: 1, `data-repeat-of="inner"`: 1} {
		if got := strings.Count(page, part); got != want {
			t.Errorf("%s: %d, want %d", part, got, want)
		}
	}
}

// A nested table whose records do not give each print its rows is written once, in the first
// print, and the copy marks what it leaves out: nothing is shown twice and the export goes on.
func TestNestedTableWithoutOneRecordPerPrintIsWrittenOnce(t *testing.T) {
	nested := tablefixture.Grid([][]tablefixture.Cell{{{Text: "Inner"}}}, nil)
	row := listOf(asMap(listOf(nested["native_fragments"])[0])["rows"])
	nested["native_fragments"] = []any{
		map[string]any{"page": int64(1), "rows": row, "rules": []any{}},
		map[string]any{"page": int64(3), "rows": row, "rules": []any{}},
	}
	outer := repeatedHeadGrid([]int{0, 1}, []int{0, 2})
	asMap(listOf(outer["cells"])[0])["content"] = []any{tableSpan("inner", nested)}
	page := testPaper(nil, repeatedHeadNodes()).richTableSpan(testSpan(tableSpan("t", outer)))
	for part, want := range map[string]int{">Inner<": 1, ` id="inner"`: 1, "data-repeat-of": 0, `data-omitted-table="inner"`: 1} {
		if got := strings.Count(page, part); got != want {
			t.Errorf("%s: %d, want %d", part, got, want)
		}
	}
}

// The blocks of a cell (a paragraph, a list, a nested table) have their ids in the row's first print; a copy names them.
func TestCellBlocksOfARepeatedRowHaveOneAnchor(t *testing.T) {
	p := &Paper{doc: &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"p1": {ID: "p1", Type: "cell_paragraph", Range: []int64{0, 1}},
	}}}
	cell := &paperdoc.Cell{Children: []string{"p1"}, Content: []*paperdoc.Span{{Type: "text", Text: new("First")}}}
	if shown := p.cellBlocks(cell); !strings.Contains(shown, `<p data-cell-block="paragraph" id="p1"`) {
		t.Errorf("the first print has no anchor: %s", shown)
	}
	p.repeatCopy = true
	if shown := p.cellBlocks(cell); strings.Contains(shown, ` id="`) || !strings.Contains(shown, `data-repeat-of="p1"`) {
		t.Errorf("a copy repeats the anchor: %s", shown)
	}
}
