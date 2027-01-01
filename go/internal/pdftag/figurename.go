package pdftag

import (
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The name of a figure nobody described is the one the web page gives it: its float's printed label, with the panel it is
// ("Fig. 3(b): Successful Delivery Ratio", "Figure 8, panel 2 of 6"), read from the model by the page's own functions
// (htmlkit). The name of its file, which says little to a reader, is the element's title /T.

// fileTitle is the title of the element of a figure without a description.
func fileTitle(source string) string {
	return "Image " + strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
}

// figureName is an undescribed image's text alternative.
func (b *builder) figureName(item contentItem) string {
	if b.figureNames == nil {
		b.figureNames = map[string]string{}
		for _, n := range b.doc.Nodes {
			if isFloat(n.Type) {
				b.nameFigures(n)
			}
		}
	}
	if name := b.figureNames[item.ID]; name != "" {
		return name
	}
	return htmlkit.UndescribedImage
}

func isFloat(kind string) bool { return containerRoles[kind] == "Aside" }

// nameFigures names the images of a float, but those of the floats inside it.
func (b *builder) nameFigures(n node) {
	nodes := map[string]*paperdoc.Node{}
	float := b.paperNode(n, nodes)
	panels := htmlkit.FloatPanels(float, nodes)
	captions := figures.CaptionGroups(n.Children, func(id string) bool { return b.doc.Nodes[id].Type == "float_caption" })
	english := htmlkit.EnglishOf(&paperdoc.Document{Language: map[string]any{"tag": b.doc.Language.Tag}})
	for _, child := range n.Children {
		label := htmlkit.CaptionLabelNode(nodes[captions[child]], nodes)
		for _, image := range paperdoc.FloatImages([]string{child}, nodes) {
			name := htmlkit.ImageAltSpan(image, label)
			if panel, ok := panels[image]; ok {
				name = htmlkit.PanelAltSpan(label, panel, english)
			}
			b.figureNames[*image.ID] = name
		}
	}
}

// paperNode is a node as the page's functions take it, with what they read of it, and the nodes under it in nodes.
func (b *builder) paperNode(n node, nodes map[string]*paperdoc.Node) *paperdoc.Node {
	made := &paperdoc.Node{ID: n.ID, Type: n.Type, Children: n.Children, Content: paperSpans(n.Content),
		Semantics: &paperdoc.Semantics{PrintedHead: n.Semantics.PrintedHead}}
	if parts := n.Semantics.CaptionParts; parts != nil {
		made.Semantics.PrintedHead = &parts.Head
	}
	for _, panel := range n.Semantics.Panels {
		made.Semantics.Panels = append(made.Semantics.Panels, paperdoc.PanelRef{Caption: panel.Caption, Images: panel.Images})
		if caption, ok := b.doc.Nodes[panel.Caption]; ok && nodes[panel.Caption] == nil {
			b.paperNode(caption, nodes)
		}
	}
	nodes[n.ID] = made
	for _, child := range n.Children {
		if kid, ok := b.doc.Nodes[child]; ok && nodes[child] == nil {
			b.paperNode(kid, nodes)
		}
	}
	return made
}

func paperSpans(items []contentItem) []*paperdoc.Span {
	spans := make([]*paperdoc.Span, 0, len(items))
	for _, item := range items {
		span := &paperdoc.Span{Type: item.Type, Text: &item.Text, ID: &item.ID, Alt: &item.Alt, Decorative: &item.Decorative}
		if item.Grid != nil {
			span.Grid = &paperdoc.Grid{}
			for _, cell := range item.Grid.Cells {
				span.Grid.Cells = append(span.Grid.Cells, &paperdoc.Cell{Content: paperSpans(cell.Content), Children: cell.Children})
			}
		}
		spans = append(spans, span)
	}
	return spans
}
