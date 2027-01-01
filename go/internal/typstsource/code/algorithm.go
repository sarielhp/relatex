package code

import (
	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"slices"
	"strconv"
	"strings"
)

// ---- algorithm float frames (typst-audit3 defect 4) ----
//
// A ruled algorithm float's frame is recorded in the model as flat rule spans, in the order
// LaTeX drew them: a rule alone in the paragraph before the caption, a rule at the caption's
// end (or opening the body), and a rule at the last line's end -- papers4/0995 records
// 16515072sp wide rules of 52429sp over the caption and 26214sp under it and at the end;
// papers2/0260 the same with 52429sp under it too. The frame's width is the widest such rule
// (a short rule inside a line, 0260's 5pt dash, is no frame), and no style is guessed from
// the source: a float with no recorded frame rule keeps the plain rendering, and a float
// holding more than one caption keeps it too (papers3/0789's two-algorithm float).

// frameRuleMinWidthSP: a frame rule spans its column, never a few points.
const frameRuleMinWidthSP = 2 * 72 * 65536

// flatRule: a drawn rule wider than its thickness (an opener bar is tall, not flat). The colour behind the text of a box is no rule:
// as a line it covered the box's title (slides/0027).
func flatRule(span *paperdoc.Span) bool {
	return markup.DrawnRule(span) && *span.WidthSP > *span.HeightSP+*span.DepthSP && contrast.FillOfSpan(span) == ""
}

// significantSpan: a span that carries a line (not a rule, not blank text).
func significantSpan(span *paperdoc.Span) bool {
	return span.Type != "rule" && (span.Type != "text" || strtext.Strip(strtext.PtrText(span.Text)) != "")
}

// frameSpans: a paragraph's flat rules before its first and after its last significant span.
// sole reports a paragraph with no significant span at all: its flat rules are all its own.
func frameSpans(spans []*paperdoc.Span) (leading, trailing []*paperdoc.Span, sole bool) {
	first, last := -1, -1
	for index, span := range spans {
		if significantSpan(span) {
			if first < 0 {
				first = index
			}
			last = index
		}
	}
	if first < 0 {
		return nil, nil, true
	}
	for _, span := range spans[:first] {
		if flatRule(span) {
			leading = append(leading, span)
		}
	}
	for _, span := range spans[last+1:] {
		if flatRule(span) {
			trailing = append(trailing, span)
		}
	}
	return leading, trailing, false
}

// frameWidthOf: the frame width among candidate flat rules, 0 when none spans a column.
func frameWidthOf(spans []*paperdoc.Span) int64 {
	width := int64(0)
	for _, span := range spans {
		if *span.WidthSP > width {
			width = *span.WidthSP
		}
	}
	if width < frameRuleMinWidthSP {
		return 0
	}
	return width
}

func flatSpans(spans []*paperdoc.Span) []*paperdoc.Span {
	flats := []*paperdoc.Span{}
	for _, span := range spans {
		if flatRule(span) {
			flats = append(flats, span)
		}
	}
	return flats
}

// algoRuleLine: a recorded frame rule as Typst draws it: full width, its recorded thickness
// (and ink, where the model records one). The recorded width is the column's, so the line
// takes the Typst block's width (100%) at that thickness.
func algoRuleLine(span *paperdoc.Span) string {
	thickness := strtext.FormatPoints(float64(*span.HeightSP+*span.DepthSP) / 65536.0)
	stroke := thickness
	if ink := markup.SpanInk(strtext.PtrText(span.Color)); ink != "" {
		stroke = "(thickness: " + thickness + ", paint: rgb(" + strconv.Quote(ink) + "))"
	}
	return "#line(length: 100%, stroke: " + stroke + ")"
}

