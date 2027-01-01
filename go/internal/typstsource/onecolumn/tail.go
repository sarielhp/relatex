package onecolumn

import (
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// FindTail is the last part of a two-column paper that its author set in one column (\onecolumn before an appendix),
// none for a paper without one. It is read off TeX's record of the columns: their last change is to one, and the blocks of the document
// divide there, those before it printed on earlier pages and the others from that page on. Floats may stand on either
// side of the change. A part of tables alone is none: a table on LaTeX's pages of one column has its own such page in Typst.
func FindTail(ctx *core.Ctx) pagesetup.Tail {
	geometry := ctx.Doc.Document.PageGeometry
	if ctx.Page.Columns != 2 || ctx.Page.Printed == nil || geometry == nil || len(geometry.Deltas) == 0 {
		return pagesetup.Tail{}
	}
	last := geometry.Deltas[len(geometry.Deltas)-1]
	if last.TwoColumn == nil || *last.TwoColumn || last.Page == nil {
		return pagesetup.Tail{}
	}
	page := int(*last.Page)
	rest := from(ctx, ctx.Node(ctx.Doc.Document.Root).Children, page, blockPages(ctx))
	if len(rest) == 0 || tablesAlone(ctx, rest) {
		return pagesetup.Tail{}
	}
	return pagesetup.Tail{Page: page, First: rest[0], Rest: rest}
}

// from is the printed blocks from the given page on, none where they do not divide there. A section with text on both sides of the
// change divides between two of its own blocks.
func from(ctx *core.Ctx, blocks []string, page int, pages map[string][2]int) []string {
	rest := []string{}
	for _, id := range blocks {
		span, printed := pages[id]
		switch {
		case !printed:
		case len(rest) == 0 && span[0] < page && span[1] >= page && ctx.Node(id).Type == "section":
			if rest = from(ctx, ctx.Node(id).Children, page, pages); len(rest) == 0 {
				return nil
			}
		case span[0] >= page:
			rest = append(rest, id)
		case len(rest) > 0 || span[1] >= page:
			return nil
		}
	}
	return rest
}

// tablesAlone reports that the blocks hold nothing but tables.
func tablesAlone(ctx *core.Ctx, blocks []string) bool {
	for _, id := range blocks {
		node := ctx.Doc.Nodes[id]
		other := func(span *paperdoc.Span) bool { return span.Type != "table_grid" }
		if len(node.Children) > 0 || len(node.Content) == 0 || slices.ContainsFunc(node.Content, other) {
			return false
		}
	}
	return true
}

// blockPages is the first and the last page each block was printed on, the floats in it left out.
func blockPages(ctx *core.Ctx) map[string][2]int {
	pages := map[string][2]int{}
	for id := range ctx.Doc.Nodes {
		printed := ctx.Page.Printed.Of(id)
		if len(printed) == 0 {
			continue
		}
		for _, block := range blocksAround(ctx, id) {
			span, seen := pages[block]
			if !seen {
				span = [2]int{printed[0], printed[0]}
			}
			pages[block] = [2]int{min(span[0], printed[0]), max(span[1], printed[len(printed)-1])}
		}
	}
	return pages
}

// blocksAround is the node and the blocks it stands in, but the root; none for a node in a float.
func blocksAround(ctx *core.Ctx, id string) []string {
	blocks := []string{}
	for {
		if node := ctx.Doc.Nodes[id]; node != nil && (node.Type == "figure_float" || node.Type == "table_float") {
			return nil
		}
		blocks = append(blocks, id)
		parent, ok := ctx.Parents.ID(id)
		if !ok || parent == ctx.Doc.Document.Root {
			return blocks
		}
		id = parent
	}
}

// inTail reports a node of the last part set in one column.
func inTail(ctx *core.Ctx, id string) bool {
	return slices.ContainsFunc(blocksAround(ctx, id), func(block string) bool { return slices.Contains(ctx.Page.Tail.Rest, block) })
}
