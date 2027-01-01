package pdftag

import (
	"strings"
	"testing"
)

func TestNestedImageKeepsItsPlacement(t *testing.T) {
	for _, decorative := range []bool{false, true} {
		first := contentItem{Type: "image", ID: "before", Alt: "Before", LongDescription: "Baseline", Decorative: decorative, WidthSp: 655360, HeightSp: 655360}
		second := contentItem{Type: "image", ID: "after", Alt: "After", WidthSp: 655360, HeightSp: 655360}
		inner := &tableGrid{Cells: []tableCell{{ID: "inside", Content: []contentItem{first}}}}
		outer := &tableGrid{Cells: []tableCell{
			{ID: "left", Content: []contentItem{{Type: "table_grid", Grid: inner}}},
			{ID: "right", Column: 1, Content: []contentItem{second}},
		}}
		b := newBuilder(&document{})
		b.table(outer)
		f := b.leaves["before"]
		if decorative {
			if f != nil {
				t.Error("decorative image tagged as content")
			}
		} else if f == nil || f.role != "Figure" || f.alt != "Before" || f.long != "Baseline" || b.hosts["before"] != "inside" {
			t.Errorf("nested figure %+v, hosts %v", f, b.hosts)
		}
		if b.leaves["after"].alt != "After" || b.hosts["after"] != "right" {
			t.Error("outer figure lost")
		}
		images := bind(b.gridPieces(outer), &glyphStream{}).images
		if len(images) != 2 || images[0].leaf != "before" || images[1].leaf != "after" {
			t.Errorf("image placement order %+v", images)
		}
	}
}

func TestRotatedImagesUseTheirVisibleDimensions(t *testing.T) {
	in := newInterpreter(&pdfFile{}, pdfDict{})
	var items []item
	for _, transform := range []matrix{{0, 80, -30, 0, 30, 0}, {0, 30, -80, 0, 80, 0}} {
		in.state.ctm = transform
		entry := item{kind: kindObject, xobject: "Image", size: in.objectSize("Image", nil)}
		in.objectBox(&entry, nil)
		items = append(items, entry)
	}
	page := &prepared{number: 1, objects: map[int]string{}, items: items}
	placeImages([]*prepared{page}, []imagePiece{
		{leaf: "vertical", page: 1, size: [2]float64{30, 80}},
		{leaf: "horizontal", page: 1, size: [2]float64{80, 30}},
	}, nil)
	if page.objects[0] != "vertical" || page.objects[1] != "horizontal" {
		t.Errorf("descriptions exchanged: %v", page.objects)
	}
	crop := item{kind: kindObject, xobject: "Image", size: [2]float64{80, 30}, boxed: true, box: bounds{5, 7, 35, 27}}
	if _, ok := sizeMatch([2]float64{30, 20}, crop); !ok {
		t.Error("visible crop lost")
	}
	if _, ok := sizeMatch(crop.size, crop); ok {
		t.Error("crop took another picture's full-size description")
	}
}

func TestUnspokenImagesReserveObjectsWithoutReadingOrderEntries(t *testing.T) {
	b := newBuilder(&document{})
	var content []contentItem
	page := &prepared{number: 1, objects: map[int]string{}}
	for _, id := range []string{"decoration", "logo", "described"} {
		image := contentItem{Type: "image", ID: id, WidthSp: 655360, HeightSp: 655360}
		switch id {
		case "decoration":
			image.Decorative = true
		case "logo":
			image.ExternalLink = "author"
		default:
			image.Alt = "Result"
		}
		content = append(content, image)
		page.items = append(page.items, item{kind: kindObject, xobject: "Image", size: [2]float64{10, 10},
			op: operation{operator: "Do", raw: []byte("/" + id + " Do")}})
	}
	b.inline(b.leaf("P", "p"), content)
	tag := &tagger{builder: b, binding: bind(b.itemPieces("p", content), &glyphStream{}), placed: map[string]bool{}}
	placeImages([]*prepared{page}, tag.binding.images, nil)
	stream, marks := rewrite(page.items, &pageTags{objects: page.objects, artifacts: b.artifacts, roleOf: tag.roleOf})
	tag.collect(1, pageResult{marks: marks})
	tag.summarize(&treeWriter{})
	if len(marks) != 1 || marks[0].leaf != "described" || len(tag.orphans) != 0 || !strings.Contains(string(stream), "/Artifact BMC") ||
		page.objects[2] != "described" || tag.report.Images != 3 || tag.report.ImagesPlaced != 1 ||
		tag.report.ImagesExcluded != 2 || len(tag.report.Unplaced) != 0 {
		t.Fatalf("claims %v, %d orphans, %d of %d placed:\n%s", page.objects, len(tag.orphans), tag.report.ImagesPlaced, tag.report.Images, stream)
	}
}

