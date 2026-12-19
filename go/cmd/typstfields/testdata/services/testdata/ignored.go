package ignored

import "example/core"

func use(ctx *core.Ctx) {
	ctx.Widths.MiniRef = 2
	ctx.Counters.Next()
}
