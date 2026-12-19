package paperdoc

import (
	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/inline"
)

// FigureStems returns every figure of the document named in reading order (including rich table
// grids in display order and QED symbol images), walking typed nodes directly and serializing only
// table_grid spans that need display-row expansion.
func (doc *Document) FigureStems(root string) *figures.Names {
	if doc == nil {
		return figures.New()
	}
	refs := make([]figures.SpanRef, 0)
	for _, id := range doc.BlockOrder {
		node := doc.Nodes[id]
		if node == nil {
			continue
		}
		refs = appendFigureRefs(root, refs, node.Content)
	}
	return figures.StemsOf(refs)
}

func appendFigureRefs(root string, refs []figures.SpanRef, content []*Span) []figures.SpanRef {
	for _, span := range content {
		if span == nil {
			continue
		}
		if span.Type == "table_grid" {
			for _, flat := range inline.Flat(root, []any{span.Map()}, true) {
				refs = appendRawFigureRef(refs, flat)
			}
			continue
		}
		if span.Type == "image" {
			refs = append(refs, figures.SpanRef{Asset: textOf(span.Asset), Source: textOf(span.Source)})
		}
		if span.Type == "symbol" && span.Image != nil {
			refs = append(refs, figures.SpanRef{Asset: textOf(span.Image.Asset), Source: textOf(span.Image.Source)})
		}
	}
	return refs
}

func appendRawFigureRef(refs []figures.SpanRef, span map[string]any) []figures.SpanRef {
	if span["type"] == "image" {
		asset, _ := span["asset"].(string)
		source, _ := span["source"].(string)
		refs = append(refs, figures.SpanRef{Asset: asset, Source: source})
	}
	if mark, ok := span["image"].(map[string]any); ok && span["type"] == "symbol" {
		asset, _ := mark["asset"].(string)
		source, _ := mark["source"].(string)
		refs = append(refs, figures.SpanRef{Asset: asset, Source: source})
	}
	return refs
}
