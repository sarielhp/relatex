package typstfloats

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
	"github.com/sarielhp/relatex/internal/typstsource/typsttables"
)

// Parent-spanning floats beside a breakable table: how far a wide float's reach
// extends (one page of recorded float height), and the caption reserve a whole
// table keeps under it. Moved from listsfloats.go (2026-12-13, T46c round).

// ParentNeighbours is the parent-spanning floats that can share a page with a breakable table,
// each once: the table in the float whose body is being written (in), or, at the top level
// (in == ""), the table in the block anchor holding its grid. Typst's tag builder fails when a
// parent float and a breakable table share a page, so the reach of a parent float is a page's
// worth of recorded float height, not a count of floats and not the whole document: walking
// either side of the table (its float, or its block) in reading order, a candidate counts while
// the recorded heights of the floats between it and the table, and its own, fit the layout's
// text height (one page). The table's own float counts unconditionally (a wide float holding
// the tabular shares the page by construction). A top-level table with no anchor has no
// neighbours. Cached per in and anchor (parentNeighboursIn).
func ParentNeighbours(ctx *core.Ctx, env core.Env, in, anchor string) []*paperdoc.Node {
	key := in + "\x00" + anchor
	memo := state(ctx)
	if memo.neighboursSet && memo.neighboursIn == key {
		return memo.neighbours
	}
	found := parentNeighboursAt(ctx, env, in, anchor)
	memo.neighbours, memo.neighboursIn, memo.neighboursSet = found, key, true
	return found
}

func parentNeighboursAt(ctx *core.Ctx, env core.Env, in, anchor string) []*paperdoc.Node {
	if ctx.Doc.Document == nil || ctx.Doc.Document.Root == "" || ctx.Doc.Nodes[ctx.Doc.Document.Root] == nil {
		return nil
	}
	if in == "" && anchor != "" && ctx.Doc.Nodes[anchor] == nil {
		return nil
	}
	if in != "" {
		return parentNeighboursWithinReach(ctx, env)
	}
	if anchor == "" {
		return nil
	}
	return parentNeighboursWithinReachOf(ctx, env, anchor)
}

// parentNeighboursWithinReachOf: the parent-spanning floats within one page of recorded
// float height of a top-level table standing in the block anchor, walking either side of the
// anchor in reading order. A top-level breakable table beside a near wide float is set whole
// exactly as one in a float is (papers5/1210's top-level tables beside its wide figures trip
// the same tag builder when they break); a wide float a page's worth of recorded float heights
// away is no neighbour, so a far longtable still breaks as LaTeX broke it.
func parentNeighboursWithinReachOf(ctx *core.Ctx, env core.Env, anchor string) []*paperdoc.Node {
	floats, _ := FloatOrder(ctx, env)
	current, ok := floatAnchorIndex(ctx, anchor)
	if !ok {
		return nil
	}
	textHeight := ctx.Page.Height - ctx.Page.Top - ctx.Page.Bottom
	found := []*paperdoc.Node{}
	// Left from the float just before the anchor (current), right from the float just
	// after it (current+1); append... starts past the index it is given.
	found = appendParentNeighboursWithinReach(ctx, found, floats, current+1, -1, textHeight)
	found = appendParentNeighboursWithinReach(ctx, found, floats, current, 1, textHeight)
	return found
}

// floatAnchorIndex: the float just before the block anchor in reading order (the index the
// reach walks back from), and whether the anchor stands in the body at all. The walk visits
// blocks in reading order, counting the floats passed before the anchor.
func floatAnchorIndex(ctx *core.Ctx, anchor string) (int, bool) {
	seen, at, found := 0, -1, false
	ctx.Walk(ctx.Doc.Document.Root, func(node *paperdoc.Node) {
		if node.ID == anchor && !found {
			at, found = seen-1, true
		}
		if node.Type == "figure_float" || node.Type == "table_float" {
			seen++
		}
	})
	return at, found
}

