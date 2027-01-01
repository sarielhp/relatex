package pdftag

import "testing"

// A grid's pictures painted at one factor are placed together, and only when one run of objects fits.
func TestScaledGridPictures(t *testing.T) {
	grid := &tableGrid{Cells: []tableCell{{ID: "a", Content: []contentItem{{Type: "image", ID: "i"}}},
		{ID: "b", Content: []contentItem{{Type: "image", ID: "j"}}}}}
	first, second := imageLeaf("a", 0, grid.Cells[0].Content[0]), imageLeaf("b", 0, grid.Cells[1].Content[0])
	images := []imagePiece{{leaf: first, page: 1, size: [2]float64{100, 50}}, {leaf: second, page: 1, size: [2]float64{60, 50}}}
	form := func(w, h float64) item { return item{kind: kindObject, xobject: "Form", size: [2]float64{w, h}} }
	for name, c := range map[string]struct {
		items []item
		want  int
	}{
		"one factor":    {[]item{form(70, 35), form(42, 35)}, 2},
		"two factors":   {[]item{form(70, 35), form(30, 25)}, 0},
		"two such runs": {[]item{form(70, 35), form(42, 35), form(70, 35), form(42, 35)}, 0},
	} {
		page := &prepared{items: c.items, objects: map[int]string{}}
		placeScaledGrids([]*prepared{page}, []*tableGrid{grid}, images, nil)
		if len(page.objects) != c.want {
			t.Errorf("%s: placed %v, want %d", name, page.objects, c.want)
		}
	}
}
