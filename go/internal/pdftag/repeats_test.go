package pdftag

import (
	"slices"
	"strings"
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
	for page, rows := range [][]int{{0, 2, 4, 5}, {1, 3, 4}} { // the last page has no foot
		grid.NativeFragments = append(grid.NativeFragments, printedPage(grid, page+1, rows...))
	}
	return grid
}

// printedPage is a page that prints the given cells, one in each row.
func printedPage(grid *tableGrid, page int, cells ...int) nativeFragment {
	fragment := nativeFragment{Page: page}
	for _, index := range cells {
		fragment.Rows = append(fragment.Rows, nativePrintRow{Cells: []nativePrintCell{{Cell: grid.Cells[index].SourceCell}}})
	}
	return fragment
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
	if _, got := withoutRepeats(grid); len(got) != 0 {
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

// Without a last foot the \endfoot rows end the table: they are its last row, read from their print on the last page.
func TestALongtableWithoutALastFootEndsWithItsFoot(t *testing.T) {
	grid := longGrid()
	grid.Cells[5].Row, grid.Cells[4].Row = 4, 5 // TeX sets the foot before the body
	grid.NativeFragments = []nativeFragment{printedPage(grid, 3, 0, 2, 4, 5), printedPage(grid, 4, 1, 3, 4, 5), printedPage(grid, 5, 1, 3, 4, 5)}
	b := newBuilder(&document{})
	table := b.table(grid)
	if last := table.kids[len(table.kids)-1].kids[0].leaf; len(table.kids) != 4 || last != "foot" || b.artifacts["foot"] {
		t.Fatalf("%d rows, the last one %q", len(table.kids), last)
	}
	tg := &tagger{builder: b, prints: repeatedPages(b.grids)}
	if !tg.paginationCell("foot", 3) || !tg.paginationCell("foot", 4) || tg.paginationCell("foot", 5) {
		t.Error("the foot is read from another page than the last")
	}
}

// The tagged PDF reads the rows the web page shows: a caption of the body where it stands, and names of columns that only the
// head of the later pages has behind the first head, whatever the order they were defined in.
func TestTheRowsOfALongtableAreReadAsOnThePage(t *testing.T) {
	grid := &tableGrid{}
	words := []contentItem{{Type: "text", Text: "word"}}
	add := func(id, role string, row int) {
		source := len(grid.Cells)
		grid.Cells = append(grid.Cells, tableCell{ID: id, Row: row, Role: role, Colspan: 1, Rowspan: 1, SourceCell: &source, Content: words})
	}
	for row, name := range []string{"names:repeat_head", "title:first_head", "caption:caption", "one:body", "panel:caption", "two:body"} {
		id, role, _ := strings.Cut(name, ":")
		add(id, role, row)
	}
	add("names2", "repeat_head", 0)
	grid.Cells[6].Column = 1
	grid.NativeFragments = []nativeFragment{printedPage(grid, 1, 2, 1, 3), printedPage(grid, 2, 0, 4, 5)}
	b := newBuilder(&document{})
	var leaves []string
	for _, row := range b.table(grid).kids {
		leaves = append(leaves, row.kids[0].leaf)
	}
	if want := []string{"title", "caption", "names", "one", "panel", "two"}; !slices.Equal(leaves, want) || len(b.artifacts) != 0 {
		t.Errorf("rows %v, want %v; artifacts %v", leaves, want, b.artifacts)
	}
}
