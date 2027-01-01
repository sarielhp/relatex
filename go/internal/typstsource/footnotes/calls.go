package footnotes

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// textMark is the mark of a note of the text, a number or a letter; a symbol is an author's.
var textMark = regexp.MustCompile(`\A(?:\d+|[a-z])\z`)

// raisedMark is a superscript of a paragraph's text: the span at index of the node's content, and the print-tree
// entities of what TeX read before and after it (after is 0 when nothing follows).
type raisedMark struct {
	node          *paperdoc.Node
	index, order  int
	before, after int64
}

// raisedMarks are the superscripts of the text that can be a note's mark, by their text, in document order.
func raisedMarks(ctx *core.Ctx) map[string][]*raisedMark {
	raised := map[string][]*raisedMark{}
	var open []*raisedMark
	order, read := 0, int64(0)
	visited := map[string]bool{}
	var visit func(id string)
	visit = func(id string) {
		node := ctx.Doc.Nodes[id]
		if node == nil || visited[id] || node.Type == "note" {
			return
		}
		visited[id] = true
		if entity := entityOf(node); entity > 0 {
			for _, mark := range open {
				mark.after = entity
			}
			open, read = nil, entity
		}
		for index, span := range node.Content {
			if text.PtrText(span.Script) != "super" || span.Type != "text" {
				continue
			}
			if printed := text.Strip(text.PtrText(span.Text)); textMark.MatchString(printed) {
				order++
				mark := &raisedMark{node: node, index: index, order: order, before: read}
				raised[printed], open = append(raised[printed], mark), append(open, mark)
			}
		}
		for _, child := range node.Children {
			visit(child)
		}
	}
	visit(ctx.Doc.Document.Root)
	return raised
}

// entityOf is when TeX read the node, among the others: its print-tree entity; 0 when the model does not say.
func entityOf(node *paperdoc.Node) int64 {
	provenance, _ := node.Extra["provenance"].(map[string]any)
	entity, _ := provenance["entity"].(int64)
	return entity
}

// calls reports whether TeX read the note between what stands before the mark and what stands after it, and printed it
// on a page of the mark's paragraph. An exponent of the text ("10 m" with a raised 2) elsewhere is no call.
func (mark *raisedMark) calls(ctx *core.Ctx, note *paperdoc.Node) bool {
	entity := entityOf(note)
	if entity <= mark.before || mark.after > 0 && entity >= mark.after {
		return false
	}
	printed := ctx.Page.Printed.Of(note.Children[0])
	return len(printed) == 0 || slices.Contains(ctx.Page.Printed.Of(mark.node.ID), printed[0])
}

// PlaceCalls makes the marks of the notes the model has no call of their calls: a footnote whose mark the text prints
// raised in one place only, where TeX read the note, is called there (revtex's footnotes, papers5/1192), one after
// another as LaTeX numbers them. Any other is left to the front matter.
func PlaceCalls(ctx *core.Ctx) {
	raised := raisedMarks(ctx)
	last := 0
	for _, id := range ctx.Doc.Document.NoteOrder {
		note := ctx.Node(id)
		places := raised[core.PrintedMark(note)]
		if len(note.Callsites) > 0 || len(note.Children) == 0 || len(places) != 1 || places[0].order < last || !places[0].calls(ctx, note) {
			continue
		}
		place := places[0]
		last = place.order
		place.node.Content[place.index] = &paperdoc.Span{Type: "note_reference", Target: &note.ID}
	}
}

// IsMarkAgain is whether a span of a display is the mark of a note set again, without a link: \footnotemark[1].
func IsMarkAgain(span *paperdoc.Span) bool {
	return span.Type == "text" && text.PtrText(span.Script) == "super"
}

// OfDisplay is the notes a display formula calls, to be set at its end: LaTeX prints the mark behind the formula. They
// stand in a box, whose text is no formula: in the formula itself Typst sets the mark as a number on the line.
func OfDisplay(ctx *core.Ctx, env core.Env, spans []*paperdoc.Span) string {
	var notes strings.Builder
	for _, span := range spans {
		switch {
		case span.Type == "note_reference":
			notes.WriteString(ctx.Renderer().Footnote(ctx, ctx.Node(markup.ReqStr(span.Target, "target")), env))
		case IsMarkAgain(span):
			notes.WriteString("#super[" + text.Escape(text.PtrText(span.Text)) + "]")
		}
	}
	if notes.Len() == 0 {
		return ""
	}
	return " #h(0pt)#box[" + notes.String() + "]"
}
