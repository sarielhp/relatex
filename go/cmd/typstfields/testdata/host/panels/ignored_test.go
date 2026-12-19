package panels

import "example/core"

func ignored(ctx *core.Ctx) int {
	return ctx.Renderer().Own("test-file")
}
