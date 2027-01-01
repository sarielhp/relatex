package footnotes

import (
	"math"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// PlaceMarginNotes sets each margin note (\marginpar), which has no mark and so no call, at the end of its paragraph, on whose page it prints.
// TeX numbers what it sets as it ends (provenance, "flow"): the note's paragraph is the first one that ends after the note, or the last one
// before it when a heading or nothing follows. A note no paragraph of the text stands by is left to the front matter or to the end.
func PlaceMarginNotes(ctx *core.Ctx) {
	var paragraphs []*paperdoc.Node
	for _, id := range ctx.Doc.Document.NoteOrder {
		note := ctx.Node(id)
		if !note.IsMarginpar() || len(note.Callsites) > 0 || len(note.Children) == 0 {
			continue
		}
		if paragraphs == nil {
			paragraphs = runningParagraphs(ctx)
		}
		if place := paragraphOf(paragraphs, ctx.Node(note.Children[0])); place != nil {
			place.Content = append(place.Content, &paperdoc.Span{Type: "note_reference", Target: &note.ID})
		}
	}
}

// paragraphOf is the paragraph the note's body belongs to, nil without one.
func paragraphOf(paragraphs []*paperdoc.Node, body *paperdoc.Node) *paperdoc.Node {
	owners := flowOwners(body)
	if len(owners) == 0 {
		return nil
	}
	var before, after *paperdoc.Node
	last, next := int64(-1), int64(math.MaxInt64)
	for _, paragraph := range paragraphs {
		for _, owner := range flowOwners(paragraph) {
			switch {
			case owner < owners[0] && owner > last && paragraph.Type == "paragraph":
				before, last = paragraph, owner
			case owner > owners[0] && owner < next:
				after, next = paragraph, owner
			}
		}
	}
	if after != nil && after.Type == "paragraph" {
		return after
	}
	return before
}

// flowOwners are the numbers TeX's boxes have whose words the block holds, in the order they ended.
func flowOwners(node *paperdoc.Node) []int64 {
	provenance, _ := node.Extra["provenance"].(map[string]any)
	runs, _ := provenance["flow"].([]any)
	owners := make([]int64, 0, len(runs))
	for _, run := range runs {
		if row, ok := run.([]any); ok && len(row) > 0 {
			if owner, ok := row[0].(int64); ok {
				owners = append(owners, owner)
			}
		}
	}
	return owners
}

// runningParagraphs are the paragraphs and headings of the text with words of their own, in document order: none of a note, nor of a float, which may print
// on another page.
func runningParagraphs(ctx *core.Ctx) []*paperdoc.Node {
	var found []*paperdoc.Node
	visited := map[string]bool{}
	var visit func(id string)
	visit = func(id string) {
		node := ctx.Doc.Nodes[id]
		if node == nil || visited[id] || node.Type == "note" || strings.HasSuffix(node.Type, "_float") {
			return
		}
		visited[id] = true
		if (node.Type == "paragraph" || node.Type == "heading") && len(node.Content) > 0 {
			found = append(found, node)
		}
		for _, child := range node.Children {
			visit(child)
		}
	}
	visit(ctx.Doc.Document.Root)
	return found
}
