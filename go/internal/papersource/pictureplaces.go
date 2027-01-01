package papersource

import (
	"cmp"
	"maps"
	"slices"

	"github.com/sarielhp/relatex/internal/assets"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// sameSizeSP is how far a recorded side or place may be from the printed one, in scaled points (0.03 pt): graphicx scales a picture in
// decimal fractions.
const sameSizeSP = 2000

// scaledSizeSP is how far, in scaled points (3 pt, and at most a twentieth of the side), the recorded side of a drawing scaled as a box may be
// from the printed one.
const scaledSizeSP = 3 << 16

// wholePointsSP is how much larger, in scaled points (3 pt), a cut-out drawing may be than its box: its height and its depth are whole points.
const wholePointsSP = 3 << 16

// placesAtKey is the field of a float's semantics with the page its pictures are printed on, and their left and top there in scaled points.
const placesAtKey = "places_at"

// picturePage are the boxes of the pictures of a page, [left, top, right, bottom] in scaled points, in shipout order.
type picturePage [][]int64

// recordPicturePlaces writes into each float with several pictures where TeX printed them: side by side, one under the other, or in
// a grid. The document has the pictures one after another, and the collector's record of a page has boxes without names: the
// pictures of a float are the run of boxes of its sizes. A run that can only be one float's is no other's (papers6/0755); a float that
// still fits several runs is told by the order of the floats (papers/0101), those with one picture among them (books/0003, Figure 18.10), and
// gets no places where the runs left stand otherwise.
func (s *Source) recordPicturePlaces(document *paperdoc.Document) error {
	if _, ok := s.manifest[s.streamPath+".glyphs.jsonl"]; !ok {
		return nil
	}
	floats, all := picturedFloats(document)
	if len(floats) == 0 {
		return nil
	}
	childOf := floatChildIndex(document, floats)
	var index *ownerIndex
	if s.slotBlocks != nil {
		index = newOwnerIndex(document, s.retention, s.slotBlocks, s.leads)
	}
	var pages, drawn []picturePage
	var numbers []int
	boxes := map[string]blockBox{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		if len(page.Images)+len(page.Drawings) > 0 {
			pages, drawn, numbers = append(pages, page.Images), append(drawn, withDrawings(page.Images, page.Drawings)), append(numbers, page.Page)
		}
		if index != nil && len(childOf) > 0 {
			collectBlockBoxes(page, index, childOf, boxes)
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	order := floatOrder(document, floats)
	store := func(placed map[*paperdoc.Node]printedRun) {
		for node, run := range placed {
			if len(floats[node]) == 0 {
				continue
			}
			storePlaces(node, floats[node], run)
			node.Semantics.Extra[placesAtKey] = map[string]any{"page": int64(numbers[run.page]), "x_sp": run.left, "y_sp": run.top}
			if side := sideBySideBlockPlaces(node, document.Nodes, numbers[run.page], boxes); len(side) > 0 {
				node.Semantics.Extra[blockPlacesKey] = side
			}
			delete(floats, node)
		}
	}
	placed := placeRuns(floats, order, drawn)
	store(placed)
	// A drawing without a letter may stand between two pictures of a float and be none of them.
	store(placeRuns(floats, order, withoutTaken(pages, drawn, placed)))
	if len(floats) > 0 {
		// One picture that fits a box only loosely takes it from no other float.
		maps.DeleteFunc(all, func(_ *paperdoc.Node, images []*paperdoc.Span) bool {
			return len(images) == 1 && len(runsAmong(images, drawn, allBoxes, sameSizeSP)) == 0
		})
		store(placeRuns(all, floatOrder(document, all), drawn))
	}
	if len(floats) > 0 {
		store(cutRuns(floats, pages, numbers, drawnPictureBoxes(document, s.pictures)))
	}
	return nil
}

// cutRuns are the places of the floats whose pictures are all drawings cut out of the printed page, which tell their places: the boxes of a drawing
// with words in it are those of its words (papers5/1355, tensor diagrams).
func cutRuns(floats map[*paperdoc.Node][]*paperdoc.Span, pages []picturePage, numbers []int, cut map[string]drawnBox) map[*paperdoc.Node]printedRun {
	placed := map[*paperdoc.Node]printedRun{}
	for node, images := range floats {
		if slices.ContainsFunc(images, func(image *paperdoc.Span) bool { return cut[*image.ID].page == 0 }) {
			continue
		}
		if run, _, one := drawnOrMixedRun(images, pages, numbers, cut); one && run.page >= 0 {
			placed[node] = run
		}
	}
	return placed
}

// picturedFloats returns the figure floats with several sized pictures, and all those with at least one, each with its pictures.
func picturedFloats(document *paperdoc.Document) (several, all map[*paperdoc.Node][]*paperdoc.Span) {
	several, all = map[*paperdoc.Node][]*paperdoc.Span{}, map[*paperdoc.Node][]*paperdoc.Span{}
	for _, node := range document.Nodes {
		if node.Type != "figure_float" || node.Semantics == nil {
			continue
		}
		images := paperdoc.FloatImages(node.Children, document.Nodes)
		if len(images) == 0 || slices.ContainsFunc(images, unsized) {
			continue
		}
		all[node] = images
		if len(images) > 1 {
			several[node] = images
		}
	}
	return several, all
}

// withoutTaken are the pages without the boxes of the runs that were given to a float; taken are the pages those runs are of.
func withoutTaken(pages, taken []picturePage, placed map[*paperdoc.Node]printedRun) []picturePage {
	left := slices.Clone(pages)
	for _, run := range placed {
		given := taken[run.page][run.first : run.last+1]
		left[run.page] = slices.DeleteFunc(slices.Clone(left[run.page]), func(box []int64) bool {
			return slices.ContainsFunc(given, func(own []int64) bool { return slices.Equal(own, box) })
		})
	}
	return left
}

func storePlaces(node *paperdoc.Node, images []*paperdoc.Span, run printedRun) {
	if node.Semantics.Extra == nil {
		node.Semantics.Extra = map[string]any{}
	}
	node.Semantics.Extra[paperdoc.PlacesKey] = recordedPlaces(images, run.boxes)
}

// withDrawings are the boxes of a page with those of its drawings without a letter, each at its place in the order of shipout: the fifth and the sixth
// number of its record are the numbers of the images before it and before its end. The images inside it (the canvas of a shading) are its own.
func withDrawings(images, drawings [][]int64) picturePage {
	page, next := picturePage{}, 0
	for _, drawing := range drawings {
		if len(drawing) != 6 || drawing[4] < int64(next) || drawing[5] < drawing[4] || drawing[5] > int64(len(images)) {
			continue
		}
		page = append(append(page, images[next:drawing[4]]...), drawing[:4])
		next = int(drawing[5])
	}
	return append(page, images[next:]...)
}

func unsized(image *paperdoc.Span) bool {
	return image.ID == nil || image.WidthSP == nil || image.HeightSP == nil || *image.WidthSP <= 0
}

// printedRun is a run of boxes that a node's pictures may be: its page index and 1-based page number, first and last box,
// corner origin (left, top in sp), and boxes relative to that corner.
type printedRun struct {
	page, first, last, pageNum int
	left, top                  int64
	boxes                      [][4]int64
}

func (r printedRun) absBoxes() [][4]int64 {
	abs := make([][4]int64, len(r.boxes))
	for i, b := range r.boxes {
		abs[i] = [4]int64{b[0] + r.left, b[1] + r.top, b[2] + r.left, b[3] + r.top}
	}
	return abs
}

// drawnBox is the printed page and sp box of a cropped drawn picture (TikZ, picture env).
type drawnBox struct {
	page int
	box  [4]int64
}

// drawnPictureBoxes maps each cropped drawn picture's span ID to its printed page and sp box.
func drawnPictureBoxes(document *paperdoc.Document, cropped map[string][]assets.DrawnPicture) map[string]drawnBox {
	if len(cropped) == 0 || document == nil {
		return nil
	}
	queues, order := maps.Clone(cropped), document.BlockOrder
	if len(order) == 0 {
		order = slices.Sorted(maps.Keys(document.Nodes))
	}
	boxes := map[string]drawnBox{}
	for _, id := range order {
		if node := document.Nodes[id]; node != nil {
			for _, image := range imageItems(node.Content, nil) {
				if pic, ok := takeDrawnPicture(queues, image); ok {
					boxes[*image.ID] = drawnBox{page: pic.Page, box: [4]int64{
						geometry.BPToSP(pic.Box[0]), geometry.BPToSP(pic.Box[1]),
						geometry.BPToSP(pic.Box[2]), geometry.BPToSP(pic.Box[3]),
					}}
				}
			}
		}
	}
	return boxes
}

func takeDrawnPicture(queues map[string][]assets.DrawnPicture, image *paperdoc.Span) (assets.DrawnPicture, bool) {
	source, id := strPtr(image.Source), strPtr(image.ID)
	queue := queues[source]
	if len(queue) == 0 || id == "" {
		return assets.DrawnPicture{}, false
	}
	idx := 0
	if len(queue) > 1 && image.Placement != nil {
		if pid, _ := image.Placement["id"].(string); pid != "" {
			if match := slices.IndexFunc(queue, func(p assets.DrawnPicture) bool { return p.PlacementID == pid }); match >= 0 {
				idx = match
			}
		}
	}
	queues[source] = append(slices.Clone(queue[:idx]), queue[idx+1:]...)
	return queue[idx], true
}

// resolvePictureRuns finds candidate printed runs using exact drawn-picture boxes when available and glyph-map boxes otherwise.
func resolvePictureRuns(groups map[*paperdoc.Node][]*paperdoc.Span, order []*paperdoc.Node, pages []picturePage, pageNumbers []int, drawn map[string]drawnBox) map[*paperdoc.Node][]printedRun {
	result, included := map[*paperdoc.Node][]printedRun{}, map[*paperdoc.Node][]*paperdoc.Span{}
	for node, images := range groups {
		if run, anyDrawn, ok := drawnOrMixedRun(images, pages, pageNumbers, drawn); anyDrawn {
			if ok {
				result[node] = []printedRun{run}
			}
			continue
		}
		included[node] = images
	}
	if len(included) == 0 {
		return result
	}
	remOrder := slices.DeleteFunc(slices.Clone(order), func(n *paperdoc.Node) bool { return len(included[n]) == 0 })
	for node, runs := range openRuns(included, remOrder, pages) {
		for i := range runs {
			if runs[i].page >= 0 && runs[i].page < len(pageNumbers) {
				runs[i].pageNum = pageNumbers[runs[i].page]
			}
		}
		result[node] = runs
	}
	return result
}

func drawnOrMixedRun(images []*paperdoc.Span, pages []picturePage, pageNumbers []int, drawn map[string]drawnBox) (printedRun, bool, bool) {
	page := 0
	for _, image := range images {
		if image.ID == nil {
			continue
		}
		if box, ok := drawn[*image.ID]; ok {
			if page != 0 && box.page != page {
				return printedRun{}, true, false
			}
			page = box.page
		}
	}
	if page == 0 {
		return printedRun{}, false, false
	}
	pageIdx, raw := slices.Index(pageNumbers, page), make([][4]int64, len(images))
	for i, image := range images {
		if image.ID != nil {
			if box, ok := drawn[*image.ID]; ok {
				raw[i] = box.box
				continue
			}
		}
		if pageIdx < 0 {
			return printedRun{}, true, false
		}
		box, ok := uniqueIncludedBox(image, pages[pageIdx])
		if !ok {
			return printedRun{}, true, false
		}
		raw[i] = box
	}
	boxes, left, top := shiftToCorner(raw)
	return printedRun{page: pageIdx, pageNum: page, left: left, top: top, boxes: boxes}, true, true
}

func uniqueIncludedBox(image *paperdoc.Span, page picturePage) ([4]int64, bool) {
	var found [4]int64
	count := 0
	for _, box := range page {
		if len(box) == 4 && within(box[2]-box[0], *image.WidthSP, sameSizeSP) && within(box[3]-box[1], *image.HeightSP, sameSizeSP) {
			found, count = [4]int64(box), count+1
		}
	}
	return found, count == 1
}

func shiftToCorner(raw [][4]int64) ([][4]int64, int64, int64) {
	run := slices.Clone(raw)
	left, top := run[0][0], run[0][1]
	for _, box := range run {
		left, top = min(left, box[0]), min(top, box[1])
	}
	for i := range run {
		run[i][0], run[i][2] = run[i][0]-left, run[i][2]-left
		run[i][1], run[i][3] = run[i][1]-top, run[i][3]-top
	}
	return run, left, top
}

// overlaps is whether two runs share a box.
func (r printedRun) overlaps(other printedRun) bool {
	return r.page == other.page && r.first <= other.last && other.first <= r.last
}

// floatOrder are the floats in the order of the document.
func floatOrder(document *paperdoc.Document, floats map[*paperdoc.Node][]*paperdoc.Span) []*paperdoc.Node {
	order := []*paperdoc.Node{}
	seen := map[string]bool{}
	var visit func(ids []string)
	visit = func(ids []string) {
		for _, id := range ids {
			node := document.Nodes[id]
			if node == nil || seen[id] {
				continue
			}
			seen[id] = true
			if len(floats[node]) > 0 {
				order = append(order, node)
			}
			visit(node.Children)
		}
	}
	visit([]string{document.Root})
	return order
}

// openRuns are the runs of boxes the pictures of each node may be. order are the nodes in the order of the document.
func openRuns(floats map[*paperdoc.Node][]*paperdoc.Span, order []*paperdoc.Node, pages []picturePage) map[*paperdoc.Node][]printedRun {
	open := map[*paperdoc.Node][]printedRun{}
	for node, images := range floats {
		open[node] = pictureRuns(images, pages)
	}
	for changed := true; changed; {
		changed = false
		sure := sureRuns(open)
		for node, runs := range open {
			left := slices.DeleteFunc(slices.Clone(runs), func(run printedRun) bool { return slices.ContainsFunc(sure, run.overlaps) })
			if len(runs) > 1 && len(left) > 0 && len(left) < len(runs) {
				open[node], changed = left, true
			}
		}
	}
	inOrder(open, order)
	return open
}

// placeRuns are the runs of the floats whose pictures' places are known.
func placeRuns(floats map[*paperdoc.Node][]*paperdoc.Span, order []*paperdoc.Node, pages []picturePage) map[*paperdoc.Node]printedRun {
	places := map[*paperdoc.Node]printedRun{}
	for node, runs := range openRuns(floats, order, pages) {
		if len(runs) > 0 && !slices.ContainsFunc(runs, func(run printedRun) bool { return !samePlaces(run.boxes, runs[0].boxes) }) {
			places[node] = runs[0]
		}
	}
	// Two floats that can only be the same boxes: one of them is somewhere else, and nothing tells which.
	contested := []*paperdoc.Node{}
	for node, run := range places {
		for other, own := range places {
			if node != other && run.overlaps(own) {
				contested = append(contested, node)
			}
		}
	}
	for _, node := range contested {
		delete(places, node)
	}
	return places
}

// inOrder leaves each float the runs it can be when TeX printed the floats in the order of the document: none before the first place left by
// the floats before it, none after the last one left by those after it. Where that cannot be, nothing changes.
func inOrder(open map[*paperdoc.Node][]printedRun, order []*paperdoc.Node) {
	order = slices.DeleteFunc(slices.Clone(order), func(node *paperdoc.Node) bool { return len(open[node]) == 0 })
	earliest, latest := make([]printedRun, len(order)), make([]printedRun, len(order))
	for index, node := range order {
		at := slices.IndexFunc(open[node], func(run printedRun) bool { return index == 0 || earliest[index-1].before(run) })
		if at < 0 {
			return
		}
		earliest[index] = open[node][at]
	}
	for index, node := range slices.Backward(order) {
		for _, run := range slices.Backward(open[node]) {
			if index == len(order)-1 || run.before(latest[index+1]) {
				latest[index] = run
				break
			}
		}
	}
	for index, node := range order {
		open[node] = slices.DeleteFunc(slices.Clone(open[node]), func(run printedRun) bool {
			return run.starts(earliest[index]) < 0 || run.starts(latest[index]) > 0
		})
	}
}

// before is whether a run ends before another begins.
func (r printedRun) before(other printedRun) bool {
	return r.starts(other) < 0 && !r.overlaps(other)
}

// starts compares where two runs begin.
func (r printedRun) starts(other printedRun) int {
	return cmp.Or(cmp.Compare(r.page, other.page), cmp.Compare(r.first, other.first))
}

// sureRuns are the runs of the floats that fit only one.
func sureRuns(open map[*paperdoc.Node][]printedRun) []printedRun {
	var sure []printedRun
	for _, runs := range open {
		if len(runs) == 1 {
			sure = append(sure, runs[0])
		}
	}
	return sure
}

// pictureRuns are the runs of boxes that have the sizes of a float's pictures. A drawing's record is followed by those of the boxes
// inside it (papers3/0773): where no run is found among all boxes, the outer ones are searched, and last for drawings that were scaled
// as boxes (papers3/0817).
func pictureRuns(images []*paperdoc.Span, pages []picturePage) []printedRun {
	if runs := runsAmong(images, pages, allBoxes, sameSizeSP); len(runs) > 0 {
		return runs
	}
	if runs := runsAmong(images, pages, outerBoxes, sameSizeSP); len(runs) > 0 {
		return runs
	}
	if runs := runsAmong(images, pages, outerBoxes, scaledSizeSP); len(runs) > 0 {
		return runs
	}
	return largerRuns(images, pages)
}

func runsAmong(images []*paperdoc.Span, pages []picturePage, among func(picturePage) []int, slack int64) []printedRun {
	var runs []printedRun
	for number, page := range pages {
		if len(page) < len(images) {
			continue
		}
		chosen := among(page)
		for first := 0; first+len(images) <= len(chosen); first++ {
			indices := chosen[first : first+len(images)]
			if boxes, left, top, ok := pictureRun(images, page, indices, slack); ok {
				runs = append(runs, printedRun{page: number, first: indices[0], last: indices[len(indices)-1], left: left, top: top, boxes: boxes})
			}
		}
	}
	return runs
}

func allBoxes(page picturePage) []int {
	indices := make([]int, len(page))
	for index := range indices {
		indices[index] = index
	}
	return indices
}

// outerBoxes are the boxes of a page that lie in no larger one.
func outerBoxes(page picturePage) []int {
	return slices.DeleteFunc(allBoxes(page), func(index int) bool {
		return slices.ContainsFunc(page, func(around []int64) bool { return liesInside(page[index], around) })
	})
}

func liesInside(box, around []int64) bool {
	return len(box) == 4 && len(around) == 4 && !slices.Equal(box, around) &&
		around[0] <= box[0] && around[1] <= box[1] && box[2] <= around[2] && box[3] <= around[3]
}

// recordedPlaces are the places of a float's pictures as the document records them. A picture is as wide there as the page shows it: a scaled
// box may be somewhat narrower in print, and the column of the picture would be too narrow for it (papers4/1538).
func recordedPlaces(images []*paperdoc.Span, run [][4]int64) []any {
	places := make([]any, len(images))
	for index, image := range images {
		box := run[index]
		places[index] = map[string]any{"image": *image.ID, "x_sp": box[0], "y_sp": box[1], "width_sp": max(box[2]-box[0], *image.WidthSP), "height_sp": box[3] - box[1]}
	}
	return places
}

// pictureRun is the run of boxes moved to the corner of them all, when they have the pictures' sizes. A picture's height counts what
// stands below its line, as all of a picture turned by -90 degrees does (books/0003, Figure 36.3).
func pictureRun(images []*paperdoc.Span, page picturePage, indices []int, slack int64) ([][4]int64, int64, int64, bool) {
	run := make([][4]int64, len(images))
	for index, image := range images {
		box := page[indices[index]]
		if len(box) != 4 || !within(box[2]-box[0], *image.WidthSP, slack) || !within(box[3]-box[1], *image.HeightSP, slack) {
			return nil, 0, 0, false
		}
		run[index] = [4]int64(box)
	}
	shifted, left, top := shiftToCorner(run)
	return shifted, left, top, true
}

// within is whether a printed side is the recorded one, up to slack; one cut out in whole points may be recorded larger than it is.
func within(printed, recorded, slack int64) bool {
	below := max(sameSizeSP, min(slack, recorded/20))
	above := below
	if slack > sameSizeSP {
		above = max(below, wholePointsSP)
	}
	return printed-recorded <= below && recorded-printed <= above
}

func near(one, other int64) bool { return within(one, other, sameSizeSP) }

func samePlaces(one, other [][4]int64) bool {
	return slices.EqualFunc(one, other, func(a, b [4]int64) bool {
		return near(a[0], b[0]) && near(a[1], b[1])
	})
}
