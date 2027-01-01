package pdftag

import (
	"math"
	"slices"
)

// A tabular in \scalebox or \resizebox paints its pictures at one factor of the size the model holds, so no
// object has their size (papers3 0578, papers5 1263). The pictures of one grid are placed together: on one
// page, a run of unclaimed objects in paint order, as many as the pictures, each its picture's size times one
// factor. Exactly one such run places them; none or several leave every one unplaced.

const (
	// scaledPictures is the fewest pictures whose one factor is evidence: one picture alone has any.
	scaledPictures = 2
	leastFactor    = 0.2
	mostFactor     = 5
)

// placeScaledGrids places the still unplaced pictures of each grid that was set at a factor.
func placeScaledGrids(pages []*prepared, grids []*tableGrid, images []imagePiece, drawn map[string]bool) {
	claimed := map[string]bool{}
	for _, page := range pages {
		for _, leaf := range page.objects {
			claimed[leaf] = true
		}
	}
	for _, grid := range grids {
		group := gridPictures(grid, images, func(leaf string) bool { return !claimed[leaf] && !drawn[leaf] })
		if len(group) >= scaledPictures {
			placeScaled(pages, group)
		}
	}
}

// gridPictures are the images of a grid's cells that pass, in reading order.
func gridPictures(grid *tableGrid, images []imagePiece, pass func(string) bool) []imagePiece {
	leaves := map[string]bool{}
	for _, cell := range grid.Cells {
		for index, content := range cell.Content {
			if picture := markImage(content); picture.Type == "image" {
				leaves[imageLeaf(cell.ID, index, picture)] = true
			}
		}
	}
	var group []imagePiece
	for _, image := range images {
		if leaves[image.leaf] && image.size[0] > 0 && image.size[1] > 0 && pass(image.leaf) {
			group = append(group, image)
		}
	}
	return group
}

// placeScaled gives the group the one run of objects on the nearest page that has any.
func placeScaled(pages []*prepared, group []imagePiece) {
	for _, page := range pagesByDistance(pages, group[0].page) {
		runs := page.scaledRuns(group)
		if len(runs) == 0 {
			continue
		}
		if len(runs) == 1 {
			for i, index := range runs[0] {
				page.objects[index] = group[i].leaf
			}
		}
		return
	}
}

// scaledRuns are the runs of a page's unclaimed objects that fit the group at one factor.
func (page *prepared) scaledRuns(group []imagePiece) [][]int {
	if page.failure != "" {
		return nil
	}
	var free []int
	for index, entry := range page.items {
		if _, taken := page.objects[index]; !taken && imageObject(entry) {
			free = append(free, index)
		}
	}
	var runs [][]int
	for first := 0; first+len(group) <= len(free); first++ {
		if run := free[first : first+len(group)]; page.atOneFactor(run, group) {
			runs = append(runs, slices.Clone(run))
		}
	}
	return runs
}

// atOneFactor reports whether each object has its picture's size times one factor, to within 1 bp.
func (page *prepared) atOneFactor(run []int, group []imagePiece) bool {
	factor := page.items[run[0]].size[0] / group[0].size[0]
	if factor < leastFactor || factor > mostFactor {
		return false
	}
	for i, index := range run {
		want := [2]float64{float64(factor * group[i].size[0]), float64(factor * group[i].size[1])}
		have := page.items[index].size
		if !group[i].mayBe(page.items[index]) || math.Abs(want[0]-have[0]) > 1 || math.Abs(want[1]-have[1]) > 1 {
			return false
		}
	}
	return true
}
