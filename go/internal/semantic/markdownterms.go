package semantic

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// term is the label of an item of a description list and what follows it in the item's first paragraph.
type term struct {
	label, rest []*paperdoc.Span
}

// readTerms reads the items of the document's description lists, and by their first paragraphs the terms that are known.
func (m *markdown) readTerms() {
	if m.described != nil {
		return
	}
	m.described, m.terms = map[string]bool{}, map[string]term{}
	for _, list := range m.doc.Nodes {
		if list == nil || list.Type != "description_list" {
			continue
		}
		for _, id := range list.Children {
			m.described[id] = true
			item := m.doc.Nodes[id]
			if item == nil || len(item.Children) == 0 {
				continue
			}
			first := m.doc.Nodes[item.Children[0]]
			if first == nil || first.Type != "paragraph" {
				continue
			}
			if label, rest := item.ItemLabel.Split(first.Content); label != nil {
				m.terms[first.ID] = term{label, rest}
			}
		}
	}
}

// descriptionItem is an item of a description list: its term, and the rest. Markdown reads what stands between blank lines.
func (m *markdown) descriptionItem(item *paperdoc.Node, body string) string {
	name := "<dt></dt>"
	if len(item.Children) > 0 {
		if found, ok := m.terms[item.Children[0]]; ok {
			name = "<dt>\n\n" + strings.TrimSpace(m.spanContent(found.label, m.doc.Nodes[item.Children[0]])) + "\n\n</dt>"
		}
	}
	return "<div id=\"" + item.ID + "\">\n\n" + name + "\n\n<dd>\n\n" + body + "\n\n</dd>\n\n</div>"
}

// blockContent is the content of a block; that of an item's first paragraph goes without the term.
func (m *markdown) blockContent(spans []*paperdoc.Span, owner *paperdoc.Node) string {
	m.readTerms()
	if owner != nil {
		if found, ok := m.terms[owner.ID]; ok && len(spans) == len(owner.Content) {
			return strings.TrimLeft(m.spanContent(found.rest, owner), spaceCharacters)
		}
	}
	return m.spanContent(spans, owner)
}
