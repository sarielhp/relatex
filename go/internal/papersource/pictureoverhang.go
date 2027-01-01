package papersource

import (
	"encoding/json"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// mostOverhang is the part of its box by which a picture may stand beyond it (as in the package assets, which shows that part).
const mostOverhang = 0.15

// boxInside is the box TeX gave a picture that is printed larger, for its author gave it a smaller bounding box and no clip (papers6/0625): the
// placement tells how far the picture begins before the box. False when the printed one is no such picture.
func boxInside(image *paperdoc.Span, printed []int64) ([4]int64, bool) {
	matrix, _ := image.Placement["matrix"].([]any)
	if clip, _ := image.Placement["clip"].(bool); clip || len(matrix) != 6 || len(printed) != 4 {
		return [4]int64{}, false
	}
	width, height := *image.WidthSP, *image.HeightSP
	larger := func(printed, recorded int64) bool {
		return printed >= recorded-sameSizeSP && float64(printed) <= float64(recorded)*(1+mostOverhang)
	}
	left, top := before(matrix[4]), before(matrix[5])
	box := [4]int64{printed[0] + left, printed[1] + top, printed[0] + left + width, printed[1] + top + height}
	ok := larger(printed[2]-printed[0], width) && larger(printed[3]-printed[1], height) && left+width <= printed[2]-printed[0]+sameSizeSP
	return box, ok
}

// before is how far, in scaled points, a picture placed at a negative distance begins before its box.
func before(place any) int64 {
	var distance float64
	switch number := place.(type) {
	case float64:
		distance = number
	case json.Number:
		distance, _ = number.Float64()
	}
	return max(0, geometry.BPToSP(-distance))
}

// largerRuns are the places of a single picture printed larger than its box, when only one box of the pages can be it.
func largerRuns(images []*paperdoc.Span, pages []picturePage) []printedRun {
	if len(images) != 1 || images[0].WidthSP == nil || images[0].HeightSP == nil {
		return nil
	}
	var runs []printedRun
	for number, page := range pages {
		for _, index := range outerBoxes(page) {
			if box, ok := boxInside(images[0], page[index]); ok {
				boxes, left, top := shiftToCorner([][4]int64{box})
				runs = append(runs, printedRun{page: number, first: index, last: index, left: left, top: top, boxes: boxes})
			}
		}
	}
	if len(runs) != 1 {
		return nil
	}
	return runs
}
