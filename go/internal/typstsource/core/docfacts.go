package core

import (
	"sort"
	"strconv"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// UnnamedLabel is the label name the writer uses for a label LaTeX gave no name; the model keys it as "".
const UnnamedLabel = "\x00"

// Node is the node with the id; a missing one is a lookup failure, as a missing key in the model is.
func (c *Ctx) Node(id string) *paperdoc.Node {
	found, ok := c.Doc.Nodes[id]
	if !ok || found == nil {
		panic(stagefail.Failure{Message: "key not found: " + strconv.Quote(id), Lookup: true})
	}
	return found
}

// Walk visits the node and its descendants in document order.
func (c *Ctx) Walk(id string, visit func(*paperdoc.Node)) {
	node := c.Node(id)
	visit(node)
	for _, child := range node.Children {
		c.Walk(child, visit)
	}
}

// SortedIDs is every node id, sorted.
func (c *Ctx) SortedIDs() []string {
	ids := make([]string, 0, len(c.Doc.Nodes))
	for id := range c.Doc.Nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// LabelNumber is the number LaTeX printed for the label, "" when it printed none.
func (c *Ctx) LabelNumber(name string) string {
	if c.Doc.Document == nil {
		return ""
	}
	if name == UnnamedLabel {
		name = ""
	}
	if label, ok := c.Doc.Document.Labels[name]; ok && label != nil {
		return text.PtrText(label.Number)
	}
	return ""
}

// ChildNodes is the node's children, in order.
func (c *Ctx) ChildNodes(node *paperdoc.Node) []*paperdoc.Node {
	result := make([]*paperdoc.Node, len(node.Children))
	for index, id := range node.Children {
		result[index] = c.Node(id)
	}
	return result
}
