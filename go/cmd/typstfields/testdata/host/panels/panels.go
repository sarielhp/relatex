package panels

import "example/core"

type carrier struct{ host core.Renderer }

func (c *carrier) use(name string) string {
	return c.host.Read(name)
}

type unrelated struct{}

func (u *unrelated) Render(env core.Env) string { return "" }

func (u *unrelated) Own(id string) int { return 0 }

func use(ctx *core.Ctx, env core.Env, host core.Renderer, obj *unrelated) string {
	_ = ctx.Renderer().Read("direct")
	_ = ctx.Render(env)
	_ = ctx.Forward("via")
	_ = host.Inline(env)
	local := ctx.Renderer()
	_ = local.Nested(func() string { return "" })
	_ = obj.Render(env)
	_ = obj.Own("unrelated")
	_ = (&carrier{host: host}).use("field")
	return ""
}
