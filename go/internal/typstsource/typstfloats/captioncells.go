package typstfloats

import (
	"math"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/panels"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// captionCellGutterPt is the space between two captioned figures of one float.
const captionCellGutterPt = 10.0

// captionCell is one of several captioned figures of a float: its parts, its caption, and the recorded width of its
// widest picture or table.
type captionCell struct {
	parts   []*paperdoc.Node
	caption *paperdoc.Node
	above   bool
	widest  float64
}

// captionedRow writes a float of several figures, each with a caption of its own (two minipages side by side), as a
// row of cells when LaTeX printed the captions beside one another: stacked, the first caption read as text of the
// second figure (papers6/1231 Figs. 2 and 3). The cells share the float's width as the printed figures do, and what
// LaTeX set over all of them, a legend, stands over the row (papers3/0776 Figs. 7 and 8). The last caption, the
// figure's own, is what own writes. ok is false for any other float.
func captionedRow(ctx *core.Ctx, env core.Env, node *paperdoc.Node, parts []*paperdoc.Node, own func() string) (string, bool) {
	cells := captionCells(ctx, parts)
	if !printedInRow(ctx, cells) {
		return "", false
	}
	over := takeOver(ctx, cells)
	widest := 0.0
	for _, cell := range cells {
		if len(cell.parts) == 0 {
			return "", false
		}
		widest += cell.widest
	}
	if widest > env.FloatWidthPt+captionCellGutterPt {
		return "", false
	}
	widths := cellWidths(ctx, cells, env.FloatWidthPt)
	total := 0.0
	for _, width := range widths {
		total += width
	}
	room := ctx.MiniContainerWidth(env) - float64(captionCellGutterPt*float64(len(cells)-1))
	columns, written := make([]string, len(cells)), make([]string, len(cells))
	for index, cell := range cells {
		columns[index] = strings.TrimSuffix(strtext.FormatPoints(widths[index]), "pt") + "fr"
		inner := env
		inner.FloatWidthPt = float64(room*widths[index]) / total
		facts := panels.FactsOf(ctx)
		facts.CellWidthPt = inner.FloatWidthPt
		order := []string{floatBodyIn(ctx, inner, facts, node, cell.parts, "")}
		if index == len(cells)-1 {
			order = append(order, "["+own()+"]")
		} else {
			order = append(order, "["+ctx.Render(cell.caption.ID, inner)+"]")
		}
		if cell.above {
			slices.Reverse(order)
		}
		written[index] = "stack(spacing: 0.65em, " + strings.Join(order, ", ") + ")"
	}
	row := "grid(columns: (" + strings.Join(columns, ", ") + "), column-gutter: " + strtext.FormatPoints(captionCellGutterPt) +
		", align: center + top, " + strings.Join(written, ", ") + ")"
	if len(over) > 0 {
		row = "stack(spacing: 0.65em, " + floatBodyOf(ctx, env, node, over, "") + ", " + row + ")"
	}
	return "[#" + row + "]", true
}

// stackedCaptions writes a float of several figures or tables one below the other, each under a caption of its own, in LaTeX's
// order: as the figure's caption, the last one stood below its own table. own is what writes it, as in captionedRow. ok is false
// for any other float, also for one whose last caption stands below everything.
func stackedCaptions(ctx *core.Ctx, env core.Env, node *paperdoc.Node, parts []*paperdoc.Node, caption *paperdoc.Node, own func() string) (string, bool) {
	at := slices.Index(parts, caption)
	isCaption := func(part *paperdoc.Node) bool { return part.Type == "float_caption" }
	isContent := func(part *paperdoc.Node) bool {
		return !isCaption(part) && (holdsMoreThanText(part) || holdsText(part))
	}
	if at < 0 || !slices.ContainsFunc(parts[:at], isCaption) || !slices.ContainsFunc(parts[:at], isContent) || !slices.ContainsFunc(parts[at+1:], isContent) {
		return "", false
	}
	before := floatBodyOf(ctx, env, node, parts[:at], "")
	written := own()
	return "[#" + before + "\n#align(center)[" + written + "]\n#" + floatBodyOf(ctx, env, node, parts[at+1:], "") + "]", true
}

// cellWidths shares the float's width among its figures: the row stands in the middle of the float, cut midway between
// what LaTeX printed of one figure and of the next. No figure gets less than its widest picture.
func cellWidths(ctx *core.Ctx, cells []captionCell, width float64) []float64 {
	cuts := make([]float64, len(cells)+1)
	end := 0.0
	for index, cell := range cells {
		left, right := printedExtent(ctx, append([]*paperdoc.Node{cell.caption}, cell.parts...))
		cuts[index] = left
		if index > 0 {
			cuts[index] = (end + left) / 2
		}
		end = right
	}
	margin := max(0, float64((width-(end-cuts[0]))/2))
	cuts[0], cuts[len(cells)] = cuts[0]-margin, end+margin
	widths := make([]float64, len(cells))
	for index, cell := range cells {
		widths[index] = max(cell.widest, cuts[index+1]-cuts[index])
	}
	return widths
}

// printedInRow reports whether there are several cells, each with something of a recorded width, whose captions LaTeX
// printed beside one another.
func printedInRow(ctx *core.Ctx, cells []captionCell) bool {
	if len(cells) < 2 {
		return false
	}
	for index, cell := range cells {
		if cell.caption == nil || cell.widest <= 0 {
			return false
		}
		if index > 0 && !panels.PrintedBeside(ctx, ctx.Node(cells[index-1].caption.Children[0]), ctx.Node(cell.caption.Children[0])) {
			return false
		}
	}
	return true
}

// takeOver takes from the first cell the leading parts that LaTeX printed over the second figure too, and returns them.
func takeOver(ctx *core.Ctx, cells []captionCell) []*paperdoc.Node {
	first := &cells[0]
	start, _ := printedExtent(ctx, append([]*paperdoc.Node{cells[1].caption}, cells[1].parts...))
	count := 0
	for !first.above && count < len(first.parts) {
		left, right := printedExtent(ctx, first.parts[count:count+1])
		if left >= start || right <= start {
			break
		}
		count++
	}
	over := first.parts[:count]
	first.parts, first.widest = first.parts[count:], 0
	for _, part := range first.parts {
		widest, _, _ := floatImageStats(ctx, part, 1)
		first.widest = max(first.widest, widest)
	}
	return over
}

// printedExtent is from where to where across the page LaTeX printed the parts, by their characters and drawn pictures;
// zero for parts it printed nothing of.
func printedExtent(ctx *core.Ctx, parts []*paperdoc.Node) (float64, float64) {
	left, right := math.Inf(1), math.Inf(-1)
	var walk func(id string, depth int)
	walk = func(id string, depth int) {
		node := ctx.Doc.Nodes[id]
		if depth > 8 || node == nil {
			return
		}
		for _, glyph := range ctx.Page.Printed.Glyphs(id) {
			left, right = min(left, glyph.X), max(right, glyph.X)
		}
		for _, span := range node.Content {
			if span == nil || span.ID == nil {
				continue
			}
			if picture, ok := ctx.Page.Printed.Picture(*span.ID); ok {
				left, right = min(left, picture.Box[0]), max(right, picture.Box[2])
			}
		}
		for _, child := range node.Children {
			walk(child, depth+1)
		}
	}
	for _, part := range parts {
		walk(part.ID, 0)
	}
	if right < left {
		return 0, 0
	}
	return left, right
}

// captionCells groups a float's parts by its captions, which all stand after their figures or all before them; nil when
// they do not.
func captionCells(ctx *core.Ctx, parts []*paperdoc.Node) []captionCell {
	cells, cell := []captionCell{}, captionCell{}
	above := len(parts) > 0 && parts[0].Type == "float_caption"
	for _, part := range parts {
		isCaption := part.Type == "float_caption"
		if isCaption && len(part.Children) == 0 {
			return nil
		}
		if isCaption && above && cell.caption != nil {
			cells, cell = append(cells, cell), captionCell{}
		}
		if isCaption {
			cell.caption, cell.above = part, above
		} else {
			widest, _, _ := floatImageStats(ctx, part, 1)
			cell.parts, cell.widest = append(cell.parts, part), max(cell.widest, widest)
		}
		if isCaption && !above {
			cells, cell = append(cells, cell), captionCell{}
		}
	}
	if above {
		return append(cells, cell)
	}
	if len(cell.parts) > 0 {
		return nil // something after the last caption
	}
	return cells
}
