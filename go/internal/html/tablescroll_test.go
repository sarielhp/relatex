package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// The scroll box has room for the rules outside the table on each side. Pixels of rules on the
// table's edge are taken back by its margins; the distance of a rule clear of the rows is kept.
func TestScrollBoxHoldsTheOuterRules(t *testing.T) {
	const line = 26_214
	scale := htmlkit.NewTableScale(655_360)
	hlines, booktabs := outerRules{}, outerRules{}
	hlines.add(scale, "top", -line/2, line, "")
	hlines.add(scale, "bottom", -line/2, line, "")
	hlines.add(scale, "left", 0, line, "")
	booktabs.add(scale, "top", -245_760, 52_430, "") // .375 of the body size above the first row
	around := outerRules{}
	around.hold(booktabs)
	for _, test := range []struct {
		name  string
		rules outerRules
		want  string
	}{
		{"no rules", outerRules{}, `<div class="table-scroll">T</div>`},
		{"hlines", hlines, `<div class="table-scroll" style="position:relative;top:2px;padding:2px 0 calc(0.25rem + 2px) 2px;margin:-4px 0 0 -2px">T</div>`},
		{"toprule", booktabs, `<div class="table-scroll" style="position:relative;top:0;padding:calc(0.375rem + 2px) 0 calc(0.25rem + 0px) 0;margin:-2px 0 0 0">T</div>`},
		{"around a nested toprule", around, `<div class="table-scroll" style="position:relative;top:0;padding:2px 0 calc(0.25rem + 0px) 0;margin:-2px 0 0 0">T</div>`},
	} {
		if got := test.rules.scrollWrap("T"); got != test.want {
			t.Errorf("%s: %s, want %s", test.name, got, test.want)
		}
	}
}

// A caption that stands out at the left of its table has room for it in the scroll box, which does not scroll to what lies before its start.
func TestTableHasRoomForTextThatStandsOutAtTheLeft(t *testing.T) {
	grid := tablefixture.Grid([][]tablefixture.Cell{{{Text: "a caption wider than the table"}}, {{Text: "a"}}}, nil)
	fragment := asMap(listOf(grid["native_fragments"])[0])
	row := asMap(listOf(fragment["rows"])[0])
	entry := asMap(listOf(row["cells"])[0])
	entry["left"], entry["width"], row["origin_sp"] = int64(0), int64(6553600), []any{int64(0), int64(0)}
	for _, value := range listOf(grid["cells"]) {
		asMap(value)["wrap"] = false
	}
	page := testPaper(nil, nil).richTableSpan(testSpan(tableSpan("t", grid)))
	if strings.Contains(page, "--out:") {
		t.Errorf("a table without such text has room for it: %s", page)
	}
	fragment["glyphs"] = []any{map[string]any{"cell": entry["cell"], "baseline_sp": []any{int64(-655360), int64(0)},
		"width_sp": int64(6553600 + 2*655360)}}
	page = testPaper(nil, nil).richTableSpan(testSpan(tableSpan("t", grid)))
	if !strings.Contains(page, `style="margin:0 -1rem"`) || !strings.Contains(page, "--out:1rem;--wide:") {
		t.Errorf("the table has no room for the text at its left: %s", page)
	}
}
