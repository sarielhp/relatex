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
	if panels := cellPanels(cell); panels != nil {
		return panelGrid(ctx, env, panels, ownerID)
	}
	if len(cell.Children) == 0 {
		return text.Strip(ctx.Renderer().Inline(ctx, cell.Content, ownerID, 0, env))
	}
	return strings.Join(blockTexts(ctx, env, cell.Children, cell.Content, ownerID), "\n\n")
}

// cellPanels splits a cell of several pictures, each with its subcaption after it, into those pairs when the pictures
// fill the recorded width of the cell side by side, as in LaTeX: minipages in a \makecell (papers5/1429 Fig. 3).
// Small pictures between the words of a text are icons (papers6/1423).
func cellPanels(cell *paperdoc.Cell) [][]*paperdoc.Span {
	panels, pictures := [][]*paperdoc.Span{}, 0.0
	for _, span := range cell.Content {
		blank := span.Type == "text" && text.Strip(text.PtrText(span.Text)) == ""
		switch {
		case span.Type == "image" && span.WidthSP != nil:
			if len(panels) > 0 && len(panels[len(panels)-1]) < 2 {
				return nil // a picture with no subcaption
			}
			pictures += spPoints(*span.WidthSP)
			panels = append(panels, []*paperdoc.Span{span})
		case len(panels) > 0 && !blank:
			panels[len(panels)-1] = append(panels[len(panels)-1], span)
		case !blank:
			return nil // text before the first picture
		}
	}
	width := spPoints(cell.Extra["width_sp"])
	if len(panels) < 2 || len(panels[len(panels)-1]) < 2 || pictures > width || pictures < width/2 {
		return nil
	}
	return panels
}

// panelGrid sets the panels of a cell in one row, each picture over its subcaption, at the widths of the pictures.
func panelGrid(ctx *core.Ctx, env core.Env, panels [][]*paperdoc.Span, ownerID string) string {
	columns, cells := []string{}, []string{}
	for _, panel := range panels {
		columns = append(columns, text.FormatPoints(spPoints(*panel[0].WidthSP)))
		cells = append(cells, "["+ctx.Renderer().Image(ctx, panel[0])+"\n"+
			text.ProtectStart(text.Strip(ctx.Renderer().Inline(ctx, panel[1:], ownerID, 0, env)))+"]")
	}
	return "#grid(columns: (" + strings.Join(columns, ", ") + "), column-gutter: 1fr, " + strings.Join(cells, ", ") + ")"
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
