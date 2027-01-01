package html

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// Each row's height is its distance between the row edges snapped to a layout unit (1/64 px, 1/1024 rem), as the
// columns' widths are: rows rounded one by one lost up to 1/128 px each, and a cell spanning four
// rows of 1_310_727 sp (26.567 px) showed 106.25 px for 106.2682 (papers6/0290, "Browser shrank a
// native cell row/span" once its tblr tables became grids).
func TestSpannedRowsKeepTheirHeight(t *testing.T) {
	const row = 1_310_727
	grid := tablefixture.Grid([][]tablefixture.Cell{
		{{Text: "A", Rowspan: 4}, {Text: "a"}}, {{Text: "b"}}, {{Text: "c"}}, {{Text: "d"}},
	}, nil)
	for _, value := range listOf(asMap(listOf(grid["native_fragments"])[0])["rows"]) {
		native := asMap(value)
		native["height"], native["depth"] = int64(row-200_000), int64(200_000)
	}
	page := testPaper(nil, nil).richTableSpan(testSpan(tableSpan("t", grid)))
	total, rows := 0.0, 0
	for _, match := range regexp.MustCompile(`<tr [^>]*style="height:([0-9.]+)rem"`).FindAllStringSubmatch(page, -1) {
		value, err := strconv.ParseFloat(match[1], 64)
		if err != nil {
			t.Fatal(err)
		}
		total, rows = total+value, rows+1
	}
	native := 4 * row / 655_360.0
	if rows != 4 || total+1.0/1024 < native {
		t.Errorf("%d rows add up to %.4f rem for the span's %.4f", rows, total, native)
	}
}
