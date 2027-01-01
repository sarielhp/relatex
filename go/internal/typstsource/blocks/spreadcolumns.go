package blocks

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/typstmath"
)

// spreadPairs is how many pairs of columns a group of equations spreads over the line: an align or a flalign with
// equations side by side. LaTeX shares the room of the line out among them; Typst sets them against each other,
// "Y' + 1c = d". 0 for any other group; an alignat has only the spaces its author wrote.
func spreadPairs(group []*paperdoc.Node, counts []int) (pairs int, flush bool) {
	if len(counts) == 0 || group[0].Semantics == nil {
		return 0, false
	}
	environment := strings.TrimSuffix(strtext.PtrText(group[0].Semantics.Environment), "*")
	pairs = (slices.Max(counts) + 1) / 2
	if environment != "align" && environment != "flalign" || pairs < 2 {
		return 0, false
	}
	return pairs, environment == "flalign"
}

// sideBySide tells whether a display that is an alignment by itself has equations side by side in its rows, which the merged form of an
// alignment sets apart (papers4/0875); one with the mark of the end of a proof keeps the form that places the mark,
// and so does one with several lines in a cell (papers6/1383 (19)).
func sideBySide(ctx *core.Ctx, group []*paperdoc.Node) bool {
	if len(group) != 1 || ctx.Qed.Pending() != "" {
		return false
	}
	cells, _, _, _, ok := mergedRows(ctx, group[0])
	counts := make([]int, len(cells))
	for i, row := range cells {
		if slices.ContainsFunc(row, func(cell string) bool { return len(cellLines(cell)) > 1 }) {
			return false
		}
		counts[i] = len(row)
	}
	pairs, _ := spreadPairs(group, counts)
	return ok && pairs > 0
}

// spreadCells puts the room between two pairs of columns before the first cell of each pair but the first.
func spreadCells(cells []string) []string {
	spread := slices.Clone(cells)
	for index := 2; index < len(spread); index += 2 {
		spread[index] = "#h(room) " + spread[index]
	}
	return spread
}

// leftNumberedRows are the rows of such a group with the numbers at the left, in a column of their own: the number, the lead of the first
// pair, and behind the last column the room to the right edge.
func leftNumberedRows(rows, tags []string, counts []int) []string {
	numbered := make([]string, len(rows))
	for i, row := range rows {
		number := ""
		if tags[i] != "" {
			number = tags[i] + " "
		}
		numbered[i] = "& " + number + "#h(lead) & " + row
		if counts[i] == slices.Max(counts) {
			numbered[i] += " #h(pad)"
		}
	}
	return numbered
}

// spreadDisplay is such a group as a call of ltd-spread, which measures the plain formula for the room.
func spreadDisplay(ctx *core.Ctx, rows, plain, tags []string, counts []int, pairs int, flush bool) string {
	options := displayIndent(ctx)
	if flush {
		options = ", flush: true"
	}
	switch numbered := slices.ContainsFunc(tags, func(tag string) bool { return tag != "" }); {
	case numbered && ctx.Page.TagsLeft:
		rows = leftNumberedRows(rows, tags, counts)
		options += ", left: true"
	case numbered:
		rows = numberedRows(rows, tags, counts, false)
	}
	return "#ltd-spread(" + strconv.Itoa(pairs) + ", math.equation(block: true, numbering: none, $ " + typstmath.JoinLines(plain) + " $)" +
		options + ", (lead, room, pad) => [$ " + typstmath.JoinLines(rows) + " $ <ltd-aligned>])"
}
