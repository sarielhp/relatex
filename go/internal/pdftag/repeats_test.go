package pdftag

import (
	"slices"
	"testing"
)

// longGrid is a longtable: its caption, first head, the \endhead copy of both, a body row and the
// \endfoot row.
func longGrid() *tableGrid {
	grid := &tableGrid{}
	add := func(id, role string, row int) {
		source := len(grid.Cells)
		grid.Cells = append(grid.Cells, tableCell{ID: id, Row: row, Role: role, Colspan: 1, Rowspan: 1, SourceCell: &source})
	}
	add("caption", "caption", 0)
	add("caption2", "caption", 1)
	add("head", "first_head", 2)
	add("head2", "repeat_head", 3)
	add("body", "body", 4)
	add("foot", "repeat_foot", 5)
	return grid
}

func TestLongtableRepeatedRowsAreArtifacts(t *testing.T) {
	b := newBuilder(&document{})
	table := b.table(longGrid())
	var leaves []string
	for _, row := range table.kids {
		for _, cell := range row.kids {
			leaves = append(leaves, cell.leaf)
		}
	}
	if want := []string{"caption", "head", "body"}; !slices.Equal(leaves, want) {
		t.Fatalf("cells %v, want %v", leaves, want)
	}
	for _, id := range []string{"caption2", "head2", "foot"} {
		if !b.artifacts[id] {
			t.Errorf("%s is no artifact", id)
		}
	}
	if len(b.artifacts) != 3 || b.artifacts["head"] {
		t.Errorf("artifacts %v", b.artifacts)
	}
}

// Without a first head the repeat head is the table's head: it stays.
func TestLongtableHeadWithoutFirstHeadStays(t *testing.T) {
	grid := &tableGrid{Cells: []tableCell{
		{ID: "head", Role: "repeat_head", Row: 0, Colspan: 1, Rowspan: 1},
		{ID: "body", Role: "body", Row: 1, Colspan: 1, Rowspan: 1}}}
	if got := repeatedCells(grid); len(got) != 0 {
		t.Fatalf("repeated %v", got)
	}
}

// A repeated cell's glyphs lie in an artifact cell: cellLeaf names it, and cutBlock holds it.
func TestLongtableArtifactCellsOfACutBlock(t *testing.T) {
	b := newBuilder(&document{})
	b.markCut(b.table(longGrid()), "p")
	tg := &tagger{builder: b}
	if got := tg.cellLeaf(map[int]string{0: "head2"}, map[int]int{0: 0}, 0, "p"); got != "head2" || !b.artifacts[got] {
		t.Fatalf("cell %q", got)
	}
}

func TestRepeatedHeaderKeepsOnlyFirstPrint(t *testing.T) {
	grid := cellGrid()
	grid.Cells[0].Role, grid.Cells[1].Role = "repeat_head", "repeat_head"
	grid.Cells[1].Content = []contentItem{{Type: "image", ID: "logo", Alt: "Sales", WidthSp: 655360, HeightSp: 655360}}
	grid.Cells[3].Content = []contentItem{{Type: "image", ID: "chart", Alt: "Decline", WidthSp: 655360, HeightSp: 655360}}
	for _, n := range []int{1, 2, 3} {
		grid.NativeFragments = append(grid.NativeFragments, nativeFragment{Page: n, Rows: []nativePrintRow{
			{Cells: []nativePrintCell{{Cell: grid.Cells[0].SourceCell}, {Cell: grid.Cells[1].SourceCell}}},
		}})
	}
	b := newBuilder(&document{})
	b.table(grid)
	repeated := repeatedPages(b.grids)
	if !slices.Equal(repeated["h1"], []int{1, 2, 3}) || !slices.Equal(repeated["h2"], repeated["h1"]) || repeated["b1"] != nil {
		t.Fatalf("first pages %v", repeated)
	}
	images := bind(b.gridPieces(grid), &glyphStream{}).images
	images[0].page, images[1].page = 1, 2
	var pages []*prepared
	logo := item{kind: kindObject, xobject: "Image", ref: "1 0 R", size: images[0].size}
	for _, n := range []int{1, 2, 3} {
		pages = append(pages, &prepared{number: n, objects: map[int]string{}, items: []item{logo}})
	}
	chart := logo
	chart.ref = "2 0 R"
	pages[1].items = append(pages[1].items, chart)
	tg := &tagger{builder: b, prepared: pages, binding: &binding{images: images}, prints: repeated}
	if tg.paginationCell("h1", 1) || !tg.paginationCell("h1", 2) || tg.paginationCell("b1", 2) || tg.paginationCell("h1", 4) {
		t.Fatal("pagination must be local to the actual later prints")
	}
	tg.placePictures()
	if pages[0].objects[0] != "logo" || pages[1].objects[1] != "chart" {
		t.Fatalf("wrong objects: %v %v", pages[0].objects, pages[1].objects)
	}
	for _, page := range pages[1:] {
		if leaf, reserved := page.objects[0]; !reserved || leaf != "" {
			t.Errorf("page %d repeated logo is not pagination: %v", page.number, page.objects)
		}
	}
}

func TestRepeatedPictureNeedsConsistentEvidence(t *testing.T) {
	size := [2]float64{10, 15}
	original := item{kind: kindObject, ref: "5 0 R", xobject: "Image", size: size}
	other, resized := original, original
	other.ref, resized.size[0] = "6 0 R", 11
	for _, prints := range [][][]item{
		{{original}, {other}}, {{original}, {resized}}, {{original}, {}},
		{{original, other}, {other, original}}, {{original}, {original, original}},
		{{original, original, original}, {original}},
	} {
		var pages []*prepared
		for i, objects := range prints {
			pages = append(pages, &prepared{number: i + 1, objects: map[int]string{}, items: objects})
		}
		if reservePrints(pages, []int{1, 2}, imagePiece{size: size, leaf: "logo"}) || len(pages[0].objects)+len(pages[1].objects) != 0 {
			t.Fatalf("ambiguous or missing copy reserved: %v", prints)
		}
	}
}

func TestPaginationPicturesNeverTakeBodyTags(t *testing.T) {
	for _, role := range []string{"repeat_head", "repeat_foot"} {
		grid := longGrid()
		var source *int
		for i, cell := range grid.Cells {
			if cell.Role == role {
				source = cell.SourceCell
				grid.Cells[i].Content = []contentItem{{Type: "image", ID: "copy", WidthSp: 655360, HeightSp: 655360}}
			}
		}
		b := newBuilder(&document{})
		b.table(grid)
		size := [2]float64{bigPoints(655360), bigPoints(655360)}
		logo := item{kind: kindObject, ref: "1 0 R", xobject: "Image", size: size}
		body := logo
		body.ref = "2 0 R"
		var pages []*prepared
		for _, n := range []int{1, 2} {
			grid.NativeFragments = append(grid.NativeFragments, nativeFragment{Page: n, Rows: []nativePrintRow{
				{Cells: []nativePrintCell{{Cell: source}}},
			}})
			pages = append(pages, &prepared{number: n, objects: map[int]string{}, items: []item{logo}})
		}
		pages[0].items = append(pages[0].items, body)
		tg := &tagger{builder: b, prepared: pages, prints: repeatedPages(b.grids),
			binding: &binding{images: []imagePiece{{leaf: "body", page: 1, size: size}}}}
		tg.placePictures()
		if pages[0].objects[1] != "body" || pages[0].objects[0] != "" || pages[1].objects[0] != "" {
			t.Errorf("%s: misplaced body picture: %v, %v", role, pages[0].objects, pages[1].objects)
		}
	}
}
