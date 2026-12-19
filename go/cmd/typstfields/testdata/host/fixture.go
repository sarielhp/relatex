package fixture

import "example/core"

type exporter struct {
	env        core.Env
	count      int
	scopeDepth int
	placed     map[string]string
	alpha      int
	beta       int
	gamma      int
	miniRef    float64
	widestImg  float64
	owned      int
}

func (e *exporter) renderNode(env core.Env) string {
	e.env = env
	return e.leaf()
}

func (e *exporter) leaf() string { _ = e.count; return "" }

func (e *exporter) inline(env core.Env) string {
	e.placed["last"] = ""
	return ""
}

func (e *exporter) readOuter(name string) string {
	_ = e.count
	return e.readInner(name)
}

func (e *exporter) readInner(name string) string {
	e.scopeDepth++
	return e.placed[name]
}

func (e *exporter) nested(render func() string) string {
	e.scopeDepth++
	return render()
}

func (e *exporter) ownedRead() int { return e.owned }

type driver struct{ e *exporter }

func (h *driver) Render(env core.Env) string {
	return h.e.renderNode(env)
}

func (h *driver) Inline(env core.Env) string {
	return h.e.inline(env)
}

func (h *driver) Read(name string) string {
	return h.e.readOuter(name)
}

func (h *driver) Nested(render func() string) string {
	return h.e.nested(render)
}

func (h *driver) Own(id string) int {
	return h.e.ownedRead()
}

func panelsFacts(e *exporter) int {
	read := func() int { return e.alpha }
	return e.beta + read()
}

func panelsMiniRefCache(e *exporter) *float64 { return &e.miniRef }

func panelsWidestCache(e *exporter) *float64 { return &e.widestImg }

func textFacts(e *exporter) int { return e.gamma }
