package paperdoc

import "slices"

// openSectionsWithHeadings makes a section open with its displayed heading: material read before
// the heading on the section's first page (beamer's headline navigation dots, a measured title
// fill) stays in reading order but belongs before the section, never between the section node and
// the heading that opens it (HeadingsObserved: a heading opens its section).
func (b *builder) openSectionsWithHeadings() {
	for _, id := range b.order {
		section := b.nodes[id]
		if section == nil || section.Type != "section" {
			continue
		}
		first := -1
		for index, child := range section.Children {
			if b.nodes[child] != nil && b.nodes[child].Type == "heading" {
				first = index
				break
			}
		}
		if first <= 0 {
			continue
		}
		parent := b.parentOf(id)
		if parent == nil {
			continue
		}
		at := slices.Index(parent.Children, id)
		if at < 0 {
			continue
		}
		before := slices.Clone(section.Children[:first])
		section.Children = slices.Clone(section.Children[first:])
		base := slices.Clone(parent.Children[:at])
		rest := slices.Clone(parent.Children[at+1:])
		parent.Children = append(append(base, before...), append([]string{id}, rest...)...)
	}
}

// parentOf is the node whose children hold id (nil for the root).
func (b *builder) parentOf(id string) *Node {
	for _, node := range b.nodes {
		if slices.Contains(node.Children, id) {
			return node
		}
	}
	return nil
}