// frameLinesAround: the #line texts for a paragraph's leading and trailing frame rules
// (its below-caption and closing rules), "" each where it opens or closes with none at
// the frame width.
func frameLinesAround(spans []*paperdoc.Span) (string, string) {
	leading, trailing, sole := frameSpans(spans)
	if sole {
		return "", ""
	}
	width := frameWidthOf(append(leading, trailing...))
	if width == 0 {
		return "", ""
	}
	join := func(rules []*paperdoc.Span) string {
		lines := []string{}
		for _, span := range rules {
			if *span.WidthSP == width {
				lines = append(lines, algoRuleLine(span))
			}
		}
		return joinLines(lines)
	}
	return join(leading), join(trailing)
}

// FrameAroundText is a paragraph's text with its leading and trailing frame rules over and
// under it, outside any float or table. An unnumbered algorithm body is no algorithm
// paragraph (its lines are not rebuilt), but the rules it opens and closes with are
// still recorded (papers6/0302's [H] bodies).
func FrameAroundText(env core.Env, spans []*paperdoc.Span, text string) string {
	if text == "" || env.AlgorithmFloat > 0 || env.FloatDepth > 0 || env.TableDepth > 0 {
		return text
	}
	pre, post := frameLinesAround(spans)
	if pre != "" {
		text = pre + "\n" + text
	}
	if post != "" {
		text += "\n" + post
	}
	return text
}

// WithoutFrame is the spans without the frame rules FrameAroundText draws as lines and the bars that stand with them:
// set in the line too, the bar and the rule of a journal's manuscript box pushed the last word of its line out of the
// page (papers/0015).
func WithoutFrame(env core.Env, spans []*paperdoc.Span) []*paperdoc.Span {
	if env.AlgorithmFloat > 0 || env.FloatDepth > 0 || env.TableDepth > 0 {
		return spans
	}
	leading, trailing, _ := frameSpans(spans)
	width := frameWidthOf(append(slices.Clone(leading), trailing...))
	if width == 0 {
		return spans
	}
	atWidth := func(span *paperdoc.Span) bool { return *span.WidthSP == width }
	drawnBefore, drawnAfter := slices.ContainsFunc(leading, atWidth), slices.ContainsFunc(trailing, atWidth)
	last := len(spans) - 1
	for !significantSpan(spans[last]) {
		last--
	}
	kept := []*paperdoc.Span{}
	before := true
	for index, span := range spans {
		before = before && !significantSpan(span)
		if before && drawnBefore && span.LineBreak {
			continue // the end of the rule's own line (papers6/0302)
		}
		drawn := before && drawnBefore || index > last && drawnAfter
		if !drawn || !markup.DrawnRule(span) || flatRule(span) && !atWidth(span) {
			kept = append(kept, span)
		}
	}
	return kept
}

// SoleFrameRules is a paragraph holding only frame rules, outside any float or table, as its
// lines (the top rule of a ruled [H] algorithm, papers6/0302; "" elsewhere).
func SoleFrameRules(env core.Env, node *paperdoc.Node) string {
	if env.AlgorithmFloat > 0 || env.FloatDepth > 0 || env.TableDepth > 0 {
		return ""
	}
	if _, _, sole := frameSpans(node.Content); !sole {
		return ""
	}
	flats := flatSpans(node.Content)
	width := frameWidthOf(flats)
	if width == 0 {
		return ""
	}
	lines := []string{}
	for _, span := range flats {
		if *span.WidthSP == width {
			lines = append(lines, algoRuleLine(span))
		}
	}
	return joinLines(lines)
}

// Segment is one piece of an algorithm float in the model's order: a frame rule to draw,
// a body part to render, or the caption (rendered in place only when it stands between rules).
type Segment struct {
	Rule    *paperdoc.Span
	Holder  string // the paragraph that is nothing but this rule: a link to the algorithm may lead to it
	Part    *paperdoc.Node
	Caption bool
}

