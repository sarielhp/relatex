package blocks

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/typstmath"
)

// ---- drawings inside a display ----

// A drawing's canvas is its box rounded outward to whole big points, so it is up to maxPictureMargin wider and
// taller than the box the formula keeps for it (pictureTolerance: the lengths are rounded).
const (
	maxPictureMargin = 3.5
	pictureTolerance = 0.1
	spPerPoint       = 65536.0
)

// heldPicture is a drawing beside a formula: its span and the block it stands in (an index in the run).
type heldPicture struct {
	span  *paperdoc.Span
	block int
}

// formulaSlot is a formula's empty box: the formula, the box's index in it, its size and its display (an index in the run).
type formulaSlot struct {
	math  string
	index int
	size  typstmath.PictureSlot
	block int
}

// IndexPictures finds the place of every drawing a display formula holds. TeX sets the drawing in the formula;
// the model keeps it as an image in the display after the formula, or in a paragraph of its own before or after the
// display. Such a paragraph is printed by the display.
func IndexPictures(ctx *core.Ctx) {
	ctx.Math.Pictures.Slots = map[string]map[int]*paperdoc.Span{}
	ctx.Math.Pictures.ByDisplay = map[string][]*paperdoc.Span{}
	for _, id := range ctx.SortedIDs() {
		run := []*paperdoc.Node{}
		for _, child := range ctx.Node(id).Children {
			if ctx.Consumed(child) {
				continue // a tag paragraph, printed as the display's number
			}
			node := ctx.Node(child)
			if node.Type == "display_math" || pictureParagraph(ctx, node) {
				run = append(run, node)
				continue
			}
			placeRun(ctx, run)
			run = run[:0]
		}
		placeRun(ctx, run)
	}
}

// pictureParagraph: a paragraph of images alone, with no label.
func pictureParagraph(ctx *core.Ctx, node *paperdoc.Node) bool {
	if node.Type != "paragraph" || len(ctx.LabelReader().Of(node.ID)) > 0 {
		return false
	}
	images := imageSpans(node)
	blank := func(span *paperdoc.Span) bool {
		return span.Type == "text" && strtext.Strip(strtext.PtrText(span.Text)) == ""
	}
	return len(images) > 0 && !slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool { return span.Type != "image" && !blank(span) })
}

func imageSpans(node *paperdoc.Node) []*paperdoc.Span {
	images := []*paperdoc.Span{}
	for _, span := range node.Content {
		if span.Type == "image" {
			images = append(images, span)
		}
	}
	return images
}

// placeRun gives the boxes of the run's formulas their drawings. A paragraph is printed by the displays only when they
// hold all its drawings.
func placeRun(ctx *core.Ctx, run []*paperdoc.Node) {
	pictures, slots := []heldPicture{}, []formulaSlot{}
	for block, node := range run {
		for _, span := range imageSpans(node) {
			pictures = append(pictures, heldPicture{span: span, block: block})
		}
		slots = append(slots, displaySlots(ctx, node, block)...)
	}
	matched := matchPictures(run, pictures, slots)
	for {
		partial := partlyMatched(run, pictures, matched)
		if partial < 0 {
			break
		}
		pictures = slices.DeleteFunc(pictures, func(picture heldPicture) bool { return picture.block == partial })
		matched = matchPictures(run, pictures, slots)
	}
	for at, picture := range pictures {
		display := run[picture.block]
		if slot := matched[at]; slot >= 0 {
			place := slots[slot]
			if ctx.Math.Pictures.Slots[place.math] == nil {
				ctx.Math.Pictures.Slots[place.math] = map[int]*paperdoc.Span{}
			}
			picture.span = onBaseline(picture.span, place.size)
			ctx.Math.Pictures.Slots[place.math][place.index] = picture.span
			if display.Type == "paragraph" {
				ctx.Consume(display.ID)
			}
			display = run[place.block]
		}
		// A display with no formula prints its images itself (singleDisplay).
		if display.Type == "display_math" && ctx.DisplayFormula(display.Content) >= 0 {
			ctx.Math.Pictures.ByDisplay[display.ID] = append(ctx.Math.Pictures.ByDisplay[display.ID], picture.span)
		}
	}
}

