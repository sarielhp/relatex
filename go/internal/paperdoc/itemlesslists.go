package paperdoc

import (
	"fmt"
	"slices"
)

// settleOwnership sets the children that TeX's record leaves with a node that cannot hold them. It runs after the
// floats: they find their members by the structure TeX recorded.
func (b *builder) settleOwnership() {
	b.settleStrayListChildren()
	b.openSectionsWithHeadings()
}

// settleStrayListChildren gives every child of a list that is no item a place the model knows. TeX's record names the
// items of a list; an \item an environment of another name runs (\newenvironment{hint}[1]{\item[#1]}{}, as the package
// answers needs it) is in no record. The paragraphs of such an item stand where the list stands, with their printed
// labels; a list or a theorem inside it stayed a child of the list itself, which validateLists refuses. A list without
// any item is taken apart: its children stand in its place, in order. In a list with items a child belongs to the item
// before it; those before the first item stand before the list, as no recorded item holds them. Nothing is dropped, and
// a list of items only is left alone.
func (b *builder) settleStrayListChildren() {
	settled := 0
	for _, id := range slices.Clone(b.order) {
		if list := b.nodes[id]; list != nil && isListType(list.Type) && b.settleList(list) {
			settled++
		}
	}
	if settled > 0 {
		b.diagnostics.Add("structure.list_items_unrecorded", fmt.Sprintf("lists with material outside their recorded items "+
			"(for example an \\item run by an environment of another name): %d; the material stays in order beside or inside the items", settled), int64(settled))
	}
}

func isListType(kind string) bool {
	return kind == "unordered_list" || kind == "ordered_list" || kind == "description_list"
}

// settleList settles one list and says whether it had anything to settle. A list with an unknown child is left to the
// validation, which names it.
func (b *builder) settleList(list *Node) bool {
	stray := func(child string) bool { return b.nodes[child].Type != "list_item" }
	if slices.ContainsFunc(list.Children, func(child string) bool { return b.nodes[child] == nil }) || !slices.ContainsFunc(list.Children, stray) {
		return false
	}
	parent := b.parentOf(list.ID)
	if parent == nil {
		return false
	}
	first := slices.IndexFunc(list.Children, func(child string) bool { return !stray(child) })
	if first < 0 {
		b.putBefore(parent, list.ID, list.Children)
		b.removeList(parent, list.ID)
		return true
	}
	b.putBefore(parent, list.ID, list.Children[:first])
	items := []string{}
	for _, child := range list.Children[first:] {
		if stray(child) {
			item := b.nodes[items[len(items)-1]]
			item.Children = append(slices.Clone(item.Children), child)
			continue
		}
		items = append(items, child)
	}
	list.Children = items
	return true
}

func (b *builder) putBefore(parent *Node, id string, children []string) {
	parent.Children = slices.Insert(slices.Clone(parent.Children), slices.Index(parent.Children, id), children...)
}

// removeList takes a list out of the document; no part of another list continues it any more.
func (b *builder) removeList(parent *Node, id string) {
	gone := func(other string) bool { return other == id }
	parent.Children = slices.DeleteFunc(slices.Clone(parent.Children), gone)
	b.order = slices.DeleteFunc(slices.Clone(b.order), gone)
	delete(b.nodes, id)
	for _, node := range b.nodes {
		if node.Continues != nil && gone(*node.Continues) {
			node.Continues = nil
		}
	}
}