// algorithmFrameWidth: the widest frame candidate among the parts (0 when none spans a
// column). A sole-rule paragraph's rules are its candidates, as are a paragraph's leading
// and trailing flat rules.
func algorithmFrameWidth(ctx *core.Ctx, parts []*paperdoc.Node, caption *paperdoc.Node) int64 {
	width := int64(0)
	consider := func(spans []*paperdoc.Span) {
		leading, trailing, sole := frameSpans(spans)
		candidates := append(append([]*paperdoc.Span{}, leading...), trailing...)
		if sole {
			candidates = append(candidates, flatSpans(spans)...)
		}
		if found := frameWidthOf(candidates); found > width {
			width = found
		}
	}
	for _, part := range parts {
		if part.ID == caption.ID {
			for _, id := range caption.Children {
				if child := ctx.Node(id); child.Type == "paragraph" {
					consider(child.Content)
				}
			}
		} else if part.Type == "paragraph" {
			consider(part.Content)
		}
	}
	return width
}

func ruleSegmentsAt(spans []*paperdoc.Span, width int64) []Segment {
	segments := []Segment{}
	for _, span := range spans {
		if *span.WidthSP == width {
			segments = append(segments, Segment{Rule: span})
		}
	}
	return segments
}

// captionSegments: the caption's segments: frame rules its paragraphs open with before it
// (the first only), the caption itself, then the rules they close with, in order.
func captionSegments(ctx *core.Ctx, caption *paperdoc.Node, width int64) []Segment {
	segments := []Segment{}
	for _, id := range caption.Children {
		child := ctx.Node(id)
		if child.Type != "paragraph" {
			continue
		}
		leading, trailing, sole := frameSpans(child.Content)
		if sole {
			leading = flatSpans(child.Content)
		}
		if len(segments) == 0 {
			segments = append(segments, ruleSegmentsAt(leading, width)...)
			segments = append(segments, Segment{Caption: true})
		} else {
			segments = append(segments, ruleSegmentsAt(leading, width)...)
		}
		segments = append(segments, ruleSegmentsAt(trailing, width)...)
	}
	if len(segments) == 0 {
		segments = append(segments, Segment{Caption: true})
	}
	return segments
}

// paragraphSegments: one body paragraph's segments: its leading frame rules, the paragraph
// itself, its closing frame rules; a sole-rule paragraph is only its rules.
func paragraphSegments(part *paperdoc.Node, width int64) []Segment {
	leading, trailing, sole := frameSpans(part.Content)
	if sole {
		segments := ruleSegmentsAt(flatSpans(part.Content), width)
		if len(segments) > 0 {
			segments[0].Holder = part.ID
		}
		return segments
	}
	segments := ruleSegmentsAt(leading, width)
	segments = append(segments, Segment{Part: part})
	return append(segments, ruleSegmentsAt(trailing, width)...)
}

// AlgorithmSegments returns the float's parts as ordered segments with its frame rules among them,
// or nil when the model records no frame (or the float holds more than one caption).
func AlgorithmSegments(ctx *core.Ctx, parts []*paperdoc.Node, caption *paperdoc.Node) []Segment {
	captions := 0
	for _, part := range parts {
		if part.Type == "float_caption" {
			captions++
		}
	}
	if captions != 1 {
		return nil
	}
	width := algorithmFrameWidth(ctx, parts, caption)
	if width == 0 {
		return nil
	}
	segments := []Segment{}
	for _, part := range parts {
		switch {
		case part.ID == caption.ID:
			segments = append(segments, captionSegments(ctx, caption, width)...)
		case part.Type != "paragraph":
			segments = append(segments, Segment{Part: part})
		default:
			segments = append(segments, paragraphSegments(part, width)...)
		}
	}
	for _, segment := range segments {
		if segment.Rule != nil {
			return segments
		}
	}
	return nil
}

// AlgorithmFloatBody is an Algorithm float's body as its lines: each child a line, joined by
// forced breaks, a nested line indented by its opening blanks.
func AlgorithmFloatBody(ctx *core.Ctx, env core.Env, parts []*paperdoc.Node, skipID string) string {
	segments := make([]Segment, 0, len(parts))
	for _, part := range parts {
		segments = append(segments, Segment{Part: part, Caption: part.ID == skipID})
	}
	return AlgorithmSegmentsBody(ctx, env, segments, false, nil)
}

