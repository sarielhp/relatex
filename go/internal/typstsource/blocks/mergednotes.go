package blocks

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/footnotes"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// merges tells whether each display of a group gives its rows one by one, so that the group can be set as one.
func merges(ctx *core.Ctx, group []*paperdoc.Node) bool {
	return !slices.ContainsFunc(group, func(display *paperdoc.Node) bool {
		_, _, _, _, ok := mergedRows(ctx, display)
		return !ok
	})
}

// rowsWithNotes are the cells of a display's rows with its notes: each note is called at the end of the row that prints its mark, or of the
// last row when that is not known.
func rowsWithNotes(ctx *core.Ctx, env core.Env, display *paperdoc.Node, cells [][]string) [][]string {
	for _, span := range display.Content {
		again := footnotes.IsMarkAgain(span)
		if span.Type != "note_reference" && !again || len(cells) == 0 {
			continue
		}
		mark := `"` + strtext.PtrText(span.Text) + `"`
		if !again {
			mark = `"` + core.PrintedMark(ctx.Node(markup.ReqStr(span.Target, "target"))) + `"`
		}
		row := slices.IndexFunc(cells, func(row []string) bool {
			return slices.ContainsFunc(row, func(cell string) bool { return strings.Contains(cell, mark) })
		})
		if row < 0 {
			row = len(cells) - 1
		}
		if len(cells[row]) == 0 {
			continue
		}
		cells = slices.Clone(cells)
		cells[row] = slices.Clone(cells[row])
		cells[row][len(cells[row])-1] += footnotes.OfDisplay(ctx, env, []*paperdoc.Span{span})
	}
	return cells
}
