package htmlkit

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// PicturePlaces are the printed boxes of a float's pictures by the ids of their spans; none for a float whose pictures were not found.
func PicturePlaces(float *paperdoc.Node) map[string]Place {
	if float == nil {
		return nil
	}
	return picturePlaces(float)
}

// TablesBeside are the tables of a paragraph of a float that holds nothing else, when their pictures are printed beside each other: the cells of
// a table that only arranges its tables come one after another in the document, each on a line of its own (books/0003, Figure 20.2). None
// otherwise.
func TablesBeside(float *paperdoc.Node, content []*paperdoc.Span, nodes map[string]*paperdoc.Node) []*paperdoc.Span {
	places := PicturePlaces(float)
	if len(places) == 0 {
		return nil
	}
	var tables []*paperdoc.Span
	var last Place
	for _, span := range content {
		if span.Type == "text" && (span.Text == nil || strings.TrimSpace(*span.Text) == "") {
			continue
		}
		if span.Type != "table_grid" || span.Grid == nil {
			return nil
		}
		images := tableImages(span.Grid, nodes)
		place, ok := placeOf(images, places)
		if !ok || len(images) == 0 || len(tables) > 0 && (place.Left < last.Right || place.Top >= last.Bottom || last.Top >= place.Bottom) {
			return nil
		}
		tables, last = append(tables, span), place
	}
	if len(tables) < 2 {
		return nil
	}
	return slices.Clip(tables)
}

// tableImages are the pictures in the cells of a table.
func tableImages(grid *paperdoc.Grid, nodes map[string]*paperdoc.Node) []*paperdoc.Span {
	var images []*paperdoc.Span
	for _, cell := range grid.Cells {
		for _, span := range cell.Content {
			if span.Type == "image" {
				images = append(images, span)
			}
		}
		images = append(images, paperdoc.FloatImages(cell.Children, nodes)...)
	}
	return images
}
