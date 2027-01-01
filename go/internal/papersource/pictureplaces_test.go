package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func sizedImage(id string, width, height int64) *paperdoc.Span {
	return &paperdoc.Span{Type: "image", ID: &id, WidthSP: &width, HeightSP: &height}
}

// picturePlaces are the recorded places of a document's only float.
func picturePlaces(images []*paperdoc.Span, pages []picturePage) []any {
	float := &paperdoc.Node{}
	run, ok := placeRuns(map[*paperdoc.Node][]*paperdoc.Span{float: images}, []*paperdoc.Node{float}, pages)[float]
	if !ok {
		return nil
	}
	return recordedPlaces(images, run.boxes)
}

// Two columns of two pictures: the boxes of the page are in the order TeX shipped them, down the first column and then the second.
func TestPicturePlaces(t *testing.T) {
	page := picturePage{{100000, 200000, 150000, 230000}, {100000, 240000, 150100, 270000}, {160000, 200000, 210000, 230000}, {160000, 240000, 210000, 270000}}
	images := []*paperdoc.Span{sizedImage("a", 50000, 30000), sizedImage("b", 50000, 30000), sizedImage("c", 50000, 30000), sizedImage("d", 50000, 30000)}
	places := picturePlaces(images, []picturePage{{{0, 0, 7000, 7000}}, page})
	if len(places) != 4 {
		t.Fatalf("no places: %v", places)
	}
	if last := places[3].(map[string]any); last["image"] != "d" || last["x_sp"] != int64(60000) || last["y_sp"] != int64(40000) {
		t.Errorf("the last picture is at %v", last)
	}
}

// A picture turned by -90 degrees hangs below its line; its height is the whole of it (books/0003, Figure 36.3).
func TestPicturePlacesOfATurnedPicture(t *testing.T) {
	turned := sizedImage("a", 30000, 50000)
	turned.DepthSP = new(int64(50000))
	page := picturePage{{0, 10000, 30000, 60000}, {40000, 0, 120000, 70000}}
	if places := picturePlaces([]*paperdoc.Span{turned, sizedImage("b", 80000, 70000)}, []picturePage{page}); len(places) != 2 {
		t.Errorf("places %v", places)
	}
}

func TestPicturePlacesThatAreNotSure(t *testing.T) {
	images := []*paperdoc.Span{sizedImage("a", 50000, 30000), sizedImage("b", 50000, 30000)}
	beside := picturePage{{0, 0, 50000, 30000}, {60000, 0, 110000, 30000}}
	under := picturePage{{0, 0, 50000, 30000}, {0, 40000, 50000, 70000}}
	if places := picturePlaces(images, []picturePage{beside, under}); places != nil {
		t.Errorf("two floats of the same sizes stand otherwise: %v", places)
	}
	if places := picturePlaces(images, []picturePage{beside, {{5000000, 9000, 5050000, 39000}, {5060000, 9000, 5110000, 39000}}}); len(places) != 2 {
		t.Errorf("two floats that stand alike: %v", places)
	}
	if places := picturePlaces(images, []picturePage{{{0, 0, 50000, 900000}, {60000, 0, 110000, 900000}}}); places != nil {
		t.Errorf("pictures of another size: %v", places)
	}
}

// Two equal pictures side by side are not the first two of three under one another, which are another float's (papers6/0755).
func TestPicturePlacesOfAnotherFloat(t *testing.T) {
	beside := picturePage{{0, 0, 50000, 30000}, {60000, 0, 110000, 30000}}
	three := picturePage{{0, 0, 50000, 30000}, {0, 40000, 50000, 70000}, {0, 80000, 50000, 110000}}
	image := func(name string) *paperdoc.Span { return sizedImage(name, 50000, 30000) }
	two, other := &paperdoc.Node{}, &paperdoc.Node{}
	floats := map[*paperdoc.Node][]*paperdoc.Span{two: {image("a"), image("b")}, other: {image("c"), image("d"), image("e")}}
	places := placeRuns(floats, nil, []picturePage{three, beside})
	if len(places[two].boxes) != 2 || places[two].boxes[1][0] != 60000 || len(places[other].boxes) != 3 {
		t.Errorf("the places are %v", places)
	}
}

