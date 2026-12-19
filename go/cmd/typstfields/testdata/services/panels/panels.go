package panels

import "example/core"

func use(ctx *core.Ctx) {
	ctx.Labels.Set("a", "b")
	ctx.Widths.MiniRef = 1
	_ = ctx.Counters.Peek()
	_ = ctx.Counters.Copy()
}
