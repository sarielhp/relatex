package code

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// ---- algorithm2e block nesting (case 20261216-algorithm-overflow) ----
//
// algorithm2e's vlined style draws a thin vertical bar beside each nested block and, unless noend,
// a short horizontal tick at its foot. The model records the bar as a rule ending the line that
// opens the block ("foreach ... do"), its height the strut of the block's first line and its depth
// the rest of the block (papers3/0565: height_sp 550500, depth_sp 20884271), and each tick as a
// short flat rule ending the block's last line (5pt, one per block closed there). Set inline, the
// bar made its line the block's height and the algorithm ran past the page (case
// 20261216-algorithm-overflow); set without its line's height, it hung from the end of the opening
// line and crossed the text below. Here each block is a Typst block of its own: indented, its left
// edge stroked at the bar's recorded width and ink, its tick at its foot.
//
// Which lines a bar covers is read from the print: the glyph owners give each line's highest
// baseline, and the bar reaches from the first line below its own down its recorded depth, so it
// covers the following lines whose baselines lie within that depth (papers3/0565's two algorithms
// agree with their ticks line for line; noend algorithms, papers3/0789 and papers5/1185, have only
// this). Without glyph owners the ticks close the blocks when there is one per bar; otherwise the
// lines stay flat and the bars are drawn inline.

// barRule: a drawn, non-fill rule thinner than it is tall, height and depth together (a block's bar; an
// else block's bar may stand all below its baseline, papers5/1185: height 0, depth 27.4pt).
func barRule(span *paperdoc.Span) bool {
	return markup.DrawnRule(span) && contrast.FillOfSpan(span) == "" && *span.HeightSP+*span.DepthSP > *span.WidthSP
}

// tickRule: a drawn, non-fill flat rule narrower than a frame rule (a block's end tick).
func tickRule(span *paperdoc.Span) bool {
	return flatRule(span) && contrast.FillOfSpan(span) == "" && *span.WidthSP < frameRuleMinWidthSP
}

// NestingMark reports a bar or end tick that ends its line: only blanks, breaks, other bars or
// ticks and frame rules after it. The nested rendering draws it; the line prints nothing for it.
func NestingMark(spans []*paperdoc.Span, index int) bool {
	if !barRule(spans[index]) && !tickRule(spans[index]) {
		return false
	}
	for _, after := range spans[index+1:] {
		if barRule(after) || flatRule(after) || after.Type == "text" && (after.LineBreak || strtext.Strip(strtext.PtrText(after.Text)) == "") {
			continue
		}
		return false
	}
	return true
}

// lineMarks: the bars and ticks that end the paragraph's line, in order.
func lineMarks(node *paperdoc.Node) (bars, ticks []*paperdoc.Span) {
	for index, span := range node.Content {
		if !NestingMark(node.Content, index) {
			continue
		}
		if barRule(span) {
			bars = append(bars, span)
		} else {
			ticks = append(ticks, span)
		}
	}
	return bars, ticks
}

// algoBlock is one nested block: the bar that opens it, the tick at its foot (nil when none) and
// its first and last lines, as indexes into the float's segments.
type algoBlock struct {
	bar, tick *paperdoc.Span
	from, to  int
}

// nestLine is a body line of the float: its segment index, its bars and ticks, and where LaTeX
// printed it (page and highest baseline; ok false when the print does not say).
type nestLine struct {
	segment     int
	bars, ticks []*paperdoc.Span
	page        int
	top         float64
	ok          bool
}

// lineTop: the line's first print page and its baseline there: its own glyphs' highest (its
// words and punctuation stand on the line's baseline), else, for a line of only math, the highest
// of its formulas' dominant baselines (a raised script is not the formula's baseline).
func lineTop(ctx *core.Ctx, node *paperdoc.Node) (int, float64, bool) {
	if page, top, ok := ctx.Page.Printed.Top(node.ID); ok {
		return page, top, true
	}
	found, page, top := false, 0, 0.0
	for _, span := range node.Content {
		if span.Node == nil {
			continue
		}
		if at, baseline, ok := ctx.Page.Printed.Baseline(*span.Node); ok && (!found || at == page && baseline < top) {
			found, page, top = true, at, baseline
		}
	}
	return page, top, found
}

