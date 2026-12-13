package typstsource

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// panelRows is a run of subfigure rows at parts[index]: a paragraph holding a
// row of images (each a panel, the paragraph a row) and the rows after it, or
// consecutive lone image paragraphs (each with its subcaption paragraph where
// one follows), packed into rows of the text width. ok is false elsewhere: an
// ordinary float body renders as before.
func (e *exporter) panelRows(parts []*paperdoc.Node, index int, skipID string) ([][]*floatPanel, int, bool) {
	images, eligible := e.panelParagraph(parts[index])
	if !eligible {
		return nil, 0, false
	}
	if len(images) >= 2 {
		rows := [][]*floatPanel{e.rowPanels(parts[index])}
		consumed := 1
		for next := index + 1; next < len(parts); next++ {
			if parts[next].ID == skipID {
				break
			}
			more, eligible := e.panelParagraph(parts[next])
			if !eligible || len(more) < 2 {
				break
			}
			rows = append(rows, e.rowPanels(parts[next]))
			consumed++
		}
		return rows, consumed, true
	}
	panels := []*floatPanel{}
	consumed := 0
	for at := index; at < len(parts); {
		panel, count, ok := e.singlePanel(parts, at, skipID)
		if !ok {
			break
		}
		panels = append(panels, panel)
		consumed += count
		at += count
		if at < len(parts) && parts[at].ID == skipID {
			break
		}
	}
	if len(panels) < 2 {
		return nil, 0, false
	}
	return packPanels(panels, e.panelContainerWidth(parts[index])), consumed, true
}

// panelContainerWidth is the width a panel row packs into: the column width in a
// two-column setup (a column float's panels would overflow the column at the full
// text width), the text width for a wide float spanning both columns and in a
// one-column setup.
func (e *exporter) panelContainerWidth(first *paperdoc.Node) float64 {
	if e.page.columns <= 1 {
		return e.textWidthPtValue()
	}
	if parent := e.nodes[e.parents[first.ID]]; parent != nil && strings.Contains(e.wideFloatOptions(parent), "parent") {
		return e.textWidthPtValue()
	}
	return e.page.columnWidthPt()
}