// Two pictures side by side and one under them, all of one size, in two floats: the first float is not the second and the third picture
// (books/0003, Figures 18.10 and 18.11).
func TestPicturePlacesBeforeAFloatOfOnePicture(t *testing.T) {
	image := func(name string) *paperdoc.Span { return sizedImage(name, 50000, 30000) }
	pages := []picturePage{{{0, 0, 50000, 30000}, {60000, 0, 110000, 30000}, {30000, 40000, 80000, 70000}}}
	two, one := &paperdoc.Node{}, &paperdoc.Node{}
	floats := map[*paperdoc.Node][]*paperdoc.Span{two: {image("a"), image("b")}}
	if places := placeRuns(floats, []*paperdoc.Node{two}, pages); places[two].boxes != nil {
		t.Errorf("alone the float is at %v", places[two])
	}
	floats[one] = []*paperdoc.Span{image("c")}
	places := placeRuns(floats, []*paperdoc.Node{two, one}, pages)
	if len(places[two].boxes) != 2 || places[two].boxes[1] != [4]int64{60000, 0, 110000, 30000} {
		t.Errorf("the places are %v", places)
	}
}

// Two grids of two rows and two pictures side by side, all of one size: the third float is neither row of a grid nor what lies between them
// (papers/0101).
func TestPicturePlacesInTheOrderOfTheFloats(t *testing.T) {
	image := func(name string) *paperdoc.Span { return sizedImage(name, 50000, 30000) }
	grid := picturePage{{0, 0, 50000, 30000}, {60000, 0, 110000, 30000}, {0, 40000, 50000, 70000}, {60000, 40000, 110000, 70000}}
	first, second, third := &paperdoc.Node{}, &paperdoc.Node{}, &paperdoc.Node{}
	floats := map[*paperdoc.Node][]*paperdoc.Span{first: {image("a"), image("b"), image("c"), image("d")},
		second: {image("e"), image("f"), image("g"), image("h")}, third: {image("i"), image("j")}}
	pages := []picturePage{grid, grid, grid[:2]}
	if places := placeRuns(floats, nil, pages); places[third].boxes != nil {
		t.Errorf("without the order the third float is at %v", places[third])
	}
	places := placeRuns(floats, []*paperdoc.Node{first, second, third}, pages)
	if len(places[first].boxes) != 4 || len(places[second].boxes) != 4 || len(places[third].boxes) != 2 || places[third].boxes[1] != [4]int64{60000, 0, 110000, 30000} {
		t.Errorf("the places are %v", places)
	}
	// Another order cannot be: the places stay as unknown as without it.
	if places := placeRuns(floats, []*paperdoc.Node{third, first, second}, pages[:2]); places[third].boxes != nil {
		t.Errorf("in an order that cannot be, the third float is at %v", places[third])
	}
}

// Drawings scaled as boxes are recorded a little larger than printed (papers3/0817); a run of the very sizes goes before.
func TestPicturePlacesOfScaledDrawings(t *testing.T) {
	const pt = 1 << 16
	images := []*paperdoc.Span{sizedImage("a", 102*pt, 93*pt), sizedImage("b", 113*pt, 102*pt)}
	scaled := picturePage{{0, 0, 101 * pt, 91 * pt}, {120 * pt, 0, 233 * pt, 101 * pt}}
	if places := picturePlaces(images, []picturePage{scaled}); len(places) != 2 {
		t.Errorf("no places of scaled drawings: %v", places)
	}
	under := picturePage{{0, 0, 102 * pt, 93 * pt}, {0, 100 * pt, 113 * pt, 202 * pt}}
	places := picturePlaces(images, []picturePage{scaled, under})
	if len(places) != 2 || places[1].(map[string]any)["x_sp"] != int64(0) {
		t.Errorf("the run of the very sizes is not taken: %v", places)
	}
}

