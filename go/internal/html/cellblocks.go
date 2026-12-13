package html

import (
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Cell blocks (decision 198): a cell that holds blocks writes each as an element of its own (a paragraph, a nested table, a
// list), each the span range of the cell's content its node names. The blocks carry no data-structure: they are no
// structure of the document (the browser's list and float inventories read those), and they take no margin, so the cell
// keeps the geometry the table layout measured. The spans between two blocks (the spaces TeX set between them) are
// written as they are, so every span of the cell stays in the page, in order.
func (p *Paper) cellBlocks(cell *paperdoc.Cell) string {
	return p.blocksIn(cell.Children, 0, len(cell.Content), cell.Content, false)
}

// blocksIn writes the blocks of the span range [low, high) with the spans between them.
func (p *Paper) blocksIn(children []string, low, high int, content []*paperdoc.Span, inDescription bool) string {
	html, position := "", low
	var htmlSb20 strings.Builder
	for _, id := range children {
		node := p.node(id)
		start, end := cellRange(node)
		if start > position {
			htmlSb20.WriteString(p.spans(content[position:start]))
		}
		htmlSb20.WriteString(p.cellBlock(node, content, inDescription))
		position = end
	}
	html += htmlSb20.String()
	if position < high {
		html += p.spans(content[position:high])
	}
	return html
}

func cellRange(node *paperdoc.Node) (start, end int) {
	if len(node.Range) < 2 {
		failLookup("range")
	}
	return int(node.Range[0]), int(node.Range[1])
}

func (p *Paper) cellBlock(node *paperdoc.Node, content []*paperdoc.Span, inDescription bool) string {
	start, end := cellRange(node)
	kind := node.Type
	attributes := " data-cell-block=\"" + kind[len("cell_"):] + "\" id=\"" + htmlkit.Escape(node.ID) + "\""
	switch kind {
	case "cell_list":
		tag, desc := "ul", false
		if node.List != nil && *node.List == "ordered_list" {
			tag = "ol"
		} else if node.List != nil && *node.List == "description_list" {
			tag, desc = "dl", true
		}
		return "<" + tag + attributes + " style=\"list-style:none;margin:0;padding:0\">" + p.blocksIn(node.Children, start, end, content, desc) +
			"</" + tag + ">"
	case "cell_item":
		body := p.blocksIn(node.Children, start, end, content, false)
		if inDescription {
			return "<div" + attributes + " style=\"margin:0;padding:0\"><dt class=\"description-term\" aria-hidden=\"true\" data-cell-block=\"term\"></dt><dd class=\"description-body\" data-cell-block=\"body\">" + body + "</dd></div>"
		}
		return "<li" + attributes + " style=\"margin:0;padding:0\">" + body + "</li>"
	case "cell_table":
		return "<div" + attributes + ">" + p.spans(content[start:end]) + "</div>"
	}
	return "<p" + attributes + " style=\"margin:0\">" + p.spans(content[start:end]) + "</p>"
}

func (p *Paper) cellAnchor(id string) string {
	if p.repeatCopy || p.doc == nil {
		return ""
	}
	if node := p.doc.Nodes[id]; node != nil && node.Type == "table_cell" {
		return `id="` + htmlkit.Escape(id) + `" `
	}
	return ""
}

func (p *Paper) classicCellAnchors(grid *paperdoc.Grid) map[[2]int]string {
	anchors := map[[2]int]string{}
	for _, cell := range grid.Cells {
		if cell.ID != nil && cell.Row != nil && cell.Column != nil {
			if anchor := p.cellAnchor(*cell.ID); anchor != "" {
				anchors[[2]int{int(*cell.Row), int(*cell.Column)}] = anchor
			}
		}
	}
	return anchors
}
