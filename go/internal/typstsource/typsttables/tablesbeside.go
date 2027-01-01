package typsttables

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// RoomsBeside are the widths that tables printed side by side take of the line, in the proportions the model records, when together they are
// wider than it: LaTeX fitted them with one \resizebox around all (books/0004, Table 15.1), and each at its own size ran into the next.
// Nil when they fit, or when one of them has no recorded width.
func RoomsBeside(ctx *core.Ctx, env core.Env, grids []*paperdoc.Grid, gutter float64) []float64 {
	rooms, total := make([]float64, len(grids)), 0.0
	for index, grid := range grids {
		rooms[index] = recordedWidthPt(grid)
		if rooms[index] <= 0 {
			return nil
		}
		total += rooms[index]
	}
	line := tableRoom(ctx, env) - float64(gutter*float64(len(grids)-1))
	if len(grids) < 2 || total <= line || line <= 0 {
		return nil
	}
	for index := range rooms {
		rooms[index] *= line / total
	}
	return rooms
}