// The order is that of the document's tree: its list of blocks has no floats.
func TestFloatOrder(t *testing.T) {
	first, second := &paperdoc.Node{Type: "figure_float"}, &paperdoc.Node{Type: "figure_float"}
	document := &paperdoc.Document{Root: "root", BlockOrder: []string{"words"}, Nodes: map[string]*paperdoc.Node{
		"root": {Children: []string{"section", "b"}}, "section": {Children: []string{"words", "z"}}, "words": {}, "z": first, "b": second}}
	images := []*paperdoc.Span{sizedImage("i", 1, 1)}
	order := floatOrder(document, map[*paperdoc.Node][]*paperdoc.Span{second: images, first: images})
	if len(order) != 2 || order[0] != first || order[1] != second {
		t.Errorf("the order is %v", order)
	}
}

// A drawing beside another one, with the boxes TikZ set inside it recorded between them (papers3/0773).
func TestPicturePlacesOfDrawingsWithBoxesInside(t *testing.T) {
	page := picturePage{{0, 0, 50000, 30000}, {20000, 9000, 20000, 9000}, {20000, 5000, 28000, 12000}, {60000, 0, 160000, 30000}, {70000, 9000, 78000, 12000}}
	images := []*paperdoc.Span{sizedImage("a", 50000, 30000), sizedImage("b", 100000, 30000)}
	places := picturePlaces(images, []picturePage{page})
	if len(places) != 2 || places[1].(map[string]any)["x_sp"] != int64(60000) {
		t.Errorf("the places are %v", places)
	}
}

// The page shows the picture of papers4/1538 with its recorded width, 0.2 pt wider than its box in print.
func TestAPlaceIsAsWideAsItsPicture(t *testing.T) {
	images := []*paperdoc.Span{sizedImage("a", 26641613, 8354048), sizedImage("b", 11511808, 4670464)}
	places := picturePlaces(images, []picturePage{{{0, 0, 26628500, 8354048}, {0, 9000000, 11511808, 13670464}}})
	if len(places) != 2 || places[0].(map[string]any)["width_sp"] != int64(26641613) {
		t.Errorf("places: %v", places)
	}
}

func TestSideBySideBlockPlaces(t *testing.T) {
	const pt = 1 << 16
	nodes := map[string]*paperdoc.Node{
		"a": {ID: "a", Type: "paragraph"},
		"b": {ID: "b", Type: "paragraph"},
		"c": {ID: "c", Type: "paragraph"},
	}
	float := &paperdoc.Node{ID: "f", Type: "figure_float", Children: []string{"a", "b", "c"}}
	boxes := map[string]blockBox{
		"a": {page: 3, box: [4]int64{50 * pt, 100 * pt, 90 * pt, 110 * pt}, started: true},
		"b": {page: 3, box: [4]int64{150 * pt, 100 * pt, 190 * pt, 110 * pt}, started: true},
		"c": {page: 3, box: [4]int64{50 * pt, 130 * pt, 190 * pt, 140 * pt}, started: true},
	}
	side := sideBySideBlockPlaces(float, nodes, 3, boxes)
	if len(side) != 2 {
		t.Fatalf("expected 2 side-by-side blocks, got %v", side)
	}
	if len(sideBySideBlockPlaces(float, nodes, 4, boxes)) != 0 {
		t.Errorf("expected none on another page")
	}
}

// A drawing without a letter is recorded apart, with the number of the pictures before it and before its end; what stands inside it is no picture.
func TestDrawingsWithoutLettersStandAmongThePictures(t *testing.T) {
	page := withDrawings([][]int64{{0, 0, 5, 5}, {20, 0, 25, 5}, {-40, -40, 60, 60}}, [][]int64{{10, 0, 15, 5, 1, 1}, {30, 0, 35, 5, 2, 3}})
	if want := (picturePage{{0, 0, 5, 5}, {10, 0, 15, 5}, {20, 0, 25, 5}, {30, 0, 35, 5}}); !slices.EqualFunc(page, want, slices.Equal) {
		t.Errorf("the pictures of the page: %v", page)
	}
}
