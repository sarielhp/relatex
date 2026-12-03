package typstsource

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// cellText is a cell's content: its inline spans, or, for a cell that holds blocks (decision 198), each block's text as a
// paragraph of its own. Typst's table cell shows paragraphs and nested tables; a list is its items' paragraphs, each with
// the marker TeX printed (the cell keeps no list element in Typst: the document and the HTML hold it).
func (e *exporter) cellText(cell *paperdoc.Cell) string {
	ownerID := ptrText(cell.ID)
	if len(cell.Children) == 0 {
		return strip(e.inline(cell.Content, ownerID, 0))
	}
	return strings.Join(e.blockTexts(cell.Children, cell.Content, ownerID), "\n\n")
}

// blockTexts are the texts of cell blocks, in order: an item's blocks and a list's items are flattened into the sequence.
func (e *exporter) blockTexts(children []string, spans []*paperdoc.Span, ownerID string) []string {
	parts := []string{}
	for _, id := range children {
		node := e.node(id)
		start, end := int(node.Range[0]), int(node.Range[1])
		if node.Type == "cell_list" || (node.Type == "cell_item" && len(node.Children) > 0) {
			parts = append(parts, e.blockTexts(node.Children, spans, ownerID)...)
			continue
		}
		if text := strip(e.inline(spans[start:end], ownerID, 0)); text != "" {
			parts = append(parts, text)
		}
	}
	return parts
}
