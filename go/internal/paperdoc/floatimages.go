package paperdoc

// PlacesKey is the field of a float's semantics with the printed places of its pictures: for each the id of its span and its box
// from the left and top of them all, in scaled points.
const PlacesKey = "places"

// FloatImages are the images of the nodes a float holds that are not decorative (one that is silent for its figure's description is not, decision 256), but those of floats and captions inside it.
func FloatImages(ids []string, nodes map[string]*Node) []*Span {
	return imagesBelow(ids, nodes, nil)
}

func holdsImages(node *Node) bool {
	if node == nil {
		return false
	}
	switch node.Type {
	case "figure_float", "table_float", "float_caption":
		return false
	}
	return true
}

func imagesBelow(ids []string, nodes map[string]*Node, images []*Span) []*Span {
	for _, id := range ids {
		node := nodes[id]
		if !holdsImages(node) {
			continue
		}
		images = imagesOf(node.Content, nodes, images)
		images = imagesBelow(node.Children, nodes, images)
	}
	return images
}

func imagesOf(spans []*Span, nodes map[string]*Node, images []*Span) []*Span {
	for _, span := range spans {
		if span == nil {
			continue
		}
		if span.Type == "image" {
			if span.Decorative == nil || !*span.Decorative || span.AltProvenance != nil && *span.AltProvenance == Grouped {
				images = append(images, span)
			}
			continue
		}
		if span.Grid != nil {
			images = imagesInCells(span.Grid, nodes, images)
		}
	}
	return images
}

func imagesInCells(grid *Grid, nodes map[string]*Node, images []*Span) []*Span {
	if grid == nil {
		return images
	}
	for _, cell := range grid.Cells {
		if cell == nil {
			continue
		}
		images = imagesOf(cell.Content, nodes, images)
		images = imagesBelow(cell.Children, nodes, images)
	}
	return images
}