func algorithmLines(ctx *core.Ctx, segments []Segment) []nestLine {
	lines := []nestLine{}
	for index, segment := range segments {
		if segment.Part == nil || segment.Caption || segment.Part.Type != "paragraph" {
			continue
		}
		bars, ticks := lineMarks(segment.Part)
		page, top, ok := lineTop(ctx, segment.Part)
		lines = append(lines, nestLine{segment: index, bars: bars, ticks: ticks, page: page, top: top, ok: ok})
	}
	return lines
}

// AlgorithmBlocks are the float's nested blocks in the order their bars open them, nil when it has
// no bar or the nesting cannot be read (see above). Where the float records end ticks, the print's
// blocks must take every tick (a block may have none: an if block an else follows, a Function
// block, papers4/1086), or the ticks decide.
func AlgorithmBlocks(ctx *core.Ctx, segments []Segment) []algoBlock {
	lines := algorithmLines(ctx, segments)
	bars, ticks, placed := 0, 0, true
	for _, line := range lines {
		bars += len(line.bars)
		ticks += len(line.ticks)
		placed = placed && line.ok && line.page == lines[0].page
	}
	if bars == 0 {
		return nil
	}
	if placed {
		if blocks := blocksByPrint(lines); blocks != nil && ticksTaken(blocks) == ticks {
			return blocks
		}
	}
	if ticks == bars {
		return blocksByTicks(lines)
	}
	return nil
}

// ticksTaken: how many of the float's ticks the blocks took.
func ticksTaken(blocks []algoBlock) int {
	taken := 0
	for _, block := range blocks {
		if block.tick != nil {
			taken++
		}
	}
	return taken
}

// blocksByPrint: each bar covers the lines after its own down to its recorded depth below the
// first of them: a line is covered while its baseline lies nearer the bar's foot than half its
// distance from the line before (a line's measured baseline can stand a script's height high),
// and no line past its enclosing block. The ticks of the line a block ends on go to the blocks
// ending there, innermost first. nil where a bar ends the float or covers nothing inside its
// enclosing block (the lines then stay as they are).
func blocksByPrint(lines []nestLine) []algoBlock {
	blocks := []algoBlock{}
	open := []int{}
	for index, line := range lines {
		for len(open) > 0 && blocks[open[len(open)-1]].to < line.segment {
			open = open[:len(open)-1]
		}
		if len(line.bars) > 0 && index+1 >= len(lines) {
			return nil
		}
		for _, bar := range line.bars {
			last := coveredLast(lines, index+1, lines[index+1].top+geometry.SPToBP(float64(*bar.DepthSP)))
			from, to := lines[index+1].segment, lines[last].segment
			if len(open) > 0 {
				to = min(to, blocks[open[len(open)-1]].to)
			}
			if to < from {
				return nil
			}
			blocks = append(blocks, algoBlock{bar: bar, from: from, to: to})
			open = append(open, len(blocks)-1)
		}
	}
	assignTicks(lines, blocks)
	return blocks
}

// coveredLast: the last line a bar reaching down to foot covers, from the line first on.
func coveredLast(lines []nestLine, first int, foot float64) int {
	last := first
	for last+1 < len(lines) {
		next := lines[last+1]
		if next.top-foot > (next.top-lines[last].top)/2 {
			break
		}
		last++
	}
	return last
}

// assignTicks gives each line's ticks to the blocks that end on it, innermost (last opened) first.
func assignTicks(lines []nestLine, blocks []algoBlock) {
	for _, line := range lines {
		ticks := line.ticks
		for index := len(blocks) - 1; index >= 0 && len(ticks) > 0; index-- {
			if blocks[index].to == line.segment && blocks[index].tick == nil {
				blocks[index].tick = ticks[0]
				ticks = ticks[1:]
			}
		}
	}
}

