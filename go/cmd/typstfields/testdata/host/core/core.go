package core

type Env struct{}

type Renderer interface {
	Render(env Env) string
	Inline(env Env) string
	Read(name string) string
	Nested(render func() string) string
	Own(id string) int
}

type Ctx struct {
	renderer Renderer
}

func (c *Ctx) Render(env Env) string { return c.renderer.Render(env) }

func (c *Ctx) Inline(env Env) string { return c.renderer.Inline(env) }

func (c *Ctx) Forward(name string) string { return c.renderer.Read(name) }

func (c *Ctx) Renderer() Renderer { return c.renderer }
