package typstfloats

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// A float's long caption adds to its images' height, and LaTeX centres a float page that is a
// little too tall where Typst runs it off the page (papers5/1303, papers4/0952).

const (
	// captionLinePt is the height a printed caption line takes beyond its baseline span.
	captionLinePt = 12.0
)

// floatCaptionHeight is how tall the float's caption printed.
func floatCaptionHeight(ctx *core.Ctx, node *paperdoc.Node) float64 {
	height := 0.0
	for _, id := range node.Children {
		if child := ctx.Doc.Nodes[id]; child != nil && child.Type == "float_caption" {
			height += printedHeight(ctx, child)
		}
	}
	return height
}

// printedHeight is how tall the caption, or a whole float's text, printed on its first page, 0 when the record does not
// say.
func printedHeight(ctx *core.Ctx, node *paperdoc.Node) float64 {
	top, bottom, page := 0.0, 0.0, 0
	var visit func(id string)
	visit = func(id string) {
		for _, glyph := range ctx.Page.Printed.Glyphs(id) {
			switch {
			case page == 0:
				page, top, bottom = glyph.Page, glyph.Y, glyph.Y
			case glyph.Page == page:
				top, bottom = min(top, glyph.Y), max(bottom, glyph.Y)
			}
		}
		if child := ctx.Doc.Nodes[id]; child != nil {
			for _, next := range child.Children {
				visit(next)
			}
		}
	}
	visit(node.ID)
	if page == 0 {
		return 0
	}
	return bottom - top + captionLinePt
}

// stackTooTall reports whether a one-column float of images that each fit limit would pass it stacked;
// Typst then measures the body as set, so panels side by side are left alone.
func stackTooTall(ctx *core.Ctx, parts []*paperdoc.Node, caption *paperdoc.Node, limit float64) bool {
	if ctx.Page.Columns > 1 {
		return false
	}
	stack, images := 0.0, 0
	for _, part := range parts {
		if part != caption {
			_, height, count := floatImageStats(ctx, part, ctx.Page.ColumnWidthPt())
			stack, images = stack+height, images+count
		}
	}
	return images > 1 && stack > limit && stack/float64(images) <= limit
}
