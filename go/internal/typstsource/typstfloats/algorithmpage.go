package typstfloats

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// An algorithm float is set in the flow, an unbreakable figure where it was written. Written just
// after a page-wide float (placement: top, scope: "parent"), it lands in the column space left
// under that float, and when it is taller Typst sets it there all the same, past the page bottom
// (papers5/1327's Algorithm 1; placement: auto or top does not move it). Where the print (the
// glyph owners) shows LaTeX deferred such an algorithm past the wide float's page -- the text
// written before it ends on the wide float's last page and the algorithm opens a later one -- the
// algorithm starts a new page as LaTeX's did. An algorithm whose text before it runs on to its own
// page stands where LaTeX wrote it, and is no deferred one (a wide figure pages back).

// algorithmAfterWideFloat reports an algorithm float at the top level, set in the column, whose
// nearest float before it in reading order is page-wide, and which LaTeX deferred past it: the
// block before it in its parent ends on the wide float's last page, before the algorithm's first;
// false without glyph owners.
func algorithmAfterWideFloat(ctx *core.Ctx, env core.Env, node *paperdoc.Node, supplement string) bool {
	if ctx.Page.Printed == nil || env.FloatDepth > 0 || env.TableDepth > 0 || env.NoteDepth > 0 || env.TheoremDepth > 0 ||
		!strings.HasPrefix(strings.ToLower(supplement), "algorithm") || strings.Contains(WideFloatOptions(ctx, node), "parent") {
		return false
	}
	wide := previousWideFloat(ctx, env, node)
	before := previousSibling(ctx, node)
	if wide == nil || before == nil {
		return false
	}
	first, _, ok := printedSpan(ctx, node)
	_, wideLast, wideOK := printedSpan(ctx, wide)
	_, beforeLast, beforeOK := printedSpan(ctx, before)
	return ok && wideOK && beforeOK && beforeLast == wideLast && beforeLast < first
}

// wideFloatDeferred reports a page-wide float at the top level of a sparse two-column article
// (PageSetup.HalfColumn) whose LaTeX print opens a later page than the last printed page of
// the block before it: LaTeX floated it to the top of the next page while the preceding text
// stayed on its own, and Typst in place would pack it onto the earlier page (the figures of
// a short, sparse two-page article). The float starts a new page as LaTeX's did. In a full
// article Typst's float placement is close enough that a forced break only adds pages.
func wideFloatDeferred(ctx *core.Ctx, env core.Env, node *paperdoc.Node) bool {
	if ctx.Page.Printed == nil || !ctx.Page.HalfColumn || !ctx.Scope.TopLevel() ||
		env.FloatDepth > 0 || env.TableDepth > 0 || env.NoteDepth > 0 || env.TheoremDepth > 0 ||
		!strings.Contains(WideFloatOptions(ctx, node), "parent") {
		return false
	}
	before := previousSibling(ctx, node)
	if before == nil {
		return false
	}
	first, _, ok := printedSpan(ctx, node)
	_, beforeLast, beforeOK := printedSpan(ctx, before)
	return ok && beforeOK && beforeLast < first
}

// previousWideFloat: the float before the node in reading order when it is page-wide, else nil.
func previousWideFloat(ctx *core.Ctx, env core.Env, node *paperdoc.Node) *paperdoc.Node {
	items, _ := FloatOrder(ctx, env)
	previous := -1
	for at := range items {
		if items[at].Block == node.ID {
			break
		}
		previous = at
	}
	if previous < 0 || !items[previous].Parent {
		return nil
	}
	return ctx.Node(items[previous].Block)
}

// previousSibling: the node's nearest earlier sibling that LaTeX printed, nil when none.
func previousSibling(ctx *core.Ctx, node *paperdoc.Node) *paperdoc.Node {
	parent, ok := ctx.Parents.ID(node.ID)
	if !ok || ctx.Doc.Nodes[parent] == nil {
		return nil
	}
	siblings := ctx.Doc.Nodes[parent].Children
	at := slices.Index(siblings, node.ID)
	for index := at - 1; index >= 0; index-- {
		if sibling := ctx.Doc.Nodes[siblings[index]]; sibling != nil {
			if _, _, printed := printedSpan(ctx, sibling); printed {
				return sibling
			}
		}
	}
	return nil
}

// printedSpan: the first and last print pages of the glyphs of a node and everything under it (its
// formulas' too); false when none was printed.
func printedSpan(ctx *core.Ctx, node *paperdoc.Node) (int, int, bool) {
	first, last, found := 0, 0, false
	note := func(id string) {
		for _, page := range ctx.Page.Printed.Of(id) {
			if !found || page < first {
				first = page
			}
			if !found || page > last {
				last = page
			}
			found = true
		}
	}
	ctx.Walk(node.ID, func(child *paperdoc.Node) {
		note(child.ID)
		for _, span := range child.Content {
			if span != nil && span.Node != nil {
				note(*span.Node)
			}
		}
	})
	return first, last, found
}