// AlgorithmSegmentsBody is the segments as the float's left-aligned body, each piece a line:
// a frame rule as its line, a body part as its rendered lines, the caption in place only
// when captionInBody (fullCaption then renders it whole, head included).
func AlgorithmSegmentsBody(ctx *core.Ctx, env core.Env, segments []Segment, captionInBody bool, fullCaption func() string) string {
	env.FloatDepth++
	env.AlgorithmFloat++
	env.ColorText = true
	blocks := algorithmBlocks(ctx, segments)
	env.AlgorithmNesting = blocks != nil
	env.AlgorithmFrame = slices.ContainsFunc(segments, func(segment Segment) bool { return segment.Rule != nil })
	depths := blockDepths(len(segments), blocks)
	body := ctx.ScopeNester().Nested(func() string {
		outputs := make([]string, len(segments))
		for index, segment := range segments {
			outputs[index] = algorithmSegmentLine(ctx, env, segment, depths[index], captionInBody, fullCaption)
		}
		return nestedLines(outputs, blocks)
	})
	if body == "" {
		return "[]"
	}
	// The lines of an algorithm have no room between them where paragraphs have some.
	if leading := ctx.Page.Leading(); leading > 0 && ctx.Page.ParSkip != nil && *ctx.Page.ParSkip > 0 {
		body = "#set par(spacing: " + strtext.FormatPoints(leading) + ")\n" + body
	}
	return "align(left)[" + body + "]"
}

// algorithmSegmentLine: one segment as its line(s): a frame rule as its line, the caption
// in place only when captionInBody, a body part as its rendered lines (a nested line
// indented by its opening blanks); "" where a segment writes nothing.
func algorithmSegmentLine(ctx *core.Ctx, env core.Env, segment Segment, blockDepth int, captionInBody bool, fullCaption func() string) string {
	if segment.Rule != nil && segment.Holder != "" {
		return markup.JoinPresent(" ", ctx.AnchorPlacer().Anchors(segment.Holder), algoRuleLine(segment.Rule))
	}
	if segment.Rule != nil {
		return algoRuleLine(segment.Rule)
	}
	if segment.Caption {
		if captionInBody && fullCaption != nil {
			return fullCaption()
		}
		return ""
	}
	part := segment.Part
	output := ctx.Render(part.ID, env)
	if output == "" {
		return ""
	}
	// The blocks around the line (blockDepth) indent it already; its opening blanks indent it
	// further only beyond them (\Indp, a noline sub-block).
	if part.Type == "paragraph" && !PlacedLine(env, part) {
		if depth := leadingIndent(part) - blockDepth; depth > 0 {
			output = strings.Repeat("#h(1em) ", depth) + output
		}
	}
	return output
}

// AlgorithmCaptionAbove reports whether the caption precedes the first line with text among the float's children
// (the ruled and boxed algorithm styles print it above the lines; the plain style below them).
func AlgorithmCaptionAbove(parts []*paperdoc.Node, captionID string) bool {
	for _, part := range parts {
		switch {
		case part.ID == captionID:
			return true
		case part.Type == "paragraph" && slices.ContainsFunc(part.Content, func(span *paperdoc.Span) bool {
			return span.Type != "rule" && (span.Type != "text" || strtext.Strip(strtext.PtrText(span.Text)) != "")
		}):
			return false
		}
	}
	return false
}

// joinLines: lines as forced line breaks, except beside a frame rule: a #line is its own
// block, and a break next to it would leave a blank line between the rule and its text.
func joinLines(lines []string) string {
	var out strings.Builder
	for index, line := range lines {
		if index > 0 {
			if blockLine(line) || blockLine(lines[index-1]) {
				out.WriteString("\n")
			} else {
				out.WriteString(" \\\n")
			}
		}
		out.WriteString(line)
	}
	return out.String()
}
