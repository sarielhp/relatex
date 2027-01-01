package papersource

import (
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A style can print a notice at the foot of the first page as a float that \maketitle opens ("Preprint. Under review." of NeurIPS). Its
// place on the page falls between two paragraphs of the introduction, where a page without a foot shows it in the middle of the text
// (papers3/0789). It belongs to the front matter that opened it and stands at its end.

// noticesToFront moves the floats of text without a caption that were opened before the first section to the place before that section.
func noticesToFront(document *paperdoc.Document) {
	root := document.Nodes[document.Root]
	if root == nil {
		return
	}
	first := slices.IndexFunc(root.Children, func(id string) bool {
		node := document.Nodes[id]
		return node != nil && node.Type == "section" && nodeEntity(node) > 0
	})
	if first < 0 {
		return
	}
	section := root.Children[first]
	// In the order of the section: the nodes are a map, and of two notices the first moves.
	for _, id := range descendants(document, section) {
		node := document.Nodes[id]
		if node == nil {
			continue
		}
		at := slices.IndexFunc(node.Children, func(id string) bool {
			return frontNotice(document, document.Nodes[id], nodeEntity(document.Nodes[section]))
		})
		if at < 0 {
			continue
		}
		notice := node.Children[at]
		if len(node.Children) == 1 {
			continue
		}
		node.Children = slices.Delete(slices.Clone(node.Children), at, at+1)
		root.Children = slices.Insert(slices.Clone(root.Children), first, notice)
		document.MainBlockOrder = blocksBelow(document, document.MainBlockOrder, []string{document.Root})
		document.BlockOrder = blocksBelow(document, document.BlockOrder, append([]string{document.Root}, document.NoteOrder...))
		return
	}
}

// frontNotice is whether a node is a float of nothing but paragraphs of text that was opened before the entity of the first section.
func frontNotice(document *paperdoc.Document, node *paperdoc.Node, section int64) bool {
	if node == nil || node.Type != "figure_float" || nodeEntity(node) == 0 || nodeEntity(node) > section || len(node.Children) == 0 {
		return false
	}
	return !slices.ContainsFunc(node.Children, func(id string) bool {
		child := document.Nodes[id]
		return child == nil || child.Type != "paragraph" || !slices.Contains(document.MainBlockOrder, id) ||
			slices.ContainsFunc(child.Content, func(span *paperdoc.Span) bool { return span.Type != "text" && span.Type != "reference" })
	})
}

func nodeEntity(node *paperdoc.Node) int64 {
	if node == nil || node.Semantics == nil || node.Semantics.Entity == nil {
		return 0
	}
	return *node.Semantics.Entity
}

// descendants are a node and all below it, in their order.
func descendants(document *paperdoc.Document, id string) []string {
	found := []string{id}
	if node := document.Nodes[id]; node != nil {
		for _, child := range node.Children {
			found = append(found, descendants(document, child)...)
		}
	}
	return found
}

// blocksBelow are the blocks below the roots, in the order of the document.
func blocksBelow(document *paperdoc.Document, blocks, roots []string) []string {
	found := []string{}
	for _, root := range roots {
		found = append(found, descendants(document, root)...)
	}
	return slices.DeleteFunc(found, func(id string) bool { return !slices.Contains(blocks, id) })
}
