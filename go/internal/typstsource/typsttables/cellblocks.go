// Package typsttables writes Typst tables from the document's grids and their recorded rules.
package typsttables

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// cellText is a cell's content: its inline spans, or, for a cell that holds blocks (decision 198), each block's text as a
// paragraph of its own. Typst's table cell shows paragraphs and nested tables; a list is its items' paragraphs, each with
// the marker TeX printed (the cell keeps no list element in Typst: the document and the HTML hold it).
func cellText(ctx *core.Ctx, env core.Env, cell *paperdoc.Cell) string {
	ownerID := text.PtrText(cell.ID)
	if len(cell.Children) == 0 {
		return text.Strip(ctx.Renderer().Inline(ctx, cell.Content, ownerID, 0, env))
	}
	return strings.Join(blockTexts(ctx, env, cell.Children, cell.Content, ownerID), "\n\n")
}

// blockTexts are the texts of cell blocks, in order: an item's blocks and a list's items are flattened into the sequence.
func blockTexts(ctx *core.Ctx, env core.Env, children []string, spans []*paperdoc.Span, ownerID string) []string {
	parts := []string{}
	for _, id := range children {
		node := ctx.Node(id)
		start, end := int(node.Range[0]), int(node.Range[1])
		if node.Type == "cell_list" || (node.Type == "cell_item" && len(node.Children) > 0) {
			parts = append(parts, blockTexts(ctx, env, node.Children, spans, ownerID)...)
			continue
		}
		if part := text.Strip(ctx.Renderer().Inline(ctx, spans[start:end], ownerID, 0, env)); part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}
