package typstsource

import (
	"slices"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Parent-spanning floats beside a breakable table: how far a wide float's reach
// extends (one page of recorded float height), and the caption reserve a whole
// table keeps under it. Moved from listsfloats.go (2026-12-13, T46c round).

// parentNeighbours: the parent-spanning floats that can share a page with a breakable table,
// each once: the table in the float whose body is being written (in), or, at the top level
// (in == ""), the table in the block anchor holding its grid. Typst's tag builder fails when a
// parent float and a breakable table share a page, so the reach of a parent float is a page's
// worth of recorded float height, not a count of floats and not the whole document: walking
// either side of the table (its float, or its block) in reading order, a candidate counts while
// the recorded heights of the floats between it and the table, and its own, fit the layout's
// text height (one page). The table's own float counts unconditionally (a wide float holding
// the tabular shares the page by construction). A top-level table with no anchor has no
// neighbours. Cached per in and anchor (parentNeighboursIn).
func (e *exporter) parentNeighbours(in, anchor string) []*paperdoc.Node {
	key := in + "\x00" + anchor
	if e.parentNeighboursSet && e.parentNeighboursIn == key {
		return e.parentNeighboursCache
	}
	found := e.parentNeighboursAt(in, anchor)
	e.parentNeighboursCache, e.parentNeighboursIn, e.parentNeighboursSet = found, key, true
	return found
}

func (e *exporter) parentNeighboursAt(in, anchor string) []*paperdoc.Node {
	if e.document == nil || e.document.Root == "" || e.nodes[e.document.Root] == nil {
		return nil
	}
	if in == "" && anchor != "" && e.nodes[anchor] == nil {
		return nil
	}
	if in != "" {
		return e.parentNeighboursWithinReach()
	}
	if anchor == "" {
		return nil
	}
	return e.parentNeighboursWithinReachOf(anchor)
}

// parentNeighboursWithinReachOf: the parent-spanning floats within one page of recorded
// float height of a top-level table standing in the block anchor, walking either side of the
// anchor in reading order. A top-level breakable table beside a near wide float is set whole
// exactly as one in a float is (papers5/1210's top-level tables beside its wide figures trip
// the same tag builder when they break); a wide float a page's worth of recorded float heights
// away is no neighbour, so a far longtable still breaks as LaTeX broke it.
func (e *exporter) parentNeighboursWithinReachOf(anchor string) []*paperdoc.Node {
	floats, _ := e.floatOrder()
	current, ok := e.floatAnchorIndex(anchor)
	if !ok {
		return nil
	}
	textHeight := e.page.height - e.page.top - e.page.bottom
	found := []*paperdoc.Node{}
	// Left from the float just before the anchor (current), right from the float just
	// after it (current+1); append... starts past the index it is given.
	found = e.appendParentNeighboursWithinReach(found, floats, current+1, -1, textHeight)
	found = e.appendParentNeighboursWithinReach(found, floats, current, 1, textHeight)
	return found
}

// floatAnchorIndex: the float just before the block anchor in reading order (the index the
// reach walks back from), and whether the anchor stands in the body at all. The walk visits
// blocks in reading order, counting the floats passed before the anchor.
func (e *exporter) floatAnchorIndex(anchor string) (int, bool) {
	seen, at, found := 0, -1, false
	e.walk(e.document.Root, func(node *paperdoc.Node) {
		if node.ID == anchor && !found {
			at, found = seen-1, true
		}
		if node.Type == "figure_float" || node.Type == "table_float" {
			seen++
		}
	})
	return at, found
}

// gridAnchor: the block holding a grid span (the same span object), "" when no block holds it.
func (e *exporter) gridAnchor(grid *paperdoc.Grid) string {
	for _, id := range e.sortedIDs() {
		for _, span := range e.nodes[id].Content {
			if span != nil && span.Grid == grid {
				return id
			}
		}
	}
	return ""
}

// parentNeighboursWithinReach: the parent-spanning floats within one page of recorded float
// height of the float whose body is being written, walking either side of it in reading order
// (appendParentNeighboursWithinReach). The table's own float counts unconditionally (a wide
// float holding the tabular shares the page by construction).
func (e *exporter) parentNeighboursWithinReach() []*paperdoc.Node {
	floats, table := e.floatOrder()
	current := slices.IndexFunc(floats, func(item floatItem) bool { return table != nil && item.block == table.block })
	if current < 0 {
		return nil
	}
	textHeight := e.page.height - e.page.top - e.page.bottom
	found := []*paperdoc.Node{}
	if floats[current].parent && floats[current].table {
		found = append(found, e.nodes[floats[current].block])
	}
	for _, step := range []int{-1, 1} {
		found = e.appendParentNeighboursWithinReach(found, floats, current, step, textHeight)
	}
	return found
}

// appendParentNeighboursWithinReach: the parent-spanning floats reachable from the float
// at current in one direction (step -1 or 1) within textHeight of recorded float height,
// appended to found. A candidate counts while the recorded heights of the floats between it
// and the table, and its own, fit the page; the walk stops once they no longer do. Any parent
// float counts, holding a table or only images: papers5/1210's wide image figures beside its
// top-level tables trip the tag builder when those tables break, exactly as a wide tabular
// float does.
func (e *exporter) appendParentNeighboursWithinReach(found []*paperdoc.Node, floats []floatItem, current, step int, textHeight float64) []*paperdoc.Node {
	between := 0.0
	for at := current + step; at >= 0 && at < len(floats); at += step {
		height := e.floatRecordedHeight(floats[at].block)
		if parentWithinReach(floats[at], between, height, textHeight) {
			found = append(found, e.nodes[floats[at].block])
		}
		between += height
		if textHeight > 0 && between > textHeight {
			break
		}
	}
	return found
}

// parentWithinReach: whether item is a parent-spanning float whose recorded height,
// added to the heights recorded between it and the table, fits one page's text height.
// An unmeasured page (textHeight <= 0) imposes no limit.
func parentWithinReach(item floatItem, between, height, textHeight float64) bool {
	if !item.parent {
		return false
	}
	return textHeight <= 0 || between+height <= textHeight
}

// floatRecordedHeight: a float's recorded height in points: its images' heights (an image wider
// than the text width set at the text width, as the writer sets it), its grids' model heights,
// and a line for each caption or note it records. Text between them is not recorded, so the sum
// understates a float's height and the reach above errs towards counting a parent float.
func (e *exporter) floatRecordedHeight(block string) float64 {
	height := 0.0
	var visit func(id string)
	visit = func(id string) {
		node := e.nodes[id]
		if node == nil {
			return
		}
		if node.Type == "float_caption" || node.Type == "note" {
			height += e.floatLinePt(node)
		}
		for _, span := range node.Content {
			height += e.spanRecordedHeight(span)
		}
		for _, child := range node.Children {
			visit(child)
		}
	}
	visit(block)
	return height
}

// spanRecordedHeight: one span's recorded height, in points: an image's height (scaled to
// the text width when wider, as the writer sets it), or a grid's model height. A span with
// no recorded height, and every other span, records nothing.
func (e *exporter) spanRecordedHeight(span *paperdoc.Span) float64 {
	if span == nil || span.HeightSP == nil {
		return 0
	}
	switch {
	case span.Type == "image":
		return e.imageRecordedHeight(span)
	case span.Grid != nil:
		return tableModelHeight(span.Grid)
	default:
		return 0
	}
}

// imageRecordedHeight: an image span's recorded height, in points, at the text width when
// the image is wider than that width (as the writer sets it).
func (e *exporter) imageRecordedHeight(span *paperdoc.Span) float64 {
	height := geometry.SPToBP(float64(*span.HeightSP))
	if span.WidthSP == nil {
		return height
	}
	if width := geometry.SPToBP(float64(*span.WidthSP)); width > e.textWidthPtValue() && width > 0 {
		height *= e.textWidthPtValue() / width
	}
	return height
}

// wholeTableReserve: the recorded caption lines and footnotes a whole table keeps under it in
// its float, in points: the table may use the rest of the layout's height (wholeTable). A caption
// is at least a line of its recorded size; a footnote the model records under the float takes its
// share of the page bottom. Each parent-spanning float that can share the table's pages
// (parentNeighbours) keeps its own caption and footnotes under the table too, once each: the
// float's own and its neighbours' last lines are what a scaled table must not overprint
// (papers5/1210's figure* beside a table).
func (e *exporter) wholeTableReserve() float64 {
	return e.wholeTableReserveFor("")
}

// wholeTableReserveFor: wholeTableReserve for a table in the float being written, or, at the
// top level (tableFloat nil), for the table in the block anchor: its neighbours' caption lines.
func (e *exporter) wholeTableReserveFor(anchor string) float64 {
	if e.tableFloat == nil {
		reserve := 0.0
		seen := map[string]bool{}
		for _, neighbour := range e.parentNeighbours("", anchor) {
			if neighbour == nil || seen[neighbour.ID] {
				continue
			}
			seen[neighbour.ID] = true
			reserve += e.floatReserve(neighbour)
		}
		return reserve
	}
	reserve := e.floatReserve(e.tableFloat)
	seen := map[string]bool{e.tableFloat.ID: true}
	for _, neighbour := range e.parentNeighbours(e.tableFloat.ID, "") {
		if neighbour == nil || seen[neighbour.ID] {
			continue
		}
		seen[neighbour.ID] = true
		reserve += e.floatReserve(neighbour)
	}
	return reserve
}

// floatReserve: one line for each caption and footnote the float records under the table, in
// points (a hand-built page whose ids are missing from the node map reserves nothing).
func (e *exporter) floatReserve(float *paperdoc.Node) float64 {
	if !e.present(float.Children) {
		return 0
	}
	reserve := 0.0
	for _, part := range e.nodesOf(float) {
		switch part.Type {
		case "float_caption", "note":
			reserve += e.floatLinePt(part)
		}
	}
	return reserve
}

// floatLinePt: one line of a caption or footnote part, in points: its largest recorded span
// size (the layout's normalsize when the part records none, Typst's default text size when the
// page records none) on the page's measured baseline (pitch over text size, from the layout),
// or on LaTeX's documented 10 pt on 12 pt baseline (6/5) when the layout measured no pitch.
// The line protects the caption from the scaled table's last rows: scaled to the layout's
// whole height, the block overprints the caption below it (papers5/1210).
func (e *exporter) floatLinePt(part *paperdoc.Node) float64 {
	size := 0.0
	var visit func(id string)
	visit = func(id string) {
		node := e.nodes[id]
		if node == nil {
			return
		}
		for _, span := range node.Content {
			if span != nil && span.Style != nil && span.Style.SizeSP != nil {
				size = max(size, geometry.SPToBP(float64(*span.Style.SizeSP)))
			}
		}
		for _, child := range node.Children {
			visit(child)
		}
	}
	if part != nil {
		visit(part.ID)
	}
	if size == 0 {
		size = e.page.textSize
	}
	if size == 0 {
		size = defaultTextSizePt
	}
	ratio := 6.0 / 5.0 // LaTeX's 10 pt face on a 12 pt baseline.
	if e.page.pitch > 0 && e.page.textSize > 0 {
		ratio = e.page.pitch / e.page.textSize
	}
	return size * ratio
}

// floatImageStats: the widest recorded element (an image or a grid) under node, the height the images
