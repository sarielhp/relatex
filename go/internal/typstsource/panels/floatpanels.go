package panels

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/code"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// panelGutterPt is the space between subfigure panels side by side.
const panelGutterPt = 6.0

// FloatPanel is one panel of a subfigure row: its image at the width the model
// records, and the subcaption printed under it ("(a)" kept, a following caption
// paragraph where the model holds the subcaption apart). Typst sets an image as a
// block of its own, so panels written inline stacked one image per line (13 to
// 28 pages, papers4/1035); in a grid they stand side by side as LaTeX set them.
type FloatPanel struct {
	node    *paperdoc.Node   // the paragraph holding the image
	spans   []*paperdoc.Span // a row paragraph's panel: its image and the spans of its subcaption; nil for a lone image
	headers []*paperdoc.Node // short caption/header paragraphs above a lone image
	caption *paperdoc.Node   // the subcaption paragraph after a lone image
	width   float64          // the image's fitted width, in points
	anchors bool             // carries its row paragraph's labels (its first panel)
	beside  bool             // LaTeX printed its subcaption beside the one of the panel before it (PrintedBeside)
}

// image is the panel's image span, nil when its spans hold none.
func (p *FloatPanel) image() *paperdoc.Span {
	spans := p.spans
	if spans == nil {
		spans = p.node.Content
	}
	for _, span := range spans {
		if span.Type == "image" {
			return span
		}
	}
	return nil
}

