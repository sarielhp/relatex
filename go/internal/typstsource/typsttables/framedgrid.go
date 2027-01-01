package typsttables

import (
	"cmp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// framedGrid is a cell that holds one table of its own with a frame around it or a ground behind it (\fbox{\begin{tabular}…}):
// the frame's record names no letters, since those in it are the inner table's, and it would stand empty beside the table.
func (geometry *tableGeometry) framedGrid(ctx *core.Ctx, env core.Env, cell *paperdoc.Cell, boxes []paintedBox) (string, bool) {
	grid := loneGrid(cell)
	if grid == nil || len(boxes) != 1 || boxes[0].on != "" || boxes[0].line == 0 && boxes[0].color == "" {
		return "", false
	}
	box := boxes[0]
	pad := (box.right - box.left - spNumber(grid.Extra["width_sp"])) / 2
	if pad < 0 || pad > (box.bottom-box.top)/2 {
		return "", false
	}
	env.Ground = cmp.Or(box.color, env.Ground)
	args := append(geometry.boxPaint(box), "inset: "+insetLength(float64(spPoints(pad)*geometry.scale)))
	return "#box(" + strings.Join(args, ", ") + ")[" + cellText(ctx, env, cell) + "]", true
}

// loneGrid is the table a cell holds and nothing else but spaces, nil for any other cell.
func loneGrid(cell *paperdoc.Cell) *paperdoc.Grid {
	if len(cell.Children) > 0 {
		return nil
	}
	spans := slices.DeleteFunc(slices.Clone(cell.Content), func(span *paperdoc.Span) bool {
		return span == nil || span.Type == "text" && text.Strip(text.PtrText(span.Text)) == ""
	})
	if len(spans) != 1 || spans[0].Type != "table_grid" {
		return nil
	}
	return spans[0].Grid
}
