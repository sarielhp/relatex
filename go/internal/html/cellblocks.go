package html

import (
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// Cell blocks (decision 198): a cell that holds blocks writes each as an element of its own (a paragraph, a nested table, a
// list), each the span range of the cell's content its node names. The blocks carry no data-structure: they are no
// structure of the document (the browser's list and float inventories read those), and they take no margin, so the cell
// keeps the geometry the table layout measured. The spans between two blocks (the spaces TeX set between them) are
// written as they are, so every span of the cell stays in the page, in order.
func (p *Paper) cellBlocks(cell *paperdoc.Cell) string {
	return p.blocksIn(cell.Children, 0, len(cell.Content), cell.Content)
}

// cellParagraph is the style of a paragraph in a cell. The space TeX read between two blocks goes with the paragraph after them and is
// not printed: a paragraph of the page keeps its spaces, and such a line began with one (papers2/0309).
func cellParagraph(content []*paperdoc.Span) string {
	if len(content) > 0 && content[0] != nil && content[0].Type == "text" && content[0].Text != nil &&
		strings.TrimLeftFunc(*content[0].Text, unicode.IsSpace) != *content[0].Text {
		return "margin:0;white-space:normal"
	}
	return "margin:0"
}

// blocksIn writes the blocks of the span range [low, high) with the spans between them.
func (p *Paper) blocksIn(children []string, low, high int, content []*paperdoc.Span) string {
	html, position := "", low
	var htmlSb20 strings.Builder
	for _, id := range children {
		node := p.node(id)
		start, end := cellRange(node)
		if start > position {
			htmlSb20.WriteString(p.spans(content[position:start]))
		}
		htmlSb20.WriteString(p.cellBlock(node, content, false))
		position = end
	}
	html += htmlSb20.String()
	if position < high {
		html += p.spans(content[position:high])
	}
	return html
}

// itemsIn writes the items of a list. A list holds nothing but items, so the space between two of them ends the first.
func (p *Paper) itemsIn(children []string, low, high int, content []*paperdoc.Span, inDescription bool) string {
	if len(children) == 0 {
		return p.spans(content[low:high])
	}
	var html strings.Builder
	for index, id := range children {
		start, end := cellRange(p.node(id))
		if index == 0 && start > low {
			html.WriteString(p.spans(content[low:start]))
		}
		if index+1 < len(children) {
			end, _ = cellRange(p.node(children[index+1]))
		} else {
			end = max(end, high)
		}
		item := *p.node(id)
		item.Range = []int64{int64(start), int64(end)}
		html.WriteString(p.cellBlock(&item, content, inDescription))
	}
	return html.String()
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
	attributes := " data-cell-block=\"" + kind[len("cell_"):] + "\" " + printIdentity(node.ID, p.repeatCopy)
	switch kind {
	case "cell_list":
		tag, desc := "ul", false
		if node.List != nil && *node.List == "ordered_list" {
			tag = "ol"
		} else if node.List != nil && *node.List == "description_list" {
			tag, desc = "dl", true
		}
		return "<" + tag + attributes + " style=\"list-style:none;margin:0;padding:0\">" + p.itemsIn(node.Children, start, end, content, desc) +
			"</" + tag + ">"
	case "cell_item":
		if inDescription {
			return p.descriptionCellItem(node, attributes, start, end, content)
		}
		return "<li" + attributes + " style=\"margin:0;padding:0\">" + p.blocksIn(node.Children, start, end, content) + "</li>"
	case "cell_table":
		return "<div" + attributes + ">" + p.spans(content[start:end]) + "</div>"
	}
	return "<p" + attributes + " style=\"" + cellParagraph(content[start:end]) + "\">" + p.spans(content[start:end]) + "</p>"
}

// descriptionCellItem splits a leading bold label run from a description item into a real <dt> term
// and leaves the remainder in <dd>; items without a bold label keep an empty hidden <dt>.
func (p *Paper) descriptionCellItem(node *paperdoc.Node, attributes string, start, end int, content []*paperdoc.Span) string {
	termHTML, bodyHTML := p.splitDescriptionCellBody(node, start, end, content)
	termOpen := `<dt class="description-term" data-cell-block="term">`
	if termHTML == "" {
		termOpen = `<dt class="description-term" aria-hidden="true" data-cell-block="term">`
	}
	return "<div" + attributes + " style=\"margin:0;padding:0\">" + termOpen + termHTML +
		`</dt><dd class="description-body" data-cell-block="body">` + bodyHTML + "</dd></div>"
}

func (p *Paper) splitDescriptionCellBody(node *paperdoc.Node, start, end int, content []*paperdoc.Span) (termHTML, bodyHTML string) {
	if len(node.Children) == 0 {
		term, rest := splitLeadingBoldTerm(content[start:end])
		if len(term) == 0 {
			return "", p.spans(content[start:end])
		}
		return p.spans(term), p.spans(rest)
	}
	first := p.node(node.Children[0])
	if first.Type == "cell_paragraph" {
		pStart, pEnd := cellRange(first)
		term, rest := splitLeadingBoldTerm(content[pStart:pEnd])
		if len(term) > 0 {
			var body strings.Builder
			if pStart > start {
				body.WriteString(p.spans(content[start:pStart]))
			}
			body.WriteString(`<p data-cell-block="paragraph" ` + printIdentity(first.ID, p.repeatCopy) + ` style="` + cellParagraph(rest) + `">` + p.spans(rest) + `</p>`)
			body.WriteString(p.blocksIn(node.Children[1:], pEnd, end, content))
			return p.spans(term), body.String()
		}
	}
	return "", p.blocksIn(node.Children, start, end, content)
}

// splitLeadingBoldTerm separates a leading run of bold spans (e.g. \item[Label] in a description
// list) from the remaining definition spans. Shared helper for cell description lists and top-level
// descriptionItems in html.go.
func splitLeadingBoldTerm(spans []*paperdoc.Span) (term, rest []*paperdoc.Span) {
	start := 0
	for start < len(spans) && isBlankSpan(spans[start]) {
		start++
	}
	end, hasBold := start, false
	for end < len(spans) {
		span := spans[end]
		if isBoldSpan(span) {
			hasBold = true
			end++
			continue
		}
		if hasBold && isBlankSpan(span) {
			end++
			continue
		}
		break
	}
	if !hasBold {
		return nil, spans
	}
	for end > start && isBlankSpan(spans[end-1]) {
		end--
	}
	restStart := end
	for restStart < len(spans) && isBlankSpan(spans[restStart]) {
		restStart++
	}
	if restStart >= len(spans) {
		return nil, spans
	}
	return spans[start:end], spans[restStart:]
}

func isBoldSpan(span *paperdoc.Span) bool {
	if span == nil || span.Style == nil || span.Style.Series == nil {
		return false
	}
	return stylemodel.Weights[*span.Style.Series] >= 600
}

func isBlankSpan(span *paperdoc.Span) bool {
	return span != nil && span.Type == "text" && span.Text != nil && strings.TrimFunc(*span.Text, unicode.IsSpace) == ""
}

func (p *Paper) cellAnchor(id string) string {
	if p.repeatCopy || p.doc == nil {
		return ""
	}
	if node := p.doc.Nodes[id]; node != nil && node.Type == "table_cell" {
		return `id="` + htmlkit.Escape(id) + `" tabindex="-1" `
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
