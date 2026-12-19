package paperdoc

import "slices"

// WhiteFormula finds the single unlinked inline formula inside an otherwise
// white paragraph on bare paper. This checks the shape of the document only.
// The converter must also prove the formula's own paint from its shipped glyph.
func WhiteFormula(doc *Document, block *Node) (*Span, int64) {
	if doc == nil || block == nil || block.Type != "paragraph" || len(block.Content) < 3 {
		return nil, 0
	}
	paint, _ := doc.Extra["text_paint"].(map[string]any)
	inks, _ := paint["inks"].([]any)
	if paint["status"] != "native_text_paint_verified" || !slices.Contains(inks, any("#ffffff")) ||
		paint["canvas"] != nil || paint["backdrops"] != nil {
		return nil, 0
	}
	var formula *Span
	for i, span := range block.Content {
		if span == nil || span.ExternalLink != nil || span.CitationLink != nil || span.Citation != nil || span.BibliographyEntry != nil {
			return nil, 0
		}
		switch span.Type {
		case "text":
			if span.Color == nil || *span.Color != "#ffffff" {
				return nil, 0
			}
		case "math":
			if formula != nil || i == 0 || i == len(block.Content)-1 || span.Node == nil || !plainFormula(span) {
				return nil, 0
			}
			formula = span
		default:
			return nil, 0
		}
	}
	if formula == nil {
		return nil, 0
	}
	node := doc.Nodes[*formula.Node]
	if node == nil || node.Type != "math" || len(node.Children) != 0 {
		return nil, 0
	}
	provenance, _ := node.Extra["provenance"].(map[string]any)
	number, _ := provenance["formula"].(int64)
	if number <= 0 {
		return nil, 0
	}
	return formula, number
}

func plainFormula(span *Span) bool {
	if span.Color != nil && *span.Color != "#ffffff" {
		return false
	}
	for field := range span.Map() {
		if field != "type" && field != "node" && field != "color" {
			return false
		}
	}
	return !hasExtraKey(span.Extra, "color")
}

func (v *validation) validateBlockColor(block *Node, span *Span) {
	if span.Type == "math" && span.Color != nil {
		if allowed, _ := WhiteFormula(v.doc, block); allowed != span {
			fail("Invalid text color")
		}
		return
	}
	validateSpanColor(span)
}
