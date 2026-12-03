package reading

// itemMarkerTaken: a rule the collector marked as a drawn beamer item marker (decision 127: the
// Madrid square, the Frankfurt ball) is no span of the item's text. Its shape and fill colour
// become the item_marker of the block it opens, the item's first paragraph, which the document
// gives its list item as a list marker. A marked rule inside a block already begun opens no item:
// it stays a rule.
func itemMarkerTaken(block *Block, item *FlowItem, size []any) bool {
	if !item.HasItemMarker {
		return false
	}
	if block.ItemMarker != nil || len(block.Content) > 0 {
		return false
	}
	marker := &ItemMarker{Shape: item.ItemMarker}
	if len(size) > 3 && truthy(size[3]) {
		marker.Color, marker.HasColor = size[3], true
	}
	block.ItemMarker = marker
	return true
}

// dropMarkerSpace: the first words of an item whose marker is drawn open its paragraph; the space
// TeX set between the marker and them prints nothing once the marker is the list's.
func dropMarkerSpace(block *Block, item *FlowItem) *FlowItem {
	if block.ItemMarker == nil || len(block.Content) > 0 || item.Space == "" {
		return item
	}
	trimmed := item.Clone()
	trimmed.Space, trimmed.HasSpace = "", true
	return trimmed
}