// Subtracting the page origins must not break a tie between two pictures
// painted with the same scale. These are the matrices from the two-cell case.
func TestImageSizeTieKeepsPaintOrder(t *testing.T) {
	at := matrix{1, 0, 0, 1, 257.843, 441.341}
	next := matrix{1, 0, 0, 1, 74.626, 24.063}.times(at)
	scale := matrix{120, 0, 0, 80, 0, 0}.times(matrix{.47244, 0, 0, .70868, 0, 0})
	page := &prepared{}
	for _, origin := range []matrix{at, next} {
		box := scale.times(origin).rectangle(0, 0, 1, 1)
		page.items = append(page.items, item{kind: kindObject, xobject: "Image", boxed: true, box: box})
	}
	if got, ok := page.claim(imagePiece{size: [2]float64{bigPoints(3729363), bigPoints(3729443)}}); !ok || got != 0 {
		t.Errorf("first picture matched object %d, want 0", got)
	}
}

func TestCompleteImageSequenceOutweighsStalledTextCursor(t *testing.T) {
	// Text alignment has advanced past a stack of floats. The first
	// and last forms look identical, but the middle one is distinct.
	pages := []*prepared{}
	var images []imagePiece
	for i, height := range []float64{141, 142.75, 141} {
		obj := item{kind: kindObject, xobject: "Form", size: [2]float64{511.22, height}}
		page := &prepared{number: i + 1, objects: map[int]string{}, items: []item{{kind: kindObject}, obj}}
		pages = append(pages, page)
		images = append(images, imagePiece{leaf: []string{"first", "middle", "last"}[i], page: 3, size: [2]float64{511.20, height}})
	}
	placeImages(pages, images, nil)
	for i, page := range pages {
		if page.objects[1] != images[i].leaf {
			t.Errorf("page %d tagged %q, want %q", i+1, page.objects[1], images[i].leaf)
		}
	}
}

func TestPartialImageSequenceDoesNotReservePrefix(t *testing.T) {
	for _, end := range []float64{0, 20.5, 20} {
		pages := []*prepared{}
		for i, width := range []float64{10, 10, end} {
			page := &prepared{number: i + 1, objects: map[int]string{}}
			if width > 0 {
				page.items = []item{{kind: kindObject, xobject: "Image", size: [2]float64{width, 10}}}
			}
			pages = append(pages, page)
		}
		if end == 20 {
			pages[2].failure = "unmapped"
		}
		placeImages(pages, []imagePiece{
			{leaf: "second", size: [2]float64{10, 10}, page: 2},
			{leaf: "first", size: [2]float64{10, 10}, page: 2},
			{leaf: "last", size: [2]float64{20, 10}, page: 3},
		}, nil)
		if pages[0].objects[0] != "first" || pages[1].objects[0] != "second" {
			t.Errorf("unverified order used for %v: %v %v", end, pages[0].objects, pages[1].objects)
		}
	}
}

func TestUnplacedImagesNameOnlyMissingContent(t *testing.T) {
	b := newBuilder(&document{})
	content := []contentItem{
		{Type: "image", ID: "decoration", Decorative: true},
		{Type: "image", ID: "missing", Source: "maps/region.pdf", Alt: "Map"},
		{Type: "image", ID: "sketch", Alt: "Drawing"},
		{Type: "image", ID: "placed", Source: "maps/region.pdf", Alt: "Second map"},
	}
	b.inline(b.leaf("P", "p"), content)
	tag := &tagger{builder: b, binding: bind(b.itemPieces("p", content), &glyphStream{}), placed: map[string]bool{"placed": true}}
	tag.summarize(&treeWriter{})
	r := tag.report
	if r.Images != 4 || r.ImagesPlaced != 1 || r.ImagesExcluded != 1 || strings.Join(r.Unplaced, ",") != "maps/region.pdf,sketch" {
		t.Errorf("placed %d of %d, excluded %d, unplaced %v", r.ImagesPlaced, r.Images, r.ImagesExcluded, r.Unplaced)
	}
}
