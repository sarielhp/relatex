package typstinline

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/typsttables"
)

// Table writes a grid and declares the coloured boxes that its cells lose.
func Table(ctx *core.Ctx, env core.Env, grid *paperdoc.Grid) string {
	markup, lost := typsttables.Write(ctx, env, grid)
	for _, cell := range lost {
		ctx.Losses.LoseOnce(cell, typsttables.LostBox)
	}
	return markup
}
