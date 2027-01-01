package panels

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

const (
	// sameLinePt is how far apart, in points, the baselines of one printed line may be.
	sameLinePt = 3.0
	// besideDropPt is how far apart the first lines of two captions side by side may be: figures of different heights
	// are centred on one another.
	besideDropPt = 40.0
	// stackedShare is how much of two rows' heights the page has to have for them at least: rows over one another may
	// overlap a little (a negative space between them).
	stackedShare = 0.75
)

// PrintedBeside reports whether LaTeX printed two paragraphs of a float side by side, the left one wholly before the
// right one at about the same height: what they caption stands side by side, whatever its recorded widths come to
// (papers5/1239 Fig. 5, two images each wider than half the text in minipages that overlap them). Captions of stacked
// figures stand over one another.
func PrintedBeside(ctx *core.Ctx, left, right *paperdoc.Node) bool {
	leftPage, leftTop, ok := ctx.Page.Printed.Top(left.ID)
	if !ok {
		return false
	}
	rightPage, rightTop, ok := ctx.Page.Printed.Top(right.ID)
	if !ok || leftPage != rightPage || math.Abs(leftTop-rightTop) > besideDropPt {
		return false
	}
	end, start := math.Inf(-1), math.Inf(1)
	for _, glyph := range ctx.Page.Printed.Glyphs(left.ID) {
		end = max(end, glyph.X)
	}
	for _, glyph := range ctx.Page.Printed.Glyphs(right.ID) {
		start = min(start, glyph.X)
	}
	return end < start
}

// besidePrevious reports whether LaTeX printed a lone panel's subcaption beside the one of the panel before it.
func besidePrevious(ctx *core.Ctx, previous, panel *miniPanel) bool {
	return len(previous.subcapParas) > 0 && len(panel.subcapParas) > 0 &&
		PrintedBeside(ctx, previous.subcapParas[0], panel.subcapParas[0])
}

// markPrintedRow marks the panels of a row paragraph as standing beside one another when each has a subcaption and
// LaTeX printed all of the paragraph's text on one line.
func markPrintedRow(ctx *core.Ctx, node *paperdoc.Node, panels []*FloatPanel) {
	low, high := math.Inf(1), math.Inf(-1)
	for _, glyph := range ctx.Page.Printed.Glyphs(node.ID) {
		low, high = min(low, glyph.Y), max(high, glyph.Y)
	}
	if high < low || high-low > sameLinePt {
		return
	}
	if slices.ContainsFunc(panels, func(panel *FloatPanel) bool {
		return strtext.Strip(markup.Plain(&paperdoc.Node{Content: panel.spans})) == ""
	}) {
		return
	}
	for _, panel := range panels[1:] {
		panel.beside = true
	}
}

// printedRows is the rows a paragraph's pictures are set in, given those their widths come to (panelRowChunks): one row
// instead of two when the two are higher together than the room LaTeX left for them on the page, from the last line
// above their float, or from the head of the page, to the caption under it. The pictures stood side by side then, over
// the margin or into one another (papers4/1001 Fig. 1, papers6/1049 Fig. 3): TeX breaks no line where the pictures
// before the break leave it too loose.
func printedRows(ctx *core.Ctx, facts *Facts, node *paperdoc.Node, images []*paperdoc.Span, rows [][]int) [][]int {
	if len(rows) != 2 {
		return rows
	}
	page, left, right, foot, ok := captionBelow(ctx, facts, node)
	if !ok {
		return rows
	}
	float := enclosingFloat(ctx, facts, node.ID)
	head := max(ctx.Page.Top, ctx.Page.Printed.LastAbove(page, left, right, foot, func(id string) bool {
		return enclosingFloat(ctx, facts, id) == float
	}))
	second := len(rows[0])
	if foot-head < float64(stackedShare*(rowHeight(images[:second])+rowHeight(images[second:]))) {
		return [][]int{slices.Concat(rows...)}
	}
	return rows
}

// captionBelow is where LaTeX printed the caption that follows a paragraph in its float: its page, the left and right
// ends of its glyphs there and its first baseline. ok is false for a float without one or whose caption stands first.
func captionBelow(ctx *core.Ctx, facts *Facts, node *paperdoc.Node) (page int, left, right, top float64, ok bool) {
	float := enclosingFloat(ctx, facts, node.ID)
	if float == nil || !slices.Contains(float.Children, node.ID) {
		return 0, 0, 0, 0, false
	}
	left, right = math.Inf(1), math.Inf(-1)
	for _, id := range float.Children[slices.Index(float.Children, node.ID):] {
		caption := ctx.Doc.Nodes[id]
		if caption == nil || caption.Type != "float_caption" || len(caption.Children) == 0 {
			continue
		}
		page, top, ok = ctx.Page.Printed.Top(caption.Children[0])
		for _, glyph := range ctx.Page.Printed.Glyphs(caption.Children[0]) {
			if glyph.Page == page {
				left, right = min(left, glyph.X), max(right, glyph.X)
			}
		}
		return page, left, right, top, ok && left < right
	}
	return 0, 0, 0, 0, false
}

// rowHeight is the height of the highest of a row's pictures, in points.
func rowHeight(images []*paperdoc.Span) float64 {
	highest := 0.0
	for _, image := range images {
		if image != nil && image.HeightSP != nil {
			highest = max(highest, geometry.SPToBP(float64(*image.HeightSP)))
		}
	}
	return highest
}

// headedRow reports a paragraph of several images each with its label before it, "(a) image (b) image" (papers/0059
// Fig. 2): the first one opens with a label of a sequence, text stands before every image and none after the last.
func headedRow(spans []*paperdoc.Span) bool {
	images := 0
	text := "" // since the last image
	for _, span := range spans {
		if span.Type != "image" {
			text += markup.Plain(&paperdoc.Node{Content: []*paperdoc.Span{span}})
			continue
		}
		text = strtext.Strip(text)
		if text == "" || images == 0 && !sequenceSubcapMarker(text) {
			return false
		}
		images++
		text = ""
	}
	return images >= 2 && strtext.Strip(text) == ""
}

// legendStart is where a legend begins in a row paragraph: the first of its last pictures that are all keys, two at
// least; the paragraph's length without one. A legend is a line of small colour samples with their names behind them
// (papers6/1078), where samples set as panels had their names piled up under them.
func legendStart(spans []*paperdoc.Span) int {
	start, keys := len(spans), 0
	for index, span := range slices.Backward(spans) {
		if span.Type != "image" {
			continue
		}
		if !legendKey(spans, index) {
			break
		}
		start, keys = index, keys+1
	}
	if keys < 2 {
		return len(spans)
	}
	return start
}

// legendKey reports the picture at index as no higher than the letters of the text that follows it.
func legendKey(spans []*paperdoc.Span, index int) bool {
	height := spans[index].HeightSP
	if height == nil {
		return false
	}
	for _, span := range spans[index+1:] {
		if span.Type != "text" {
			return false
		}
		if strtext.Strip(strtext.PtrText(span.Text)) != "" {
			return span.Style != nil && span.Style.SizeSP != nil && *height <= *span.Style.SizeSP
		}
	}
	return false
}
