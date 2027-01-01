package pdftag

import (
	"slices"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// A longtable can have one logical header and several prints of its cells.
// Match only a recorded source cell in this grid, never equal text or size.
type nativePrintRow struct {
	Cells  []nativePrintCell `json:"cells"`
	Origin []float64         `json:"origin_sp"`
	Width  float64           `json:"width"`
}

// placed is where the row is printed; one without a place counts as the next line of the column.
func (r nativePrintRow) placed(role string) tablemodel.Placed {
	if len(r.Origin) == 0 {
		return tablemodel.Placed{Role: role}
	}
	return tablemodel.Placed{Left: r.Origin[0], Right: r.Origin[0] + r.Width, Top: r.Origin[len(r.Origin)-1], Role: role}
}

type nativePrintCell struct {
	Cell *int `json:"cell"`
}

// repeatedPages are the pages of the cells printed on several, the one whose print is content first: a foot's last, any other's
// first.
func repeatedPages(grids []*tableGrid) map[string][]int {
	pages, feet := map[string][]int{}, map[string]bool{}
	for _, grid := range grids {
		if len(grid.NativeFragments) < 2 {
			continue
		}
		headers := map[int]string{}
		for _, cell := range grid.Cells {
			if cell.SourceCell != nil && (cell.Role == "repeat_head" || cell.Role == "repeat_foot" || cell.Role == "caption") {
				headers[*cell.SourceCell] = cell.ID
				feet[cell.ID] = cell.Role == "repeat_foot"
			}
		}
		if len(headers) != 0 {
			for _, fragment := range grid.NativeFragments {
				fragment.recordPrints(headers, pages)
			}
		}
	}
	for id, numbers := range pages {
		slices.Sort(numbers)
		pages[id] = slices.Compact(numbers)
		if last := len(pages[id]) - 1; feet[id] {
			pages[id] = append([]int{pages[id][last]}, pages[id][:last]...)
		}
		if len(pages[id]) < 2 {
			delete(pages, id)
		}
	}
	return pages
}

func (f nativeFragment) recordPrints(headers map[int]string, pages map[string][]int) {
	if f.Page <= 0 {
		return
	}
	for _, row := range f.Rows {
		for _, printed := range row.Cells {
			if printed.Cell == nil {
				continue
			}
			if id := headers[*printed.Cell]; id != "" {
				pages[id] = append(pages[id], f.Page)
			}
		}
	}
}

func (t *tagger) paginationCell(id string, number int) bool {
	pages := t.prints[id]
	return t.builder.artifacts[id] || len(pages) > 1 && slices.Contains(pages[1:], number)
}

// Reserve pagination before a body picture can take the header's object.
// Drawings already positioned by the glyph owners keep that placement.
func (t *tagger) placePictures() {
	reserved := t.drawnLeaves()
	if len(t.prints) > 0 {
		for _, grid := range t.builder.grids {
			for _, cell := range grid.Cells {
				if pages := t.prints[cell.ID]; len(pages) > 1 {
					t.reserveCellPictures(cell, pages, reserved)
				}
			}
		}
	}
	placeImages(t.prepared, t.binding.images, reserved)
	placeScaledGrids(t.prepared, t.builder.grids, t.binding.images, reserved)
}

// A separate continuation header or footer has no content leaf, even
// on its first appearance. Reserve those objects as artifacts too.
func (t *tagger) reserveCellPictures(cell tableCell, pages []int, reserved map[string]bool) {
	for index, content := range cell.Content {
		picture := markImage(content)
		if picture.Type != "image" {
			continue
		}
		id := imageLeaf(cell.ID, index, picture)
		image := imagePiece{leaf: id, size: [2]float64{bigPoints(picture.WidthSp), bigPoints(picture.HeightSp)},
			whole: paintedWhole(picture.Placement), key: t.pictureKey[id]}
		if t.builder.artifacts[cell.ID] || t.builder.artifacts[id] {
			image.leaf = ""
		}
		if !reserved[id] && reservePrints(t.prepared, pages, image) {
			reserved[id] = true
		}
	}
}

// Require exactly one PDF object reference printed once at the expected size
// on every recorded page. With incomplete or ambiguous evidence claim nothing.
func reservePrints(pages []*prepared, numbers []int, image imagePiece) bool {
	if len(numbers) < 2 || image.size[0] <= 0 || image.size[1] <= 0 {
		return false
	}
	matches := map[string][]int{}
	for i, number := range numbers {
		if number < 1 || number > len(pages) || pages[number-1].failure != "" {
			return false
		}
		page := pages[number-1]
		matchPrints(page, i, image, matches)
	}
	var positions []int
	for _, indices := range matches {
		if len(indices) == len(numbers) {
			if positions != nil {
				return false
			}
			positions = indices
		}
	}
	for i, index := range positions {
		leaf := ""
		if i == 0 {
			leaf = image.leaf
		}
		pages[numbers[i]-1].objects[index] = leaf
	}
	return positions != nil
}

func matchPrints(page *prepared, i int, image imagePiece, matches map[string][]int) {
	for index, entry := range page.items {
		if !imageObject(entry) || entry.ref == "" {
			continue
		}
		if _, taken := page.objects[index]; taken {
			continue
		}
		if diff, ok := image.match(entry); !ok || diff > 0.05 {
			continue
		}
		indices, seen := matches[entry.ref]
		if len(indices) == i && (!seen || indices != nil) {
			matches[entry.ref] = append(indices, index)
		} else {
			matches[entry.ref] = nil // never re-admit an ambiguous object
		}
	}
}
