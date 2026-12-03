package typstsource

import "github.com/sarielhp/relatex/internal/paperdoc"

// beamerBlock renders a beamer block (decision 083, amendment 1) as a titled box: its first
// paragraph is the title, set strong, and the rest is the body. A block is no numbered theorem:
// its title is not a theorem name. ok is false for a node that is no block.
func (e *exporter) beamerBlock(node *paperdoc.Node) (string, bool) {
	if node.Semantics == nil || node.Semantics.BeamerBlock == nil {
		return "", false
	}
	parts := e.nodesOf(node)
	outputs := e.nestedList(func() []string {
		outputs := []string{}
		for index, part := range parts {
			if index == 0 && part.Type == "paragraph" && !semanticsUntitled(node.Semantics) {
				if title := strip(e.inline(part.Content, part.ID, 0)); title != "" {
					outputs = append(outputs, "#strong["+title+"]")
				}
				continue
			}
			outputs = append(outputs, e.renderNode(part.ID))
		}
		return outputs
	})
	return "#block(width: 100%, inset: 0.6em, stroke: (left: 0.25em + luma(160)))[" + joinPresent("\n\n", outputs...) + "]", true
}