// PanelRows is a run of subfigure rows at parts[index]: a paragraph holding a
// row of images (each a panel, the paragraph a row) and the rows after it, or
// consecutive lone image paragraphs (each with its subcaption paragraph where
// one follows), or top-captioned lone-image panels, packed into rows of the text
// width. ok is false elsewhere: an ordinary float body renders as before.
func PanelRows(ctx *core.Ctx, env core.Env, facts *Facts, parts []*paperdoc.Node, index int, skipID string) ([][]*FloatPanel, int, bool) {
	images, eligible := panelParagraph(ctx, env, facts, parts[index])
	if !eligible {
		return topCaptionPanelRows(ctx, env, facts, parts, index, skipID)
	}
	if len(images) >= 2 {
		rows := [][]*FloatPanel{rowPanels(ctx, parts[index])}
		consumed := 1
		for next := index + 1; next < len(parts); next++ {
			if parts[next].ID == skipID {
				break
			}
			more, eligible := panelParagraph(ctx, env, facts, parts[next])
			if !eligible || len(more) < 2 {
				break
			}
			rows = append(rows, rowPanels(ctx, parts[next]))
			consumed++
		}
		return rows, consumed, true
	}
	panels := []*FloatPanel{}
	consumed := 0
	for at := index; at < len(parts); {
		panel, count, ok := singlePanel(ctx, env, facts, parts, at, skipID)
		if !ok {
			break
		}
		if last := len(panels) - 1; last >= 0 && panel.caption != nil && panels[last].caption != nil {
			panel.beside = PrintedBeside(ctx, panels[last].caption, panel.caption)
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
	if rows, ok := placedPanels(ctx, facts, panels); ok {
		return rows, consumed, true
	}
	return packPanels(panels, panelContainerWidth(ctx, facts, parts[index])), consumed, true
}

// panelContainerWidth is the width a panel row packs into: the cell's of a captioned figure beside others, the recorded TeX float
// container width when available, else the column width in a two-column setup or the text
// width for a wide float or a one-column setup.
func panelContainerWidth(ctx *core.Ctx, facts *Facts, first *paperdoc.Node) float64 {
	if facts.CellWidthPt > 0 {
		return facts.CellWidthPt
	}
	var float *paperdoc.Node
	if first != nil {
		float = enclosingFloat(ctx, facts, first.ID)
	}
	if w := floatRecordedWidthPt(float); w > 0 {
		if textWidth := ctx.TextWidthPt(); textWidth > 0 {
			return min(w, textWidth)
		}
		return w
	}
	if facts.Page.Columns <= 1 {
		return ctx.TextWidthPt()
	}
	if float != nil && strings.Contains(ctx.Floats.WideFloatOptions(float), "parent") {
		return ctx.TextWidthPt()
	}
	page := facts.Page
	return page.ColumnWidthPt()
}

// packPanels packs panels into rows of the text width, each row keeping at
// least its first panel (a panel wider than the text width is fitted to it) and
// the panels LaTeX printed beside one another.
func packPanels(panels []*FloatPanel, textWidth float64) [][]*FloatPanel {
	rows := [][]*FloatPanel{}
	row := []*FloatPanel{}
	width := 0.0
	for _, panel := range panels {
		if len(row) > 0 && !panel.beside && width+panelGutterPt+panel.width > textWidth {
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
// subcaptions (whitespace before the first image aside, or the labels of a headedRow), and its images.
func panelParagraph(ctx *core.Ctx, env core.Env, facts *Facts, node *paperdoc.Node) ([]*paperdoc.Span, bool) {
	if node.Type != "paragraph" || facts.inBibliography(node.ID) || facts.HeadSkip(node.ID) > 0 {
		return nil, false
	}
	if facts.isHeading(node.ID) || code.AlgorithmParagraph(env, node) {
		return nil, false
	}
	if signsBetween(ctx, node.Content) {
		return nil, false
	}
	images := []*paperdoc.Span{}
	headed := headedRow(node.Content)
	for _, span := range node.Content {
		switch span.Type {
		case "image":
			if span.WidthSP == nil {
				return nil, false
			}
			images = append(images, span)
		case "text":
			if len(images) == 0 && !headed && strtext.Strip(strtext.PtrText(span.Text)) != "" {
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
	if len(images) > 0 && legendStart(node.Content) < len(node.Content) && legendKey(node.Content, slices.Index(node.Content, images[0])) {
		return nil, false // a line of its own
	}
	return images, len(images) > 0
}

// signsBetween is whether all that stands between the pictures of a paragraph are formulas of signs alone, as the arrows between the steps of a
// process (books/0003, Figure 16.8): no captions, and the pictures and signs stand in lines as printed.
func signsBetween(ctx *core.Ctx, content []*paperdoc.Span) bool {
	signs := 0
	for _, span := range content {
		switch {
		case span.Type == "math" && span.Node != nil && !lettersInFormula.MatchString(strtext.PtrText(ctx.Node(*span.Node).MathML)):
			signs++
		case span.Type == "image", span.Type == "text" && strtext.Strip(strtext.PtrText(span.Text)) == "":
		default:
			return false
		}
	}
	return signs > 0
}

var lettersInFormula = regexp.MustCompile(`>[^<]*[\p{L}\p{N}][^<]*</m`)

// rowPanels splits a row paragraph at its images: each panel is an image and
// the spans of the subcaption after it, up to the next image, or of the label before it in a headedRow. A legend after
// the last picture (legendStart) is of its panel.
func rowPanels(ctx *core.Ctx, node *paperdoc.Node) []*FloatPanel {
	panels := []*FloatPanel{}
	if headedRow(node.Content) {
		start := 0
		for index, span := range node.Content {
			if span.Type == "image" {
				panels = append(panels, &FloatPanel{node: node, width: ctx.ImageWidthPt(span), anchors: start == 0, spans: node.Content[start : index+1]})
				start = index + 1
			}
		}
		return panels
	}
	var panel *FloatPanel
	legend := legendStart(node.Content)
	for index, span := range node.Content {
		if span.Type == "image" && index < legend {
			panel = &FloatPanel{node: node, width: ctx.ImageWidthPt(span), anchors: len(panels) == 0}
			panels = append(panels, panel)
		}
		if panel != nil && (index < legend || !span.LineBreak) { // the line LaTeX broke before the legend is recorded in it
			panel.spans = append(panel.spans, span)
		}
	}
	markPrintedRow(ctx, node, panels)
	return panels
}

// singlePanel is a lone image paragraph at parts[index] and, where a short
// caption paragraph follows it with a panel picture or the float's end after
// that, that subcaption. ok is false for any other paragraph.
func singlePanel(ctx *core.Ctx, env core.Env, facts *Facts, parts []*paperdoc.Node, index int, skipID string) (*FloatPanel, int, bool) {
	node := parts[index]
	images, eligible := panelParagraph(ctx, env, facts, node)
	if !eligible || len(images) != 1 {
		return nil, 0, false
	}
	panel := &FloatPanel{node: node, width: ctx.ImageWidthPt(images[0])}
	if caption := panelCaption(ctx, env, facts, parts, index, skipID); caption != nil {
		panel.caption = caption
		return panel, 2, true
	}
	return panel, 1, true
}

// panelCaption is the subcaption paragraph after the lone image at
// parts[index], where one stands there and a panel paragraph or the float's
// end follows it: a descriptive paragraph of an ordinary figure is no caption.
func panelCaption(ctx *core.Ctx, env core.Env, facts *Facts, parts []*paperdoc.Node, index int, skipID string) *paperdoc.Node {
	if index+1 >= len(parts) || parts[index+1].ID == skipID {
		return nil
	}
	caption := parts[index+1]
	if !captionParagraph(env, facts, caption) {
		return nil
	}
	after := index + 2
	if after >= len(parts) || parts[after].ID == skipID {
		return caption
	}
	if _, panel := panelParagraph(ctx, env, facts, parts[after]); panel {
		return caption
	}
	return nil
}

// captionParagraph reports a short text-only paragraph: a subcaption, not the
// prose that follows an ordinary figure's picture.
func captionParagraph(env core.Env, facts *Facts, node *paperdoc.Node) bool {
	if node.Type != "paragraph" || facts.inBibliography(node.ID) || facts.HeadSkip(node.ID) > 0 {
		return false
	}
	if facts.isHeading(node.ID) || code.AlgorithmParagraph(env, node) {
		return false
	}
	for _, span := range node.Content {
		switch span.Type {
		case "text", "math", "reference":
		default:
			return false
		}
	}
	text := strtext.Strip(markup.Plain(node))
	return text != "" && strtext.Size(text) <= 200
}

// PanelGrid is one subfigure row: a grid of its panels at their recorded
// widths, each panel its image over its subcaption, centred as LaTeX centres it.
// A model row wider than the recorded reference was several LaTeX rows
// (stacked panels in one paragraph): split it at the recorded widths rather
// than setting every panel at its recorded width in one over-wide row
// (figures.go).
func PanelGrid(ctx *core.Ctx, env core.Env, facts *Facts, row []*FloatPanel) string {
	widths := make([]float64, len(row))
	for index, panel := range row {
		widths[index] = panel.width
	}
	if len(row) == 0 {
		return ""
	}
	container := panelContainerWidth(ctx, facts, row[0].node)
	ref := recordedRefWidth(ctx, facts, container, row[0].node)
	if slices.ContainsFunc(row, func(panel *FloatPanel) bool { return panel.beside }) {
		ref = 0 // a row as LaTeX printed it
	}
	images := make([]*paperdoc.Span, len(row))
	for index, panel := range row {
		images[index] = panel.image()
	}
	grids := []string{}
	for _, chunk := range panelChunks(ctx, facts, row[0].node, images, widths, ref) {
		fitted := make([]float64, len(chunk))
		for index, panelIndex := range chunk {
			fitted[index] = widths[panelIndex]
		}
		// Every emitted row is fitted with its gutters to the container, so no row
		// spills the container (a lone wide panel in a two-column page included).
		fitted = fitWidths(fitted, container)
		columns := make([]string, len(chunk))
		cells := make([]string, len(chunk))
		for index, panelIndex := range chunk {
			columns[index] = strtext.FormatPoints(fitted[index])
			cells[index] = "[" + panelCell(ctx, env, row[panelIndex], fitted[index]) + "]"
		}
		grids = append(grids, "#grid(columns: ("+strings.Join(columns, ", ")+",), column-gutter: "+
			strtext.FormatPoints(panelGutterPt)+", "+strings.Join(cells, ", ")+")")
	}
	return strings.Join(grids, "\n")
}

func panelCell(ctx *core.Ctx, env core.Env, panel *FloatPanel, width float64) string {
	return "#align(center)[" + panelBody(ctx, env, panel, width) + "]"
}

// maxTopCaptionHeaders bounds consecutive header paragraphs before one top-captioned image.
const maxTopCaptionHeaders = 3

func topCaptionPanelRows(ctx *core.Ctx, env core.Env, facts *Facts, parts []*paperdoc.Node, index int, skipID string) ([][]*FloatPanel, int, bool) {
	panels := []*FloatPanel{}
	consumed := 0
	for at := index; at < len(parts) && parts[at].ID != skipID; {
		panel, count, ok := topCaptionPanel(ctx, env, facts, parts, at, skipID)
		if !ok {
			break
		}
		panels = append(panels, panel)
		consumed += count
		at += count
	}
	if len(panels) < 2 {
		return nil, 0, false
	}
	if rows, ok := placedPanels(ctx, facts, panels); ok {
		return rows, consumed, true
	}
	container := panelContainerWidth(ctx, facts, panels[0].node)
	ref := recordedRefWidth(ctx, facts, container, panels[0].node)
	return packPanelsByWidth(panels, ref), consumed, true
}

func topCaptionPanel(ctx *core.Ctx, env core.Env, facts *Facts, parts []*paperdoc.Node, index int, skipID string) (*FloatPanel, int, bool) {
	headers := []*paperdoc.Node{}
	at := index
	for at < len(parts) && len(headers) < maxTopCaptionHeaders {
		if parts[at].ID == skipID || !captionParagraph(env, facts, parts[at]) {
			break
		}
		headers = append(headers, parts[at])
		at++
	}
	if len(headers) == 0 || at >= len(parts) || parts[at].ID == skipID {
		return nil, 0, false
	}
	images, ok := panelParagraph(ctx, env, facts, parts[at])
	if !ok || len(images) != 1 {
		return nil, 0, false
	}
	return &FloatPanel{node: parts[at], headers: headers, width: ctx.ImageWidthPt(images[0])}, at - index + 1, true
}

func packPanelsByWidth(panels []*FloatPanel, ref float64) [][]*FloatPanel {
	widths := make([]float64, len(panels))
	for i, panel := range panels {
		widths[i] = panel.width
	}
	chunks := panelRowChunks(widths, ref)
	rows := make([][]*FloatPanel, 0, len(chunks))
	for _, chunk := range chunks {
		row := make([]*FloatPanel, len(chunk))
		for i, panelIndex := range chunk {
			row[i] = panels[panelIndex]
		}
		rows = append(rows, row)
	}
	return rows
}

// panelBody is a panel's headers (when top-captioned), image, and subcaption; a row or shrunk
// lone-image panel sets its image at its fitted column width.
func panelBody(ctx *core.Ctx, env core.Env, panel *FloatPanel, width float64) string {
	if panel.spans != nil {
		return rowPanelBody(ctx, env, panel, width)
	}
	parts := make([]string, 0, len(panel.headers)+2)
	for _, header := range panel.headers {
		parts = append(parts, strtext.Strip(ctx.Renderer().Paragraph(ctx, header, env)))
	}
	if width != panel.width {
		body := rowPanelBody(ctx, env, &FloatPanel{node: panel.node, spans: panel.node.Content, width: panel.width, anchors: true}, width)
		parts = append(parts, body)
	} else {
		parts = append(parts, strtext.Strip(ctx.Renderer().Paragraph(ctx, panel.node, env)))
	}
	if panel.caption != nil {
		parts = append(parts, strtext.Strip(ctx.Renderer().Paragraph(ctx, panel.caption, env)))
	}
	return markup.JoinPresent("\n", parts...)
}

// rowPanelBody is a row paragraph panel's body: its image and subcaption spans,
// with the paragraph's labels before its first panel.
func rowPanelBody(ctx *core.Ctx, env core.Env, panel *FloatPanel, width float64) string {
	spans := panel.spans
	if width != panel.width {
		for _, span := range spans {
			if span.Type == "image" {
				spans = scaledSpans(spans, span, width)
				break
			}
		}
	}
	body := ""
	if legend := legendStart(spans); legend < len(spans) {
		body = strtext.Strip(ctx.Renderer().Inline(ctx, spans[:legend], panel.node.ID, 0, env)) + " \\\n"
		spans = spans[legend:]
	}
	body += strtext.Strip(ctx.Renderer().Inline(ctx, spans, panel.node.ID, 0, env))
	if panel.anchors {
		if anchors := ctx.AnchorPlacer().Anchors(panel.node.ID); anchors != "" {
			body = anchors + " " + body
		}
	}
	return body
}

// LongTableShow is the scoped rule a long table's float carries: its figure
// breaks across pages (a figure does not by default, and a table taller
// than the page space left was piled past the bottom margin), while the
// figure keeps its kind: table for the acceptance counts. One that a page has
// room for goes to the next page whole: it was cut between the rows of its
// heading (papers5/1255). The room of a figure in the text (relatex-setup) is
// set here again, for layout makes a container; it is a block too, which a
// figure keeps whole unless told so first (papers6/0922).
const LongTableShow = "#show figure.where(kind: table): it => { set block(breakable: true); v(ltd-room, weak: true); layout(size => { " +
	"set block(breakable: measure(block(width: size.width, it)).height > size.height); it }); v(ltd-room, weak: true) }"