// packPanels packs panels into rows of the text width, each row keeping at
// least its first panel (a panel wider than the text width is fitted to it).
func packPanels(panels []*floatPanel, textWidth float64) [][]*floatPanel {
	rows := [][]*floatPanel{}
	row := []*floatPanel{}
	width := 0.0
	for _, panel := range panels {
		if len(row) > 0 && width+panelGutterPt+panel.width > textWidth {
			rows = append(rows, row)
			row, width = nil, 0
		}
		if len(row) > 0 {
			width += panelGutterPt
		}
		row = append(row, panel)
		width += panel.width
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	return rows
}

// panelParagraph reports a paragraph that is only images and the text of their
// subcaptions (whitespace before the first image aside), and its images.
func (e *exporter) panelParagraph(node *paperdoc.Node) ([]*paperdoc.Span, bool) {
	if node.Type != "paragraph" || len(e.bibliography[node.ID]) > 0 || e.headSkips[node.ID] > 0 {
		return nil, false
	}
	if _, heading := e.headingInfo[node.ID]; heading || e.algorithmParagraph(node) {
		return nil, false
	}
	images := []*paperdoc.Span{}
	for _, span := range node.Content {
		switch span.Type {
		case "image":
			if span.WidthSP == nil {
				return nil, false
			}
			images = append(images, span)
		case "text":
			if len(images) == 0 && strip(ptrText(span.Text)) != "" {
				return nil, false
			}
		case "math":
			if len(images) == 0 {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	return images, len(images) > 0
}

// rowPanels splits a row paragraph at its images: each panel is an image and
// the spans of the subcaption after it, up to the next image.
func (e *exporter) rowPanels(node *paperdoc.Node) []*floatPanel {
	panels := []*floatPanel{}
	var panel *floatPanel
	for _, span := range node.Content {
		if span.Type == "image" {
			panel = &floatPanel{node: node, width: e.imageWidthPt(span), anchors: len(panels) == 0}
			panels = append(panels, panel)
		}
		if panel != nil {
			panel.spans = append(panel.spans, span)
		}
	}
	return panels
}

// singlePanel is a lone image paragraph at parts[index] and, where a short
// caption paragraph follows it with a panel picture or the float's end after
// that, that subcaption. ok is false for any other paragraph.
func (e *exporter) singlePanel(parts []*paperdoc.Node, index int, skipID string) (*floatPanel, int, bool) {
	node := parts[index]
	images, eligible := e.panelParagraph(node)
	if !eligible || len(images) != 1 {
		return nil, 0, false
	}
	panel := &floatPanel{node: node, width: e.imageWidthPt(images[0])}
	if caption := e.panelCaption(parts, index, skipID); caption != nil {
		panel.caption = caption
		return panel, 2, true
	}
	return panel, 1, true
}

// panelCaption is the subcaption paragraph after the lone image at
// parts[index], where one stands there and a panel paragraph or the float's
// end follows it: a descriptive paragraph of an ordinary figure is no caption.
func (e *exporter) panelCaption(parts []*paperdoc.Node, index int, skipID string) *paperdoc.Node {
	if index+1 >= len(parts) || parts[index+1].ID == skipID {
		return nil
	}
	caption := parts[index+1]
	if !e.captionParagraph(caption) {
		return nil
	}
	after := index + 2
	if after >= len(parts) || parts[after].ID == skipID {
		return caption
	}
	if _, panel := e.panelParagraph(parts[after]); panel {
		return caption
	}
	return nil
}

// captionParagraph reports a short text-only paragraph: a subcaption, not the
// prose that follows an ordinary figure's picture.
func (e *exporter) captionParagraph(node *paperdoc.Node) bool {
	if node.Type != "paragraph" || len(e.bibliography[node.ID]) > 0 || e.headSkips[node.ID] > 0 {
		return false
	}
	if _, heading := e.headingInfo[node.ID]; heading || e.algorithmParagraph(node) {
		return false
	}
	for _, span := range node.Content {
		switch span.Type {
		case "text", "math", "reference":
		default:
			return false
		}
	}
	text := strip(plain(node))
	return text != "" && size(text) <= 200
}

// panelGrid is one subfigure row: a grid of its panels at their recorded
// widths, each panel its image over its subcaption, centred as LaTeX centres it.
// A model row wider than the recorded reference was several LaTeX rows
// (stacked panels in one paragraph): split it at the recorded widths rather
// than setting every panel at its recorded width in one over-wide row
// (figures.go).
func (e *exporter) panelGrid(row []*floatPanel) string {
	widths := make([]float64, len(row))
	for index, panel := range row {
		widths[index] = panel.width
	}
	container := e.textWidthPtValue()
	if len(row) > 0 {
		container = e.panelContainerWidth(row[0].node)
	}
	grids := []string{}
	for _, chunk := range panelRowChunks(widths, e.recordedRefWidth(container)) {
		columns := make([]string, len(chunk))
		cells := make([]string, len(chunk))
		for index, panelIndex := range chunk {
			columns[index] = formatPoints(widths[panelIndex])
			cells[index] = "[" + e.panelCell(row[panelIndex]) + "]"
		}
		grids = append(grids, "#grid(columns: ("+strings.Join(columns, ", ")+",), column-gutter: "+
			formatPoints(panelGutterPt)+", "+strings.Join(cells, ", ")+")")
	}
	return strings.Join(grids, "\n")
}

func (e *exporter) panelCell(panel *floatPanel) string {
	return "#align(center)[" + e.panelBody(panel) + "]"
}

func (e *exporter) panelBody(panel *floatPanel) string {
	if panel.spans != nil {
		return e.rowPanelBody(panel)
	}
	body := strip(e.paragraph(panel.node))
	if panel.caption != nil {
		body = joinPresent("\n", body, strip(e.paragraph(panel.caption)))
	}
	return body
}

// rowPanelBody is a row paragraph panel's body: its image and subcaption spans,
// with the paragraph's labels before its first panel.
func (e *exporter) rowPanelBody(panel *floatPanel) string {
	body := strip(e.inline(panel.spans, panel.node.ID, 0))
	if panel.anchors {
		if anchors := e.anchors(panel.node); anchors != "" {
			body = anchors + " " + body
		}
	}
	return body
}

// longTableShow is the scoped rule a long table's float carries: its figure
// breaks across pages (a figure does not by default, and a table taller
// than the page space left was piled past the bottom margin), while the
// figure keeps its kind: table for the acceptance counts.
const longTableShow = "#show figure.where(kind: table): it => { set block(breakable: true); it }"
