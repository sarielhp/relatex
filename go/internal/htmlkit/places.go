package htmlkit

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// BlockPlacesKey is the field of a float's semantics with printed boxes of non-image children that stand side by side.
const BlockPlacesKey = "block_places"

// Place is the printed box of a picture among those of its float.
type Place struct{ Left, Top, Right, Bottom int64 }

// with is the box around both.
func (p Place) with(other Place) Place {
	return Place{min(p.Left, other.Left), min(p.Top, other.Top), max(p.Right, other.Right), max(p.Bottom, other.Bottom)}
}

// picturePlaces are a float's places by the span of the picture.
func picturePlaces(float *paperdoc.Node) map[string]Place {
	return extraPlaces(float, paperdoc.PlacesKey, "image")
}

// BlockPlaces are the printed boxes of a float's non-image children recorded under BlockPlacesKey.
func BlockPlaces(float *paperdoc.Node) map[string]Place {
	return extraPlaces(float, BlockPlacesKey, "node")
}

func extraPlaces(float *paperdoc.Node, key, idKey string) map[string]Place {
	if float.Semantics == nil {
		return nil
	}
	places := map[string]Place{}
	rows, _ := float.Semantics.Extra[key].([]any)
	for _, row := range rows {
		fields, _ := row.(map[string]any)
		id, _ := fields[idKey].(string)
		if id == "" {
			continue
		}
		left, top := spField(fields, "x_sp"), spField(fields, "y_sp")
		places[id] = Place{left, top, left + spField(fields, "width_sp"), top + spField(fields, "height_sp")}
	}
	return places
}

func spField(fields map[string]any, name string) int64 {
	value, _ := fields[name].(int64)
	return value
}

// PictureCell is what a float shows in one place: a picture, or several, and the words that belong to them. Words is whether a
// picture of a paragraph is followed by words there. Math is whether the cell is a display_math sign between two pictures. Rule is
// whether a line across follows the picture's row in its paragraph.
type PictureCell struct {
	Children []string
	Place    Place
	Words    bool
	Math     bool
	Rule     bool
}

// PictureCells are the cells of a float whose pictures were all placed, in the document's order; nil for any other float. Words
// belong to the picture before them, or to the one after them where the float begins with words; a formula in a display between two
// side-by-side pictures gets the gap between them as its cell (papers3/0817), and otherwise the float has no cells. A caption is of
// a cell only in a float with several.
func PictureCells(float *paperdoc.Node, nodes map[string]*paperdoc.Node) []PictureCell {
	places := picturePlaces(float)
	if len(places) == 0 {
		return nil
	}
	children := cellChildren(float, nodes)
	var cells []PictureCell
	var waiting []string
	leading := false
	for index, child := range children {
		images := paperdoc.FloatImages([]string{child}, nodes)
		switch {
		case nodes[child] != nil && nodes[child].Type == "display_math":
			gap, ok := mathGap(cells, children, index, nodes, places)
			if !ok {
				return nil
			}
			cells = append(cells, PictureCell{Children: []string{child}, Place: gap, Math: true})
		case len(images) > 0:
			place, ok := placeOf(images, places)
			if !ok {
				return nil
			}
			cells = append(cells, PictureCell{Children: append(waiting, child), Place: place})
			waiting = nil
		case index == 0 || leading:
			leading = true
			waiting = append(waiting, child)
		default:
			last := &cells[len(cells)-1]
			last.Children = append(last.Children, child)
		}
	}
	if len(waiting) > 0 {
		return nil
	}
	return cells
}

// mathGap is the horizontal gap between the picture before a display_math node and the one after it when they stand side by side.
func mathGap(cells []PictureCell, children []string, index int, nodes map[string]*paperdoc.Node, places map[string]Place) (Place, bool) {
	if len(cells) == 0 || cells[len(cells)-1].Math || index+1 >= len(children) {
		return Place{}, false
	}
	nextImages := paperdoc.FloatImages([]string{children[index+1]}, nodes)
	if len(nextImages) == 0 {
		return Place{}, false
	}
	next, ok := placeOf(nextImages, places)
	prev := cells[len(cells)-1].Place
	if !ok || next.Left <= prev.Right {
		return Place{}, false
	}
	top, bottom := max(prev.Top, next.Top), min(prev.Bottom, next.Bottom)
	if bottom <= top {
		return Place{}, false
	}
	return Place{Left: prev.Right, Top: top, Right: next.Left, Bottom: bottom}, true
}

func placeOf(images []*paperdoc.Span, places map[string]Place) (Place, bool) {
	var around Place
	for index, image := range images {
		if image.ID == nil {
			return Place{}, false
		}
		place, ok := places[*image.ID]
		if !ok {
			return Place{}, false
		}
		if index == 0 {
			around = place
		}
		around = around.with(place)
	}
	return around, true
}

// cellChildren are a float's children but its only caption.
func cellChildren(float *paperdoc.Node, nodes map[string]*paperdoc.Node) []string {
	var others, captions []string
	for _, child := range float.Children {
		if node := nodes[child]; node != nil && node.Type == "float_caption" {
			captions = append(captions, child)
		} else {
			others = append(others, child)
		}
	}
	if len(captions) > 1 {
		return float.Children
	}
	return others
}

// ParagraphCells are the pictures of a paragraph of a float as cells, by the ids of their spans; none for a paragraph with a single
// picture. Words after a picture are its caption where each picture has some (papers/0045); a paragraph with other words has no cells.
// Its only children may be the formulas of the words.
func ParagraphCells(float, node *paperdoc.Node, nodes map[string]*paperdoc.Node) []PictureCell {
	places := picturePlaces(float)
	if node == nil || node.Type != "paragraph" || len(places) == 0 ||
		slices.ContainsFunc(node.Children, func(child string) bool { return nodes[child] == nil || nodes[child].Type != "math" }) {
		return nil
	}
	cells, ok := spanCells(node.Content, places)
	if !ok || len(cells) < 2 {
		return nil
	}
	for _, cell := range cells {
		if cell.Words != cells[0].Words {
			return nil
		}
	}
	return cells
}

// rowEnds is whether the next picture begins a new row, below the last one and not at its right.
func rowEnds(last Place, rest []*paperdoc.Span, places map[string]Place) bool {
	next := slices.IndexFunc(rest, func(span *paperdoc.Span) bool { return span.Type == "image" })
	if next < 0 || rest[next].ID == nil {
		return false
	}
	place, ok := places[*rest[next].ID]
	return ok && place.Top >= last.Bottom && place.Left <= last.Left
}

func spanCells(content []*paperdoc.Span, places map[string]Place) ([]PictureCell, bool) {
	var cells []PictureCell
	for index, span := range content {
		switch {
		case span.Type == "image" && span.ID != nil:
			place, ok := places[*span.ID]
			if !ok {
				return nil, false
			}
			cells = append(cells, PictureCell{Children: []string{*span.ID}, Place: place})
		case span.Type == "text" && (span.Text == nil || strings.TrimSpace(*span.Text) == ""):
		case len(cells) > 0 && paperdoc.AcrossRule(span) && rowEnds(cells[len(cells)-1].Place, content[index+1:], places):
			cells[len(cells)-1].Rule = true
		case len(cells) == 0 || span.Type == "table_grid" || span.Type == "image":
			return nil, false
		default:
			cells[len(cells)-1].Words = true
		}
	}
	return cells, true
}
