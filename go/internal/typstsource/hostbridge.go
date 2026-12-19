// The driver is the writer's core.Renderer (decision 204, amended 2026-12-15): a type with no fields whose methods
// take the Ctx. The units render each other recursively, so Go's import graph needs this one seam.

package typstsource

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
)

// driver renders through the writer's units; it holds nothing.
type driver struct{}

func (driver) Render(ctx *core.Ctx, id string, env core.Env) string {
	return renderNode(ctx, env, id)
}

func (driver) Inline(ctx *core.Ctx, spans []*paperdoc.Span, ownerID string, skip int, env core.Env) string {
	return typstinline.Inline(ctx, env, spans, ownerID, skip)
}

func (driver) InlineRun(ctx *core.Ctx, span *paperdoc.Span, ownerID string, env core.Env) string {
	return typstinline.InlineRun(ctx, env, span, ownerID)
}

func (driver) MathRun(ctx *core.Ctx, span *paperdoc.Span, _ core.Env) string {
	return typstinline.MathRun(ctx, span)
}

func (driver) LinkedFormula(ctx *core.Ctx, span *paperdoc.Span, formula string, _ core.Env) string {
	return typstinline.LinkedFormula(ctx, span, formula)
}

func (driver) RenderNodes(ctx *core.Ctx, ids []string, env core.Env) string {
	return renderNodeSlice(ctx, env, ids)
}

func (driver) Image(ctx *core.Ctx, span *paperdoc.Span) string {
	return typstinline.Image(ctx, span)
}

func (driver) Paragraph(ctx *core.Ctx, node *paperdoc.Node, env core.Env) string {
	return typstinline.Paragraph(ctx, env, node)
}

func (driver) Footnote(ctx *core.Ctx, note *paperdoc.Node, env core.Env) string {
	return typstinline.Footnote(ctx, env, note)
}
