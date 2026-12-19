package panels

import "example/core"

func useInTest(ctx *core.Ctx) {
	ctx.Counters.Next()
}