// parentNeighboursWithinReach: the parent-spanning floats within one page of recorded float
// height of the float whose body is being written, walking either side of it in reading order
// (appendParentNeighboursWithinReach). The table's own float counts unconditionally (a wide
// float holding the tabular shares the page by construction).
func parentNeighboursWithinReach(ctx *core.Ctx, env core.Env) []*paperdoc.Node {
	floats, table := FloatOrder(ctx, env)
	current := slices.IndexFunc(floats, func(item FloatItem) bool { return table != nil && item.Block == table.Block })
	if current < 0 {
		return nil
	}
	textHeight := ctx.Page.Height - ctx.Page.Top - ctx.Page.Bottom
	found := []*paperdoc.Node{}
	if floats[current].Parent && floats[current].Table {
		found = append(found, ctx.Doc.Nodes[floats[current].Block])
	}
	for _, step := range []int{-1, 1} {
		found = appendParentNeighboursWithinReach(ctx, found, floats, current, step, textHeight)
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
func appendParentNeighboursWithinReach(ctx *core.Ctx, found []*paperdoc.Node, floats []FloatItem, current, step int, textHeight float64) []*paperdoc.Node {
	between := 0.0
	for at := current + step; at >= 0 && at < len(floats); at += step {
		height := FloatRecordedHeight(ctx, floats[at].Block)
		if parentWithinReach(floats[at], between, height, textHeight) {
			found = append(found, ctx.Doc.Nodes[floats[at].Block])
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
func parentWithinReach(item FloatItem, between, height, textHeight float64) bool {
	if !item.Parent {
		return false
	}
	return textHeight <= 0 || between+height <= textHeight
}

// FloatRecordedHeight is a float's recorded height in points: its images' heights (an image wider
// than the text width set at the text width, as the writer sets it), its grids' model heights,
// and a line for each caption or note it records. Text between them is not recorded, so the sum
// understates a float's height and the reach above errs towards counting a parent float.
func FloatRecordedHeight(ctx *core.Ctx, block string) float64 {
	height := 0.0
	var visit func(id string)
	visit = func(id string) {
		node := ctx.Doc.Nodes[id]
		if node == nil {
			return
		}
		if node.Type == "float_caption" || node.Type == "note" {
			height += floatLinePt(ctx, node)
		}
		for _, span := range node.Content {
			height += spanRecordedHeight(ctx, span)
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
func spanRecordedHeight(ctx *core.Ctx, span *paperdoc.Span) float64 {
	if span == nil {
		return 0
	}
	switch {
	case span.Type == "image":
		if span.HeightSP == nil {
			return 0
		}
		return imageRecordedHeight(ctx, span)
	case span.Grid != nil:
		return typsttables.TableModelHeight(span.Grid)
	default:
		return 0
	}
}

// imageRecordedHeight: an image span's recorded height, in points, at the text width when
// the image is wider than that width (as the writer sets it).
func imageRecordedHeight(ctx *core.Ctx, span *paperdoc.Span) float64 {
	height := geometry.SPToBP(float64(*span.HeightSP))
	if span.WidthSP == nil {
		return height
	}
	if width := geometry.SPToBP(float64(*span.WidthSP)); width > ctx.TextWidthPt() && width > 0 {
		height *= ctx.TextWidthPt() / width
	}
	return height
}

// WholeTableReserve is the recorded caption lines and footnotes a whole table keeps under it in
// its float, in points: the table may use the rest of the layout's height (wholeTable). A caption
// is at least a line of its recorded size; a footnote the model records under the float takes its
// share of the page bottom. Each parent-spanning float that can share the table's pages
// (parentNeighbours) keeps its own caption and footnotes under the table too, once each: the
// float's own and its neighbours' last lines are what a scaled table must not overprint
// (papers5/1210's figure* beside a table).
func WholeTableReserve(ctx *core.Ctx, env core.Env) float64 {
	return WholeTableReserveFor(ctx, env, "")
}

// WholeTableReserveFor is WholeTableReserve for a table in the float being written, or, at the
// top level (tableFloat nil), for the table in the block anchor: its neighbours' caption lines.
func WholeTableReserveFor(ctx *core.Ctx, env core.Env, anchor string) float64 {
	if env.TableFloat == nil {
		reserve := 0.0
		seen := map[string]bool{}
		for _, neighbour := range ParentNeighbours(ctx, env, "", anchor) {
			if neighbour == nil || seen[neighbour.ID] {
				continue
			}
			seen[neighbour.ID] = true
			reserve += floatReserve(ctx, neighbour)
		}
		return reserve
	}
	reserve := floatReserve(ctx, env.TableFloat)
	seen := map[string]bool{env.TableFloat.ID: true}
	for _, neighbour := range ParentNeighbours(ctx, env, env.TableFloat.ID, "") {
		if neighbour == nil || seen[neighbour.ID] {
			continue
		}
		seen[neighbour.ID] = true
		reserve += floatReserve(ctx, neighbour)
	}
	return reserve
}

// floatReserve: one line for each caption and footnote the float records under the table, in
// points (a hand-built page whose ids are missing from the node map reserves nothing).
func floatReserve(ctx *core.Ctx, float *paperdoc.Node) float64 {
	if !present(ctx, float.Children) {
		return 0
	}
	reserve := 0.0
	for _, part := range ctx.ChildNodes(float) {
		switch part.Type {
		case "float_caption", "note":
			reserve += floatLinePt(ctx, part)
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
func floatLinePt(ctx *core.Ctx, part *paperdoc.Node) float64 {
	size := 0.0
	var visit func(id string)
	visit = func(id string) {
		node := ctx.Doc.Nodes[id]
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
		size = ctx.Page.TextSize
	}
	if size == 0 {
		size = pagesetup.DefaultTextSizePt
	}
	ratio := 6.0 / 5.0 // LaTeX's 10 pt face on a 12 pt baseline.
	if ctx.Page.Pitch > 0 && ctx.Page.TextSize > 0 {
		ratio = ctx.Page.Pitch / ctx.Page.TextSize
	}
	return size * ratio
}

// floatImageStats: the widest recorded element (an image or a grid) under node, the height the images

// orderedSeriesMatches reports whether the list can keep Typst's own #enum numbering: every
// item has no recorded label (the model recorded no labels, so the list numbers from 1), or
// every item has a recorded label in first's form and consecutive from start. A recorded gap
// with an unlabelled item beside it is not a numbered series: the unlabelled item prints no
// marker (a LaTeX \item[]), not the next number.
func orderedSeriesMatches(items []renderedItem, first itemLabelForm, start int64) bool {
	allUnlabelled := true
	for _, item := range items {
		if item.label != nil {
			allUnlabelled = false
			break
		}
	}
	if allUnlabelled {
		return true
	}
	for index, item := range items {
		label := item.label
		if label == nil {
			return false
		}
		if label.open != first.open || label.close != first.close || label.kind != first.kind ||
			!label.value.Valid || label.value.Number.Int64() != start+int64(index) {
			return false
		}
	}
	return true
}

// orderedMarkedList: each item prints its recorded label before its body, with no marker
// of Typst's own; an item whose label the model does not record (a LaTeX \item[]) prints
// no marker.
func orderedMarkedList(items []renderedItem) string {
	bodies := make([]string, len(items))
	for index, item := range items {
		marker := ""
		if item.label != nil {
			marker = strtext.Escape(item.label.open + item.label.text + item.label.close)
		}
		bodies[index] = "[" + markup.JoinPresent(" ", marker, item.body) + "]"
	}
	return "#list(marker: none, " + strings.Join(bodies, ", ") + ")"
}

// WideFloatOptions in a two-column setup, a float whose widest recorded element (an
// image's or a grid's width_sp) is wider than a column is a wide float (figure*/table*):
// it spans both columns at the top of its page, as LaTeX set it. "" in a one-column
// setup or for a column-wide float, which stays in the flow where it was written.
func WideFloatOptions(ctx *core.Ctx, node *paperdoc.Node) string {
	page := ctx.Page
	column := page.ColumnWidthPt()
	widest, stack, images := floatImageStats(ctx, node, column)
	textHeight := page.Height - page.Top - page.Bottom
	tallHeight := 0.4 * textHeight
	if page.Columns <= 1 {
		// A single-column figure the model records as floating, tall enough to fill a good part of
		// the text height, floats to where it fits instead of being pinned in the flow past the
		// column's remaining height.
		if textHeight > 0 && isFloatNode(node) && recordedFloatPlacement(node) &&
			max(stack, FloatRecordedHeight(ctx, node.ID)) > tallHeight {
			return ", placement: auto"
		}
		return ""
	}
	// Images that, stacked at the column width, fill the text height cannot be a column float: LaTeX set
	// them in rows across the page (papers2/0349's six panels stacked past the page bottom). A float whose
	// caption LaTeX printed inside one column is a column float whatever its images' stack: its panels
	// stand in rows of the column (papers3/0557 Figs. 3 and 4, 2x2 and 3x2 panels of 107.51pt).
	stacked := images >= 2 && stack > 0.6*textHeight && !page.ColumnByCaption(ctx.Doc.Nodes, node)
	if widest > column*1.25 || stacked || WideByCaption(ctx, node) || page.CaptionsOnBothSides(ctx.Doc.Nodes, node) {
		return ", placement: top, scope: \"parent\""
	}
	// A column float that fills a good part of the column floats to where it fits, as LaTeX floated it: an
	// unbreakable block set in the flow past the column's remaining height ran off the page (papers2/0349 Fig. 4).
	if images >= 1 && stack > tallHeight {
		return ", placement: auto"
	}
	// With a long caption a shorter image does the same; placed at the bottom, Typst moves it on to a
	// column with room where auto and top run it off the page (papers4/0952 Fig. 3).
	if images >= 1 && stack+floatCaptionHeight(ctx, node) > tallHeight {
		return ", placement: bottom"
	}
	// A non-image float the model records as floating (a text figure or table) takes the
	// placement LaTeX gave it too: Typst's default pins it in the column flow.
	if recordedFloatPlacement(node) && images == 0 {
		return ", placement: auto"
	}
	return ""
}

// isFloatNode reports whether node is one of the document's float nodes (both are written
// as Typst #figure).
func isFloatNode(node *paperdoc.Node) bool {
	return node != nil && (node.Type == "figure_float" || node.Type == "table_float")
}

// recordedFloatPlacement reports whether the model records a floating placement (here,
// top, bottom or page) on the float node: the collector records it outside the typed
// node fields, in the node's or its semantics' extra JSON object, under a placement or
// floating key. Other extras (provenance, caption, marker) are not placements.
func recordedFloatPlacement(node *paperdoc.Node) bool {
	if node == nil {
		return false
	}
	if extraFloatPlacement(node.Extra) {
		return true
	}
	return node.Semantics != nil && extraFloatPlacement(node.Semantics.Extra)
}

func extraFloatPlacement(extra map[string]any) bool {
	for key, value := range extra {
		if extraFloatPlacementField(strings.ToLower(key), value) {
			return true
		}
	}
	return false
}

func extraFloatPlacementField(key string, value any) bool {
	switch key {
	case "provenance", "caption", "marker":
		return false
	case "semantics", "extra":
		nested, ok := value.(map[string]any)
		return ok && extraFloatPlacement(nested)
	}
	if placementKey(key) {
		return floatPlacementValue(value)
	}
	switch nested := value.(type) {
	case map[string]any:
		return extraFloatPlacement(nested)
	case []any:
		return slices.ContainsFunc(nested, func(item any) bool {
			record, ok := item.(map[string]any)
			return ok && extraFloatPlacement(record)
		})
	}
	return false
}

// placementKey reports whether a field name records a float's placement or floating flag.
func placementKey(lower string) bool {
	return lower == "placement" || lower == "float_placement" || lower == "float" ||
		lower == "floating" || lower == "is_float" || strings.Contains(lower, "placement")
}

func floatPlacementValue(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return floatPlacementString(typed)
	case []any:
		return slices.ContainsFunc(typed, floatPlacementValue)
	case []string:
		return slices.ContainsFunc(typed, floatPlacementString)
	case map[string]any:
		return mapFloatPlacement(typed)
	}
	return false
}

func mapFloatPlacement(entries map[string]any) bool {
	for _, item := range entries {
		if flag, ok := item.(bool); ok {
			if flag {
				return true
			}
			continue
		}
		if floatPlacementValue(item) {
			return true
		}
	}
	return false
}

// floatPlacementString reads a recorded placement value: the placement name ("here",
// "top", "bottom", "page") or a LaTeX placement spec ("htbp", "!t", "H").
func floatPlacementString(value string) bool {
	lower := strings.ToLower(strings.TrimSpace(value))
	if lower == "" {
		return false
	}
	fields := strings.FieldsFunc(lower, func(char rune) bool {
		return strings.ContainsRune(" \t\n\v\f\r,;/|+", char)
	})
	for _, field := range fields {
		field = strings.Trim(field, "[]!?")
		switch field {
		case "here", "top", "bottom", "page", "h", "t", "b", "p":
			return true
		}
		if placementSpec(field) {
			return true
		}
	}
	return false
}

func placementSpec(value string) bool {
	if value == "" {
		return false
	}
	hasPlacement := false
	for _, char := range value {
		switch char {
		case 'h', 't', 'b', 'p', 'H':
			hasPlacement = true
		case '!':
		default:
			return false
		}
	}
	return hasPlacement
}

// floatBodyImage returns the float body's sole image span when the body is exactly one image
// (blank text spans beside it allowed) with recorded positive width and height, nil otherwise.
// A body holding another image, a grid, math, or other content is not capped as one image.
func floatBodyImage(parts []*paperdoc.Node, caption *paperdoc.Node) *paperdoc.Span {
	var found *paperdoc.Span
	for _, part := range parts {
		if caption != nil && part.ID == caption.ID {
			continue
		}
		if part.Type != "paragraph" || len(part.Children) > 0 {
			return nil
		}
		for _, span := range part.Content {
			if span == nil {
				continue
			}
			switch {
			case span.Type == "image":
				if found != nil || span.WidthSP == nil || span.HeightSP == nil ||
					*span.WidthSP <= 0 || *span.HeightSP <= 0 {
					return nil
				}
				found = span
			case span.Type == "text" && !span.LineBreak && strings.TrimSpace(strtext.PtrText(span.Text)) == "":
			default:
				return nil
			}
		}
	}
	return found
}

// floatImageDisplayHeight is an image span's displayed height in points: its recorded height,
// scaled down when its recorded width is wider than the float's container width (a wide float's
// text width, else a column's width), as Typst sets it.
func floatImageDisplayHeight(ctx *core.Ctx, span *paperdoc.Span, wide bool) float64 {
	width := ctx.Page.ColumnWidthPt()
	if wide {
		width = ctx.TextWidthPt()
	}
	height := geometry.SPToBP(float64(*span.HeightSP))
	recorded := geometry.SPToBP(float64(*span.WidthSP))
	if width > 0 && recorded > width {
		height *= width / recorded
	}
	return height
}

// floatBodyHeightLimit is the height a float's image body may take on the page: the page's
// recorded text height less one line for the caption (floatLinePt, 0 when uncaptioned), 0 when
// the layout records no page height.
func floatBodyHeightLimit(ctx *core.Ctx, caption *paperdoc.Node) float64 {
	textHeight := ctx.Page.Height - ctx.Page.Top - ctx.Page.Bottom
	if textHeight <= 0 {
		return 0
	}
	if caption != nil {
		textHeight -= max(floatLinePt(ctx, caption), printedHeight(ctx, caption))
	}
	if textHeight <= 0 {
		return 0
	}
	return textHeight
}

// capFloatBodyHeight keeps a float's images within the recorded page text height
// under its caption: when the image's recorded displayed height exceeds that limit, the body is
// set in an unbreakable layout that scales it down to the limit; a fitting figure is unchanged.
func capFloatBodyHeight(ctx *core.Ctx, parts []*paperdoc.Node, caption *paperdoc.Node, wide bool, body string) string {
	limit := floatBodyHeightLimit(ctx, caption)
	if limit <= 0 {
		return body
	}
	span := floatBodyImage(parts, caption)
	if span == nil && !stackTooTall(ctx, parts, caption, limit) || span != nil && floatImageDisplayHeight(ctx, span, wide) <= limit {
		return body
	}
	if len(body) < 2 || body[0] != '[' || body[len(body)-1] != ']' {
		return body
	}
	inner := body[1 : len(body)-1]
	if inner == "" {
		return body
	}
	wrapped := "#block(breakable: false)[#layout(size => { let b = [" + inner +
		"]; let m = measure(b, width: size.width); let lim = " + strtext.FormatPoints(limit) +
		"; if m.height > lim { let f = lim / m.height; scale(x: f * 100%, y: f * 100%, reflow: true, b) } else { b } })]"
	return "[" + wrapped + "]"
}

// floatReleaseEnv marks a floating figure as an owner of deferred notes so its body's notes are
// written after the figure with typstinline.FloatNotesRelease; an outer page float keeps ownership.
func floatReleaseEnv(env core.Env, options string) (core.Env, bool) {
	if env.PageFloat || !strings.Contains(options, "placement:") {
		return env, false
	}
	env.PageFloat = true
	return env, true
}

// capFloatFigure caps a figure body unless its caption is written inside the body.
func capFloatFigure(ctx *core.Ctx, parts []*paperdoc.Node, caption *paperdoc.Node, wide bool, figure string, captionInBody bool) string {
	if captionInBody {
		return figure
	}
	return capFloatBodyHeight(ctx, parts, caption, wide, figure)
}

// finishFloatElement scopes a separate caption's recorded size and appends the note release mark
// when this figure owns the float's deferred notes.
func finishFloatElement(ctx *core.Ctx, caption *paperdoc.Node, element string, captionInBody, releaseNotes bool) string {
	if !captionInBody {
		element = scopeCaptionSize(ctx, caption, element)
	}
	if releaseNotes {
		element += typstinline.FloatNotesRelease
	}
	return element
}

func floatEnvWidth(env core.Env, node *paperdoc.Node) float64 {
	if node == nil || node.Semantics == nil || node.Semantics.WidthSP == nil || *node.Semantics.WidthSP <= 0 {
		return env.FloatWidthPt
	}
	return strtext.RubyRound(geometry.SPToBP(float64(*node.Semantics.WidthSP)))
}
