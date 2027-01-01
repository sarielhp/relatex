package papersource

import (
	"fmt"
	"strconv"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// blockPlacesKey holds where the captions of the pictures of a float stand beside each other (htmlkit.BlockPlacesKey).
const blockPlacesKey = "block_places"

// blockBox is the union of a float child's printed glyphs in scaled points on a single PDF page.
type blockBox struct {
	page      int
	box       [4]int64
	started   bool
	multiPage bool
}

// floatChildIndex maps each descendant node ID of a float's non-image, non-float_caption direct children back to that direct child ID.
func floatChildIndex(document *paperdoc.Document, floats map[*paperdoc.Node][]*paperdoc.Span) map[string]string {
	childOf := map[string]string{}
	var mark func(id, root string)
	mark = func(id, root string) {
		node := document.Nodes[id]
		if node == nil {
			return
		}
		if _, seen := childOf[id]; seen {
			return
		}
		childOf[id] = root
		for _, sub := range node.Children {
			mark(sub, root)
		}
	}
	for float := range floats {
		for _, child := range float.Children {
			node := document.Nodes[child]
			if node == nil || node.Type == "float_caption" || node.Type == "display_math" {
				continue
			}
			if len(paperdoc.FloatImages([]string{child}, document.Nodes)) > 0 {
				continue
			}
			mark(child, child)
		}
	}
	return childOf
}

// collectBlockBoxes accumulates glyph bounding boxes for the tracked float children on one glyph map page.
func collectBlockBoxes(page glyphMapPage, index *ownerIndex, childOf map[string]string, out map[string]blockBox) {
	if !wholeGlyphs(page) || len(page.Glyphs.Formula) != len(page.Glyphs.Text) {
		return
	}
	g := page.Glyphs
	pictures := pictureColumn(page)
	x, y := int64(0), int64(0)
	for at := range g.Text {
		x, y = x+g.DX[at], y+g.DY[at]
		if g.Flags[at]&unknownPosition != 0 || (len(pictures) > at && pictures[at] > 0) {
			continue
		}
		if _, moved := page.Matrices[strconv.Itoa(at+1)]; moved {
			continue
		}
		owner := index.owner(page.Page, g.Formula[at], g.Owner[at], g.Slot[at], g.Text[at])
		root, ok := childOf[owner]
		if !ok {
			continue
		}
		metric := page.Metrics[fmt.Sprintf("%d:%d", g.Font[at], g.Char[at])]
		if len(metric) != 3 {
			continue
		}
		addBlockGlyph(out, root, page.Page, [4]int64{x, y - metric[1], x + metric[0], y + metric[2]})
	}
}

func addBlockGlyph(out map[string]blockBox, root string, pageNum int, box [4]int64) {
	cur := out[root]
	if cur.multiPage {
		return
	}
	if !cur.started {
		out[root] = blockBox{page: pageNum, box: box, started: true}
		return
	}
	if cur.page != pageNum {
		cur.multiPage = true
		out[root] = cur
		return
	}
	cur.box = [4]int64{min(cur.box[0], box[0]), min(cur.box[1], box[1]), max(cur.box[2], box[2]), max(cur.box[3], box[3])}
	out[root] = cur
}

// sideBySideBlockPlaces records printed boxes for consecutive non-image children of a float that share a row on the pictures' page.
func sideBySideBlockPlaces(float *paperdoc.Node, nodes map[string]*paperdoc.Node, pageNum int, boxes map[string]blockBox) []any {
	var picked []string
	seen := map[string]bool{}
	children := float.Children
	for i := 0; i < len(children); {
		run := sideBySideChildren(children[i:], nodes, pageNum, boxes)
		if len(run) < 2 {
			i++
			continue
		}
		for _, id := range run {
			if !seen[id] {
				seen[id] = true
				picked = append(picked, id)
			}
		}
		i += len(run)
	}
	if len(picked) == 0 {
		return nil
	}
	left, top := boxes[picked[0]].box[0], boxes[picked[0]].box[1]
	for _, id := range picked[1:] {
		box := boxes[id].box
		left, top = min(left, box[0]), min(top, box[1])
	}
	rows := make([]any, len(picked))
	for i, id := range picked {
		box := boxes[id].box
		rows[i] = map[string]any{"node": id, "x_sp": box[0] - left, "y_sp": box[1] - top, "width_sp": box[2] - box[0], "height_sp": box[3] - box[1]}
	}
	return rows
}

func sideBySideChildren(children []string, nodes map[string]*paperdoc.Node, pageNum int, boxes map[string]blockBox) []string {
	var run []string
	var top, bottom, right int64
	for _, id := range children {
		node := nodes[id]
		if node == nil || node.Type == "float_caption" || node.Type == "display_math" {
			break
		}
		if len(paperdoc.FloatImages([]string{id}, nodes)) > 0 {
			break
		}
		bb, ok := boxes[id]
		if !ok || !bb.started || bb.multiPage || bb.page != pageNum {
			break
		}
		if len(run) > 0 && (bb.box[0] < right || min(bottom, bb.box[3]) <= max(top, bb.box[1])) {
			break
		}
		if len(run) == 0 {
			top, bottom = bb.box[1], bb.box[3]
		} else {
			top, bottom = min(top, bb.box[1]), max(bottom, bb.box[3])
		}
		right = bb.box[2]
		run = append(run, id)
	}
	return run
}
