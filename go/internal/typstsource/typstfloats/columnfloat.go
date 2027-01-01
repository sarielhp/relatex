package typstfloats

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// A float in one column of a two-column page is written with the preamble's ltd-float. Typst (0.15.1) does not move
// it on from the last column of a page when a float across the columns shortened that column: it is set there past
// the page's bottom, and a table's rows pile up on its last line (papers3/0557, papers6/0360, papers3/0802).

const (
	// inFlow leaves a float where the text has it, moved on only when it does not fit its column.
	inFlow     = ", placement: none"
	placedAuto = ", placement: auto"
	// tallShare is the share of the text height past which a float is checked for its fit.
	tallShare = 0.6
)

// floatPlacement is a float's placement arguments: WideFloatOptions, and inFlow for a column float left in the text
// when it may not fit its column: a tall one, one under the title, and any in a document with a float across the
// columns (Typst moves those by whole pages, so any can stand on its page). One after a placed float of its type is
// placed too: Typst keeps placed floats in their order, as LaTeX does, but one in the text overtakes those that wait
// for room (papers5/1401 Fig. 9 before Figs. 6 to 8). One written to stand here (H) keeps its place, and in a list
// item or theorem stays in it. On a page of one column a tall float of text alone is inFlow: images and tables are
// fitted to that page by themselves, displays are not.
func floatPlacement(ctx *core.Ctx, env core.Env, node *paperdoc.Node, parts []*paperdoc.Node) string {
	options := WideFloatOptions(ctx, node)
	if !inText(env) || longFloatBody(ctx, parts) {
		return options
	}
	if ctx.Page.Columns <= 1 {
		if options == "" && ctx.Scope.TopLevel() && tallText(ctx, node) {
			return inFlow
		}
		return options
	}
	placed := &state(ctx).placed
	if options != "" {
		*placed = append(*placed, node.Type)
		return options
	}
	here := setHere(node)
	if !tallFloat(ctx, node) && (here && !ctx.Scope.TopLevel() || !printedOnFirstPage(ctx, node) && !hasWideFloat(ctx, env)) {
		return ""
	}
	if !here && slices.Contains(*placed, node.Type) {
		return placedAuto
	}
	return inFlow
}

// inText reports whether a float written with env stands in the text, in no other float, table or note.
func inText(env core.Env) bool {
	return env.FloatDepth == 0 && env.TableDepth == 0 && env.NoteDepth == 0
}

// afterBlock is a written float where the text stands: a float of the page (own) written inside a list item or a theorem
// is written after it, since Typst places a float in the width of the block that holds it (papers6/1211 Fig. 8,
// papers3/0643 Fig. 2: panels across the columns printed over the next column's text).
func afterBlock(ctx *core.Ctx, env core.Env, own bool, written string) string {
	if !own || ctx.Page.Columns <= 1 || !inText(env) || ctx.Scope.TopLevel() {
		return written
	}
	s := state(ctx)
	s.deferred = append(s.deferred, written)
	return ""
}

// Release is the floats afterBlock has kept, when no block is open: they are then written. Else "", false.
func Release(ctx *core.Ctx) (string, bool) {
	s := state(ctx)
	if !ctx.Scope.TopLevel() || len(s.deferred) == 0 {
		return "", false
	}
	floats := strings.Join(s.deferred, "\n\n")
	s.deferred = nil
	return floats, true
}

// printedOnFirstPage reports whether LaTeX set the float on the first page, whose columns the title shortens.
func printedOnFirstPage(ctx *core.Ctx, node *paperdoc.Node) bool {
	if ctx.Page.Printed == nil {
		return false
	}
	first, _, ok := printedSpan(ctx, node)
	return ok && first == 1
}

// hasWideFloat reports whether the document has a float across the columns.
func hasWideFloat(ctx *core.Ctx, env core.Env) bool {
	memo := state(ctx)
	if memo.wideFloats == nil {
		floats, _ := FloatOrder(ctx, env)
		found := slices.ContainsFunc(floats, func(item FloatItem) bool { return item.Parent })
		memo.wideFloats = &found
	}
	return *memo.wideFloats
}

// setHere reports a float whose author asked for the place where it is written (the float package's H).
func setHere(node *paperdoc.Node) bool {
	return node.Semantics != nil && node.Semantics.Placement != nil && strings.Contains(*node.Semantics.Placement, "H")
}

// splitPlacement divides a float's placement arguments into those the #figure keeps and the arguments of the
// ltd-float that places it ("" when the figure places itself). own tells a float of the page from one without a
// place or in the title's float, which keeps its arguments.
func splitPlacement(ctx *core.Ctx, node *paperdoc.Node, options string, own bool) (string, string) {
	if !own || textHeight(ctx) <= 0 || ctx.Page.Columns <= 1 && options != inFlow {
		return options, ""
	}
	if strings.Contains(options, "parent") && !HoldsTable(ctx, node) && !tallFloat(ctx, node) {
		return options, ""
	}
	return "", strtext.FormatPoints(textHeight(ctx)) + options
}

// tallFloat reports whether a float may be taller than the page by its recorded images, tables and caption, or by the
// height LaTeX printed it at: Typst can set the displays of a float LaTeX just fitted on a page taller (papers6/0519).
func tallFloat(ctx *core.Ctx, node *paperdoc.Node) bool {
	height := max(FloatRecordedHeight(ctx, node.ID)+floatCaptionHeight(ctx, node), printedHeight(ctx, node))
	return height > float64(tallShare*textHeight(ctx))
}

// tallText reports a float of text and displays alone that LaTeX printed tall, on one page.
func tallText(ctx *core.Ctx, node *paperdoc.Node) bool {
	if _, _, images := floatImageStats(ctx, node, ctx.Page.ColumnWidthPt()); images > 0 || HoldsTable(ctx, node) {
		return false
	}
	first, last, ok := printedSpan(ctx, node)
	return ok && first == last && printedHeight(ctx, node) > float64(tallShare*textHeight(ctx))
}

// textHeight is the height of the page's text, 0 or less when the page is not measured.
func textHeight(ctx *core.Ctx) float64 { return ctx.Page.Height - ctx.Page.Top - ctx.Page.Bottom }

// placeFloat sets a written float (its #figure and label) with ltd-float and those arguments, or as it is with none.
func placeFloat(arguments, element string) string {
	if arguments == "" {
		return element
	}
	return "#ltd-float(" + arguments + ")[\n" + element + "\n]"
}
