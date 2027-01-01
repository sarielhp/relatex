package papersource

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// centreSisters centres a line of a figure that fills its column when the other lines of the figure, the labels of its parts, are centred: from
// its own place it could as well stand at the left (papers4/1026, figure 4 (c)). The figure's caption is left as it is.
func centreSisters(document *paperdoc.Document, lines map[string][]reading.Extent, columns []reading.Extent) {
	for _, node := range document.Nodes {
		if node == nil || node.Type != "figure_float" {
			continue
		}
		var full []*paperdoc.Node
		centred, other := false, false
		for _, part := range linesOfFloat(document, node, lines) {
			switch {
			case part.Align != nil:
				centred, other = centred || *part.Align == reading.Centred, other || *part.Align != reading.Centred
			case len(lines[part.ID]) == 1 && fillsColumn(lines[part.ID][0], columns):
				full = append(full, part)
			default:
				other = true
			}
		}
		if !centred || other {
			continue
		}
		for _, part := range full {
			align := reading.Centred
			part.Align = &align
		}
	}
}

// linesOfFloat are the paragraphs with printed lines of text that stand in a float beside its caption.
func linesOfFloat(document *paperdoc.Document, node *paperdoc.Node, lines map[string][]reading.Extent) []*paperdoc.Node {
	var found []*paperdoc.Node
	for _, id := range node.Children {
		child := document.Nodes[id]
		switch {
		case child == nil || child.Type == "float_caption":
		case child.Type == "paragraph" && len(lines[id]) > 0:
			found = append(found, child)
		default:
			found = append(found, linesOfFloat(document, child, lines)...)
		}
	}
	return found
}
