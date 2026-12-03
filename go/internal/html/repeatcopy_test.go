package html

import (
	"strings"
	"testing"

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
