package typstfloats

import (
	"math"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/code"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

const (
	// sameEdgePt is how far apart, in points, the starts of two lines set flush left may be (a protruding quote).
	sameEdgePt = 2.0
	// sameBaselinePt is how far apart the baselines of one printed line may be (a script, a raised letter).
	sameBaselinePt = 5.0
	// shortLine is the share of the longest line below which a line is short.
	shortLine = 0.85
	// leastIndentPt is the smallest indentation of a line that is written.
	leastIndentPt = 3.0
)

// printedLine is the extent of one line of a paragraph as LaTeX printed it, in points.
type printedLine struct{ start, end float64 }

// flushText writes a paragraph of a float that LaTeX printed flush left (a program listing, a prompt) at the left, with
// the indentation of its lines where each is a line of the source: Typst centres what stands in a figure, line by line
// (papers4/1081 Fig. 5, papers6/1230 Fig. 5). ok is false for any other part.
func flushText(ctx *core.Ctx, env core.Env, node *paperdoc.Node) (string, bool) {
	if node.Type != "paragraph" || node.Align != nil || code.AlgorithmParagraph(env, node) {
		return "", false
	}
	texts, rules := splitTrailingRules(node.Content)
	if !textOnly(texts) {
		return "", false
	}
	printed := printedLines(ctx, node.ID)
	if !flushLeft(printed) {
		return "", false
	}
	lines := sourceLines(texts)
	if len(lines) != len(printed) {
		return "#align(left)[" + ctx.Render(node.ID, env) + "]", true
	}
	left := leftEdge(printed)
	written := make([]string, len(lines))
	for index, line := range lines {
		written[index] = strtext.ProtectStart(strtext.Strip(ctx.Renderer().Inline(ctx, line, node.ID, 0, env)))
		if indent := printed[index].start - left; indent >= leastIndentPt {
			written[index] = "#h(" + strtext.FormatPoints(indent) + ")" + written[index]
		}
	}
	if len(rules) > 0 {
		written = append(written, strtext.Strip(ctx.Renderer().Inline(ctx, rules, node.ID, 0, env)))
	}
	return "#align(left)[" + markup.JoinPresent(" ", ctx.AnchorPlacer().Anchors(node.ID), strings.Join(written, " \\\n")) + "]", true
}

// splitTrailingRules is a paragraph's spans and, apart, the rules that close it: the line over a caption.
func splitTrailingRules(spans []*paperdoc.Span) (texts, rules []*paperdoc.Span) {
	end := len(spans)
	for end > 0 && (spans[end-1].Type == "rule" || spans[end-1].Type == "text" && strtext.Strip(strtext.PtrText(spans[end-1].Text)) == "") {
		end--
	}
	for _, span := range spans[end:] {
		if span.Type == "rule" {
			rules = append(rules, span)
		}
	}
	return spans[:end], rules
}

func textOnly(spans []*paperdoc.Span) bool {
	return !slices.ContainsFunc(spans, func(span *paperdoc.Span) bool {
		return span.Grid != nil || span.Type == "image" || span.Type == "rule"
	})
}

// printedLines is the extent of each line a node printed, in reading order.
func printedLines(ctx *core.Ctx, id string) []printedLine {
	lines := []printedLine{}
	page, baseline := 0, math.Inf(-1)
	for _, glyph := range ctx.Page.Printed.Glyphs(id) {
		if glyph.Page != page || math.Abs(glyph.Y-baseline) > sameBaselinePt {
			lines = append(lines, printedLine{glyph.X, glyph.X})
			page, baseline = glyph.Page, glyph.Y
			continue
		}
		line := &lines[len(lines)-1]
		line.start, line.end = min(line.start, glyph.X), max(line.end, glyph.X)
	}
	return lines
}

func leftEdge(lines []printedLine) float64 {
	return slices.MinFunc(lines, func(one, other printedLine) int { return int(math.Copysign(1, one.start-other.start)) }).start
}

// flushLeft reports whether two short lines or more start at the left edge of the lines, where centred ones would not.
func flushLeft(lines []printedLine) bool {
	if len(lines) == 0 {
		return false
	}
	left, longest := leftEdge(lines), 0.0
	for _, line := range lines {
		longest = max(longest, line.end-left)
	}
	short := 0
	for _, line := range lines {
		if line.start-left <= sameEdgePt && line.end-left < shortLine*longest {
			short++
		}
	}
	return short >= 2
}

// sourceLines splits a paragraph at its line breaks, without the blank lines.
func sourceLines(spans []*paperdoc.Span) [][]*paperdoc.Span {
	lines, line := [][]*paperdoc.Span{}, []*paperdoc.Span{}
	flush := func() {
		if strtext.Strip(markup.Plain(&paperdoc.Node{Content: line})) != "" || slices.ContainsFunc(line, func(span *paperdoc.Span) bool { return span.Type == "math" }) {
			lines = append(lines, line)
		}
		line = []*paperdoc.Span{}
	}
	for _, span := range spans {
		if span.LineBreak {
			flush()
			continue
		}
		line = append(line, span)
	}
	flush()
	return lines
}