// blocksByTicks: a bar opens a block on the next line and each tick closes the innermost open
// block on its line; nil when a tick closes no block or a block stays open.
func blocksByTicks(lines []nestLine) []algoBlock {
	blocks := []algoBlock{}
	open := []int{}
	for index, line := range lines {
		for _, tick := range line.ticks {
			if len(open) == 0 {
				return nil
			}
			top := open[len(open)-1]
			blocks[top].to, blocks[top].tick = line.segment, tick
			open = open[:len(open)-1]
		}
		for _, bar := range line.bars {
			if index+1 >= len(lines) {
				return nil
			}
			blocks = append(blocks, algoBlock{bar: bar, from: lines[index+1].segment, to: -1})
			open = append(open, len(blocks)-1)
		}
	}
	if len(open) > 0 {
		return nil
	}
	return blocks
}

// ruleInk: a rule's recorded ink as a Typst paint, black when none.
func ruleInk(span *paperdoc.Span) string {
	if ink := markup.SpanInk(strtext.PtrText(span.Color)); ink != "" {
		return "rgb(" + strtext.TypstString(ink) + ")"
	}
	return "black"
}

// nestedBlock: a block's lines in a Typst block indented one level (1em, the indent of
// AlgorithmText's levels) whose left edge is the bar at its recorded width and ink, spaced from the
// lines around it as they are from each other (par.spacing), with its tick, where recorded, at its
// foot from the bar.
func nestedBlock(block algoBlock, body string) string {
	if block.tick != nil {
		thickness := strtext.FormatPoints(float64(*block.tick.HeightSP+*block.tick.DepthSP) / 65536.0)
		length := strtext.FormatPoints(float64(*block.tick.WidthSP) / 65536.0)
		body += "#place(bottom + left, dx: -1em, line(length: " + length + ", stroke: " + thickness + " + " + ruleInk(block.tick) + "))"
	}
	stroke := strtext.FormatPoints(float64(*block.bar.WidthSP)/65536.0) + " + " + ruleInk(block.bar)
	return "#context block(above: par.spacing, below: par.spacing, stroke: (left: " + stroke + "), inset: (left: 1em))[" + body + "]"
}

// nestedLines joins the rendered segment outputs (outputs[i] for segments[i], "" for none) with
// the blocks around their lines.
func nestedLines(outputs []string, blocks []algoBlock) string {
	type level struct {
		block algoBlock
		lines []string
	}
	stack := []level{{}}
	closeLevel := func() {
		done := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if len(done.lines) > 0 {
			stack[len(stack)-1].lines = append(stack[len(stack)-1].lines, nestedBlock(done.block, blockBody(done.lines)))
		}
	}
	for index, output := range outputs {
		for _, block := range blocks {
			if block.from == index {
				stack = append(stack, level{block: block})
			}
		}
		if output != "" {
			stack[len(stack)-1].lines = append(stack[len(stack)-1].lines, output)
		}
		for len(stack) > 1 && stack[len(stack)-1].block.to == index {
			closeLevel()
		}
	}
	for len(stack) > 1 {
		closeLevel()
	}
	return joinLines(stack[0].lines)
}

// blockBody: a nested block's lines opening with a paragraph break: a block holding only inline
// content sets no paragraph in Typst 0.15, and its lines would be no paragraph's, unlike every
// other algorithm line (an explicit #par would drop a table set in a line, papers4/1086).
func blockBody(lines []string) string {
	return "#parbreak()" + joinLines(lines)
}

// blockLine reports a joined piece that is a block of its own (a frame #line or a nested block):
// a forced break beside it would leave a blank line.
func blockLine(line string) bool {
	return strings.HasPrefix(line, "#line(") || strings.HasPrefix(line, "#context block(")
}

// blockDepths: per segment, the blocks around it.
func blockDepths(count int, blocks []algoBlock) []int {
	depths := make([]int, count)
	for _, block := range blocks {
		for index := block.from; index <= block.to && index < count; index++ {
			depths[index]++
		}
	}
	return depths
}

// LineMark reports a nesting mark (NestingMark) of the paragraph ownerID's own spans: a table cell
// or a note inside the line keeps its rules.
func LineMark(ctx *core.Ctx, ownerID string, spans []*paperdoc.Span, index int) bool {
	owner := ctx.Doc.Nodes[ownerID]
	return owner != nil && owner.Type == "paragraph" && slices.Contains(owner.Content, spans[index]) && NestingMark(spans, index)
}
