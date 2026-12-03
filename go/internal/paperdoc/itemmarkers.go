package paperdoc

// itemMarker is a list item's drawn marker (decision 127: a beamer theme's square or ball): the item_marker the
// reading gave the item's first block, its first paragraph; nil when it has none.
func (b *builder) itemMarker(item *structureNodeIn) *Marker {
	if len(item.content) == 0 || item.content[0].block == nil {
		return nil
	}
	if b.itemMarkers == nil {
		b.itemMarkers = map[string]*Marker{}
		for _, block := range b.allBlocks() {
			if block.marker != nil {
				b.itemMarkers[block.id] = &Marker{Shape: block.marker.Shape, Color: clonePtr(block.marker.Color), Extra: cloneRecord(block.marker.Extra)}
			}
		}
	}
	return b.itemMarkers[*item.content[0].block]
}

// itemMarkerShapes are the shapes a drawn list marker takes: CSS's list-style-type names.
var itemMarkerShapes = map[string]bool{"square": true, "disc": true, "circle": true}

// validateItemMarker: only a list item has a marker, a known shape in an optional fill colour.
func validateItemMarker(node *Node) {
	if _, hasRaw := node.Extra["marker"]; hasRaw {
		fail("Only a list item has a marker")
	}
	if node.Marker == nil {
		return
	}
	if node.Type != "list_item" {
		fail("Only a list item has a marker")
	}
	marker := node.Marker
	if !itemMarkerShapes[marker.Shape] || len(marker.Extra) > 0 || (marker.Color != nil && !ruleColor.MatchString(*marker.Color)) {
		fail("Invalid list item marker")
	}
}
