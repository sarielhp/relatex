package slides

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// BeamerBlock renders a beamer block (decision 083, amendment 1) as a titled box: its first
// paragraph is the title, set strong, and the rest is the body. A block is no numbered theorem:
// its title is not a theorem name. ok is false for a node that is no block.
func BeamerBlock(ctx *core.Ctx, env core.Env, node *paperdoc.Node) (string, bool) {
	if node.Semantics == nil || node.Semantics.BeamerBlock == nil {
		return "", false
	}
	parts := ctx.ChildNodes(node)
	outputs := ctx.Scope.NestedList(func() []string {
		outputs := []string{}
		for index, part := range parts {
			if index == 0 && part.Type == "paragraph" && !markup.SemanticsUntitled(node.Semantics) {
				if title := strtext.Strip(ctx.Renderer().Inline(ctx, part.Content, part.ID, 0, env)); title != "" {
					outputs = append(outputs, "#strong["+title+"]")
				}
				continue
			}
			outputs = append(outputs, ctx.Render(part.ID, env))
		}
		return outputs
	})
	return "#block(width: 100%, inset: 0.6em, stroke: (left: 0.25em + luma(160)))[" + markup.JoinPresent("\n\n", outputs...) + "]", true
}
