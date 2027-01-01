package typsttables

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// Table is the markup alone of a grid.
func Table(ctx *core.Ctx, env core.Env, grid *paperdoc.Grid) string {
	markup, _ := Write(ctx, env, grid)
	return markup
}

// A box around several lines cannot be drawn in the cell's text: the cell is named for the loss. A box around a word is
// drawn, and nothing is lost.
func TestWriteNamesTheCellsThatLoseABox(t *testing.T) {
	word := paintedGrid([]any{paintedRule("#ffff00", 2, 0, 21, 10, 4)}, wordGlyphs(1, 5, 10, "x"))
	lines := paintedGrid([]any{paintedRule("#ffff00", 2, 0, 21, 10, 10)}, append(wordGlyphs(1, 5, 4, "abc"), wordGlyphs(1, 5, 16, "def")...))
	for name, trial := range map[string]struct {
		fragment map[string]any
		want     []string
	}{
		"a word": {word, nil}, "several lines": {lines, []string{"first"}},
	} {
		grid := insetGrid(2)
		grid.Extra["native_fragments"] = []any{trial.fragment}
		for column, id := range []string{"first", "second"} {
			cell := insetCell(0, column, 1, 550500, 235932, 393216)
			cell.ID, cell.Extra["source_cell"] = &id, int64(column+1)
			grid.Cells = append(grid.Cells, cell)
		}
		if _, lost := Write(sizeCtx(sizeDoc()), core.Env{}, grid); !slices.Equal(lost, trial.want) {
			t.Errorf("%s: lost %q, want %q", name, lost, trial.want)
		}
	}
}