func displaySlots(ctx *core.Ctx, node *paperdoc.Node, block int) []formulaSlot {
	index := -1
	if node.Type == "display_math" {
		index = ctx.DisplayFormula(node.Content)
	}
	if index < 0 {
		return nil
	}
	math := ctx.Node(markup.ReqStr(node.Content[index].Node, "node"))
	slots := []formulaSlot{}
	for at, size := range typstmath.PictureSlots(markup.ReqStr(math.MathML, "mathml")) {
		slots = append(slots, formulaSlot{math: math.ID, index: at, size: size, block: block})
	}
	return slots
}

// partlyMatched is a paragraph (an index in the run) some of whose drawings no formula holds, -1 for none.
func partlyMatched(run []*paperdoc.Node, pictures []heldPicture, matched []int) int {
	for at, picture := range pictures {
		if matched[at] < 0 && run[picture.block].Type == "paragraph" {
			return picture.block
		}
	}
	return -1
}

// matchPictures is the box of each drawing (an index in slots, -1 for none): both are in reading order, a drawing fits
// its box and stands in the box's display or the block beside it. Most drawings are placed, a display's own first.
func matchPictures(run []*paperdoc.Node, pictures []heldPicture, slots []formulaSlot) []int {
	best := make([][]int, len(pictures)+1)
	for i := range best {
		best[i] = make([]int, len(slots)+1)
	}
	worth := func(i, j int) int {
		distance := pictures[i].block - slots[j].block
		switch {
		case distance < -1 || distance > 1 || !fitsSlot(pictures[i].span, slots[j].size):
			return 0
		case distance == 0:
			return len(pictures) + 1
		case run[pictures[i].block].Type == "paragraph":
			return 1
		}
		return 0
	}
	for i := range slices.Backward(pictures) {
		for j := len(slots) - 1; j >= 0; j-- {
			best[i][j] = max(best[i+1][j], best[i][j+1])
			if value := worth(i, j); value > 0 {
				best[i][j] = max(best[i][j], best[i+1][j+1]+value)
			}
		}
	}
	matched := make([]int, len(pictures))
	for i, j := 0, 0; i < len(pictures); i++ {
		matched[i] = -1
		for j < len(slots) && best[i][j] == best[i][j+1] {
			j++
		}
		if j < len(slots) && best[i][j] > best[i+1][j] {
			matched[i] = j
			j++
		}
	}
	return matched
}

// fitsSlot: the drawing's canvas is the box, or a little larger.
func fitsSlot(span *paperdoc.Span, slot typstmath.PictureSlot) bool {
	if span.WidthSP == nil || span.HeightSP == nil {
		return false
	}
	within := func(canvas, box float64) bool {
		return canvas > box-pictureTolerance && canvas < box+maxPictureMargin
	}
	return within(float64(*span.WidthSP)/spPerPoint, slot.Width) && within(float64(*span.HeightSP)/spPerPoint, slot.Height+slot.Depth)
}

// onBaseline is the drawing with the depth it has in its formula: the span records only what its canvas adds below the
// box, whose own depth the formula keeps. An xy-pic diagram has a depth of its own, which the formula replaces (\vcenter);
// its canvas is as much larger below as above.
func onBaseline(span *paperdoc.Span, slot typstmath.PictureSlot) *paperdoc.Span {
	placed := *span
	depth := int64(slot.Depth * spPerPoint)
	switch {
	case span.DepthSP == nil:
	case *span.DepthSP < maxPictureMargin*spPerPoint:
		depth += *span.DepthSP
	case span.HeightSP != nil:
		depth += max(0, *span.HeightSP-int64((slot.Height+slot.Depth)*spPerPoint)) / 2
	}
	placed.DepthSP = &depth
	return &placed
}

// withStrayPictures is the displays' markup followed by those of their drawings it does not hold: one with no box in
// the formula, or one whose formula could not be written.
func withStrayPictures(ctx *core.Ctx, displays []*paperdoc.Node, output string) string {
	parts := []string{output}
	rest := output
	for _, display := range displays {
		for _, span := range ctx.Math.Pictures.ByDisplay[display.ID] {
			drawn := ctx.Math.Pictures.Markup(span)
			if strings.Contains(rest, drawn) {
				rest = strings.Replace(rest, drawn, "", 1)
				continue
			}
			parts = append(parts, "#align(center)["+drawn+"]")
		}
	}
	return strings.Join(parts, "\n\n")
}
