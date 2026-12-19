package fixture

import "example/core"

type exporter struct {
	ctx *core.Ctx
}

func (e *exporter) number() int {
	_ = e.ctx.Labels.Get("x")
	return e.ctx.Counters.Bump()
}
