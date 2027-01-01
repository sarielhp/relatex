package pdftag

import (
	"slices"
	"testing"
)

func TestPagesByDistanceVisitsEveryPageOnce(t *testing.T) {
	pages := []*prepared{{number: 1}, {number: 2}, {number: 3}, {number: 4}}
	got := pagesByDistance(pages, 1)
	if len(got) != 4 || got[0].number != 1 || got[1].number != 2 || got[2].number != 3 || got[3].number != 4 {
		t.Fatalf("pagesByDistance(4, 1) = %v, want [1 2 3 4]", pageNumbers(got))
	}
	mid := pagesByDistance(pages, 2)
	if len(mid) != 4 || mid[0].number != 2 || mid[1].number != 1 || mid[2].number != 3 || mid[3].number != 4 {
		t.Fatalf("pagesByDistance(4, 2) = %v, want [2 1 3 4]", pageNumbers(mid))
	}
}

func pageNumbers(pages []*prepared) []int {
	nums := make([]int, len(pages))
	for i, p := range pages {
		nums[i] = p.number
	}
	return nums
}

func TestClaimPrefersClosestMatchAndClippedFormBox(t *testing.T) {
	page := &prepared{
		number:  1,
		objects: map[int]string{},
		items: []item{
			{kind: kindObject, xobject: "Image", size: [2]float64{20.8, 10.6}},
			{kind: kindObject, xobject: "Image", size: [2]float64{20.0, 10.0}},
			{kind: kindObject, xobject: "Form", size: [2]float64{100.0, 100.0}, box: bounds{10, 20, 40, 35}, boxed: true},
		},
	}
	if idx, ok := page.claim(imagePiece{size: [2]float64{20, 10}}); !ok || idx != 1 {
		t.Fatalf("claim exact = (%d, %v), want (1, true)", idx, ok)
	}
	if idx, ok := page.claim(imagePiece{size: [2]float64{30, 15}}); !ok || idx != 2 {
		t.Fatalf("claim clipped Form = (%d, %v), want (2, true)", idx, ok)
	}
}

func TestFormGlyphsAppliesFormMatrixAndClip(t *testing.T) {
	const ref = "10 0 R"
	file := &pdfFile{
		objects: qpdfObjects{},
		patch:   qpdfObjects{objectKey(ref): testStream(nil)},
	}
	dict := pdfDict{
		"/Subtype": pdfStringValue("/Form"),
		"/Matrix":  pdfArray{pdfNumber("2"), pdfNumber("0"), pdfNumber("0"), pdfNumber("2"), pdfNumber("5"), pdfNumber("7")},
		"/BBox":    pdfArray{pdfNumber("0"), pdfNumber("0"), pdfNumber("10"), pdfNumber("10")},
	}
	in := newInterpreter(file, pdfDict{})
	in.state.ctm = matrix{1, 0, 0, 1, 10, 20}
	in.state.clip = bounds{1, 2, 30, 40}
	in.state.clipped = true
	inner, err := in.formGlyphs(ref, dict)
	if err != nil {
		t.Fatal(err)
	}
	wantCTM := matrix{2, 0, 0, 2, 15, 27}
	if inner.state.ctm != wantCTM {
		t.Fatalf("inner CTM = %v, want %v", inner.state.ctm, wantCTM)
	}
	if !inner.state.clipped || inner.state.clip != in.state.clip {
		t.Fatalf("inner clip = (%v, %v), want (%v, true)", inner.state.clip, inner.state.clipped, in.state.clip)
	}
}

// A graphic trimmed or given a larger bounding box without clip is painted whole (papers6 0418, slides 0016),
// a clipped one as typeset.
func TestPaintedWholeOfAnUnclippedGraphic(t *testing.T) {
	set := &imagePlacement{Matrix: []float64{0.5, 0, 0, 0.5, 0, 0}, SourceBox: []float64{0, 0, 779, 595}}
	image := imagePiece{size: [2]float64{400, 300}, whole: paintedWhole(set)}
	painted := item{kind: kindObject, xobject: "Form", size: [2]float64{389.5, 297.5}}
	if _, ok := image.match(painted); !ok {
		t.Fatalf("whole %v does not match the painted form", image.whole)
	}
	set.Clip = true
	if whole := paintedWhole(set); whole != ([2]float64{}) {
		t.Fatalf("a clipped graphic has no whole size: %v", whole)
	}
}

