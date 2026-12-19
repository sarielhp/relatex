package inner

import "example/core"

func use(ctx *core.Ctx) {
	ctx.Labels.Drop("x")
}