// An image bound far from its page must not take a near-sized neighbour's object before the neighbour takes
// its own (books 0003).
func TestPlaceImagesTakesExactSizesFirst(t *testing.T) {
	form := func(w, h float64) item { return item{kind: kindObject, xobject: "Form", size: [2]float64{w, h}} }
	pages := []*prepared{{number: 1, items: []item{form(100, 100)}, objects: map[int]string{}},
		{number: 2, items: []item{form(100.5, 100.3)}, objects: map[int]string{}}}
	images := []imagePiece{{leaf: "far", page: 2, size: [2]float64{100, 100}}, {leaf: "near", page: 2, size: [2]float64{100.5, 100.3}}}
	placeImages(pages, images, nil)
	if pages[0].objects[0] != "far" || pages[1].objects[0] != "near" {
		t.Fatalf("placed %v, %v", pages[0].objects, pages[1].objects)
	}
}

// Two images of one size bound to a page behind them keep document order (books 0003).
func TestPlaceImagesKeepsTwinsInDocumentOrder(t *testing.T) {
	form := func() item { return item{kind: kindObject, xobject: "Form", size: [2]float64{100, 100}} }
	pages := []*prepared{{number: 1, items: []item{form()}, objects: map[int]string{}},
		{number: 2, items: []item{form()}, objects: map[int]string{}}, {number: 3, objects: map[int]string{}}}
	images := []imagePiece{{leaf: "first", page: 3, size: [2]float64{100, 100}}, {leaf: "second", page: 3, size: [2]float64{100, 100}}}
	placeImages(pages, images, nil)
	if pages[0].objects[0] != "first" || pages[1].objects[0] != "second" {
		t.Fatalf("placed %v, %v", pages[0].objects, pages[1].objects)
	}
}

// placeKeyed places images on pages of one object each, given as "key width" on both sides, and returns
// the image of every page, "" for none.
func placeKeyed(objects, uses []keyedPicture) []string {
	var pages []*prepared
	for i, o := range objects {
		pages = append(pages, &prepared{number: i + 1, objects: map[int]string{},
			items: []item{{kind: kindObject, xobject: "Form", key: o.key, size: [2]float64{o.width, 100}}}})
	}
	var images []imagePiece
	for i, u := range uses {
		images = append(images, imagePiece{leaf: string(rune('a' + i)), page: u.page, key: u.key, size: [2]float64{u.width, 100}})
	}
	placeImages(pages, images, nil)
	var got []string
	for _, page := range pages {
		got = append(got, page.objects[0])
	}
	return got
}

type keyedPicture struct {
	key   string
	width float64
	page  int // an image's
}

// A known picture is placed on its own object, whatever page its block was bound to; nothing takes an
// object known to be another picture.
func TestPlaceImagesByTheirPicture(t *testing.T) {
	for _, test := range []struct {
		name          string
		objects, uses []keyedPicture
		want          []string
	}{
		{"pictures of one size", []keyedPicture{{"", 10, 0}, {"p", 100, 0}, {"q", 100, 0}}, []keyedPicture{{"p", 100, 3}, {"q", 100, 3}}, []string{"", "a", "b"}},
		{"paint order is not document order", []keyedPicture{{"q", 100, 0}, {"p", 100, 0}}, []keyedPicture{{"p", 100, 1}, {"q", 100, 1}}, []string{"b", "a"}},
		{"own object of a near size before an exact stranger", []keyedPicture{{"", 100, 0}, {"p", 100.5, 0}}, []keyedPicture{{"p", 100, 1}}, []string{"", "a"}},
		{"no object of its own", []keyedPicture{{"q", 100, 0}}, []keyedPicture{{"p", 100, 1}, {"", 100, 1}}, []string{""}},
		{"an object of no known picture", []keyedPicture{{"", 100, 0}}, []keyedPicture{{"p", 100, 1}}, []string{"a"}},
		{"used twice, in document order", []keyedPicture{{"p", 100, 0}, {"q", 100, 0}, {"p", 100, 0}}, []keyedPicture{{"p", 100, 3}, {"q", 100, 3}, {"p", 100, 3}}, []string{"a", "b", "c"}},
		{"used twice, painted more often", []keyedPicture{{"p", 100, 0}, {"p", 30, 0}, {"p", 100, 0}}, []keyedPicture{{"p", 100, 1}, {"p", 100, 3}}, []string{"a", "", "b"}},
		{"set at a factor", []keyedPicture{{"p", 50, 0}, {"p", 100, 0}}, []keyedPicture{{"p", 80, 1}, {"p", 100, 1}}, []string{"a", "b"}},
	} {
		if got := placeKeyed(test.objects, test.uses); !slices.Equal(got, test.want) {
			t.Errorf("%s: placed %q, want %q", test.name, got, test.want)
		}
	}
}
