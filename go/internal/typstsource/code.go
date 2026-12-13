package typstsource

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// code is a listing (decision 120): a raw block of its lines' printed text, one per line, after
// the anchors of labels on its lines. A line holding anything but text (escaped math, a link) is
// not raw text: the listing is then written as its lines in one block, a forced break between
// them, so no line is lost to a blank-line paragraph break (slides/0013) and no styled span is
// flattened away.
func (e *exporter) code(node *paperdoc.Node) string {
	for _, id := range node.Children {
		if e.node(id).Type != "paragraph" {
			return e.children(node)
		}
	}
	anchors := []string{}
	for _, id := range node.Children {
		if anchor := e.anchors(e.node(id)); anchor != "" {
			anchors = append(anchors, anchor)
		}
	}
	lines, plain := []string{}, true
	for _, id := range node.Children {
		line := e.node(id)
		var text strings.Builder
		for _, span := range line.Content {
			switch span.Type {
			case "text":
				text.WriteString(ptrText(span.Text))
			case "rule":
			default:
				plain = false
			}
			if !plain {
				break
			}
		}
		if !plain {
			break
		}
		// Code characters print exactly as the model records them: no folding of the
		// glyph a code font prints (a hyphen as U+2212, a quote as ’) back to an
		// assumed ASCII character — the model is what LaTeX printed.
		lines = append(lines, strings.TrimRight(text.String(), " "))
	}
	if plain {
		return joinPresent(" ", strings.Join(anchors, " "), "#raw(block: true, "+typstString(strings.Join(lines, "\n"))+")")
	}
	lines = lines[:0]
	for _, id := range node.Children {
		lines = append(lines, e.codeLine(e.node(id)))
	}
	return joinPresent(" ", strings.Join(anchors, " "), strings.Join(lines, " \\\n"))
}

// codeLine: a listing line holding more than text (a formula in it) as its spans: a text
// span as a raw string of exactly the characters the model records (a straight ' stays
// straight, a '*' stays '*', a U+2212 stays U+2212 — markup would smart-quote and
// re-glyph them), a formula as its formula.
func (e *exporter) codeLine(line *paperdoc.Node) string {
	var builder strings.Builder
	for _, span := range line.Content {
		switch span.Type {
		case "text":
			if span.LineBreak {
				builder.WriteString(` \`)
			} else if text := spokenText(span); text != "" {
				builder.WriteString("#raw(" + typstString(text) + ")")
			}
		case "rule":
		case "math":
			builder.WriteString(e.linkedFormula(span, e.mathRun(span)))
		case "symbol":
			if span.Image != nil {
				builder.WriteString(e.image(span.Image))
			} else if text := ptrText(span.Text); text != "" {
				builder.WriteString("#raw(" + typstString(text) + ")")
			}
		default:
			builder.WriteString(e.inlineRun(span, line.ID).text)
		}
	}
	return strings.TrimRight(builder.String(), " ")
}

// ---- algorithms (defect 6) ----
//
// An algorithm's lines collapse when they are written as running text: the collector keeps one
// paragraph for a whole algorithm2e body (papers3/0776's Algorithm 2), its lines separated only
// by line-break spans, the printed numbers (" 4:") as text and a thin vertical rule before the
// first line of each nested block. Rebuilt from the model, one printed line stays one line: the
// number as printed, the keywords in their spans' own styling, and the nesting the rules cover.
// In a float (papers5/1185) each line is its own paragraph instead; those are joined by forced
// breaks, indented by the blank spans a line opens with.

var (
	algoNumber = regexp.MustCompile(`\A\s*\d+[.:]`)
	algoHead   = regexp.MustCompile(`\A\s*(Input|Output|Require|Ensure):`)
	// algoLead: a line's own opening (its number or head), which a keyword after it does not split off.
	algoLead = regexp.MustCompile(`\A\s*(\d+[.:]|Input:|Output:|Require:|Ensure:|Init)\s*\z`)
)

// algorithmParagraph: a paragraph that is an algorithm body set as running text: at least two
// lines open with a printed number, and a block rule, an Input:/Output: head or enough numbered
// lines say it is no enumerated prose.
func (e *exporter) algorithmParagraph(node *paperdoc.Node) bool {
	if e.algorithmFloat > 0 && len(splitAlgorithmLines(node.Content)) > 1 {
		return true
	}
	numbered, heads, openers := 0, 0, 0
	for _, span := range node.Content {
		if span.Type == "text" {
			if algoNumber.MatchString(ptrText(span.Text)) {
				numbered++
			}
			if algoHead.MatchString(ptrText(span.Text)) {
				heads++
			}
		}
		if openerRule(span) {
			openers++
		}
	}
	return numbered >= 2 && (openers > 0 || heads > 0 || numbered >= 4)
}

// openerRule: a thin tall rule -- the vertical bar algorithm2e draws beside a nested block
// (a frame rule is wide and flat, drawnRule's other kind).
func openerRule(span *paperdoc.Span) bool {
	return span.Type == "rule" && span.WidthSP != nil && span.HeightSP != nil && *span.HeightSP > *span.WidthSP
}

func ruleExtent(span *paperdoc.Span) int64 {
	total := int64(0)
	if span.HeightSP != nil {
		total += *span.HeightSP
	}
	if span.DepthSP != nil {
		total += *span.DepthSP
	}
	return total
}

type algoLine struct {
	spans   []*paperdoc.Span
	openers []*paperdoc.Span
}

// splitAlgorithmLines: the paragraph's spans as lines. A line break ends a line; an opener rule
// is carried by the line it precedes; a numbered span (" 4:") or an Input:/Output: head opens a
// line of its own. Blank-only segments (the space a break leaves behind) are dropped.
func splitAlgorithmLines(spans []*paperdoc.Span) []algoLine {
	lines := []algoLine{}
	current := algoLine{}
	pending := []*paperdoc.Span{}
	flush := func() {
		if len(current.spans) > 0 {
			lines = append(lines, current)
		}
		current = algoLine{openers: pending}
		pending = nil
	}
	content := func() bool {
		return slices.ContainsFunc(current.spans, func(span *paperdoc.Span) bool {
			return span.Type != "text" || strip(ptrText(span.Text)) != ""
		})
	}
	for index, span := range spans {
		switch {
		case span.Type == "text" && span.LineBreak:
			flush()
		case openerRule(span):
			pending = append(pending, span)
		case span.Type == "rule":
			// A flat rule (the frame) draws nothing between lines.
		case span.Type == "text" && (algoNumber.MatchString(ptrText(span.Text)) || opensHeadLine(spans, index, current.spans)):
			if content() {
				flush()
			} else {
				// The blanks after a break separate nothing: the pending bars belong to the
				// line this span opens, not to the one a later flush would seed with them.
				current.openers = append(current.openers, pending...)
				pending = nil
				current.spans = current.spans[:0]
			}
			trimmed := strings.TrimLeft(ptrText(span.Text), " \t")
			if trimmed != ptrText(span.Text) {
				span = withText(span, trimmed)
			}
			current.spans = append(current.spans, span)
		default:
			current.spans = append(current.spans, span)
		}
	}
	if len(current.spans) > 0 {
		lines = append(lines, current)
	}
	return slices.DeleteFunc(lines, func(line algoLine) bool {
		return !slices.ContainsFunc(line.spans, func(span *paperdoc.Span) bool {
			return span.Type != "text" || strip(ptrText(span.Text)) != ""
		})
	})
}

// algoKeywords open a line when a statement ends before them (a model that records no break there:
// papers3/0789's algorithms keep their lines in one paragraph).
var algoKeywords = []string{"while", "for", "foreach", "if", "def", "return", "repeat", "until", "function", "procedure"}

// opensHeadLine: the span starts a line of its own without a number: an Input:/Output:/Require:/
// Ensure: head, an "Init" head whose colon follows in the next span, or a block keyword after a
// finished statement (a previous text ending in ; . or :).
func opensHeadLine(spans []*paperdoc.Span, index int, current []*paperdoc.Span) bool {
	span := spans[index]
	text := strings.TrimSpace(ptrText(span.Text))
	if algoHead.MatchString(ptrText(span.Text)) {
		return true
	}
	if text == "Init" && index+1 < len(spans) && spans[index+1].Type == "text" && strings.HasPrefix(ptrText(spans[index+1].Text), ":") {
		return true
	}
	if !slices.Contains(algoKeywords, text) {
		return false
	}
	for _, before := range slices.Backward(current) {
		previous := strings.TrimSpace(ptrText(before.Text))
		if before.Type != "text" || previous == "" {
			continue
		}
		return !algoLead.MatchString(previous) && strings.ContainsAny(previous[len(previous)-1:], ";.:")
	}
	return false
}

// algoDepths: how deep each line sits. An opener rule's height and depth are the bar's extent
// beside its block: in units of the shortest bar (one line), floor(extent/unit) lines it covers
// from its own line on. A line's depth is the bars covering it.
func algoDepths(lines []algoLine) []int {
	depths := make([]int, len(lines))
	unit := int64(0)
	for _, line := range lines {
		for _, rule := range line.openers {
			if extent := ruleExtent(rule); unit == 0 || extent < unit {
				unit = extent
			}
		}
	}
	if unit <= 0 {
		return depths
	}
	type cover struct{ from, to int }
	covers := []cover{}
	for index, line := range lines {
		for _, rule := range line.openers {
			covered := max(1, int(ruleExtent(rule)/unit))
			covers = append(covers, cover{index, index + covered})
		}
	}
	for index := range depths {
		for _, covered := range covers {
			if index >= covered.from && index < covered.to {
				depths[index]++
			}
		}
	}
	return depths
}

// algorithmText: the paragraph rebuilt line by line: printed numbers kept as text, one line per
// algorithm line, a level's indent of horizontal space before a nested line. A flat frame rule
// the paragraph opens or closes with (a ruled [H] body, papers6/0302) is drawn as a full-width
// line of its recorded thickness, unless an algorithm float's segments already drew it.
func (e *exporter) algorithmText(node *paperdoc.Node) string {
	lines := splitAlgorithmLines(node.Content)
	depths := algoDepths(lines)
	previous := e.colorText
	e.colorText = true
	defer func() { e.colorText = previous }()
	parts := []string{}
	for index, line := range lines {
		text := strip(e.inline(line.spans, node.ID, 0))
		if text == "" {
			continue
		}
		if depths[index] > 0 {
			text = strings.Repeat("#h(1em) ", depths[index]) + text
		}
		parts = append(parts, text)
	}
	if e.algorithmFloat == 0 {
		pre, post := frameLinesAround(node.Content)
		if pre != "" {
			parts = append([]string{pre}, parts...)
		}
		if post != "" {
			parts = append(parts, post)
		}
	}
	return joinLines(parts)
}

// leadingIndent: the blank spans a paragraph opens with, the model count of its indent (an
// algorithm float's nested lines, papers5/1185).
func leadingIndent(node *paperdoc.Node) int {
	depth := 0
	for _, span := range node.Content {
		if span.Type != "text" || strip(ptrText(span.Text)) != "" {
			break
		}
		depth++
	}
	if depth > 4 {
		return 4
	}
	return depth
}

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

// flatRule: a drawn rule wider than its thickness (an opener bar is tall, not flat).
func flatRule(span *paperdoc.Span) bool {
	return drawnRule(span) && *span.WidthSP > *span.HeightSP+*span.DepthSP
}

// significantSpan: a span that carries a line (not a rule, not blank text).
func significantSpan(span *paperdoc.Span) bool {
	return span.Type != "rule" && (span.Type != "text" || strip(ptrText(span.Text)) != "")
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
	thickness := formatPoints(float64(*span.HeightSP+*span.DepthSP) / 65536.0)
	stroke := thickness
	if ink := spanInk(ptrText(span.Color)); ink != "" {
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

// frameAroundText: a paragraph's text with its leading and trailing frame rules over and
// under it, outside any float or table. An unnumbered algorithm body is no algorithm
// paragraph (its lines are not rebuilt), but the rules it opens and closes with are
// still recorded (papers6/0302's [H] bodies).
func (e *exporter) frameAroundText(spans []*paperdoc.Span, text string) string {
	if text == "" || e.algorithmFloat > 0 || e.floatDepth > 0 || e.tableDepth > 0 {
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

// soleFrameRules: a paragraph holding only frame rules, outside any float or table, as its
// lines (the top rule of a ruled [H] algorithm, papers6/0302; "" elsewhere).
func (e *exporter) soleFrameRules(node *paperdoc.Node) string {
	if e.algorithmFloat > 0 || e.floatDepth > 0 || e.tableDepth > 0 {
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

// algoSegment is one piece of an algorithm float in the model's order: a frame rule to draw,
// a body part to render, or the caption (rendered in place only when it stands between rules).
type algoSegment struct {
	rule    *paperdoc.Span
	part    *paperdoc.Node
	caption bool
}

// algorithmFrameWidth: the widest frame candidate among the parts (0 when none spans a
// column). A sole-rule paragraph's rules are its candidates, as are a paragraph's leading
// and trailing flat rules.
func (e *exporter) algorithmFrameWidth(parts []*paperdoc.Node, caption *paperdoc.Node) int64 {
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
				if child := e.node(id); child.Type == "paragraph" {
					consider(child.Content)
				}
			}
		} else if part.Type == "paragraph" {
			consider(part.Content)
		}
	}
	return width
}

func ruleSegmentsAt(spans []*paperdoc.Span, width int64) []algoSegment {
	segments := []algoSegment{}
	for _, span := range spans {
		if *span.WidthSP == width {
			segments = append(segments, algoSegment{rule: span})
		}
	}
	return segments
}

// captionSegments: the caption's segments: frame rules its paragraphs open with before it
// (the first only), the caption itself, then the rules they close with, in order.
func (e *exporter) captionSegments(caption *paperdoc.Node, width int64) []algoSegment {
	segments := []algoSegment{}
	for _, id := range caption.Children {
		child := e.node(id)
		if child.Type != "paragraph" {
			continue
		}
		leading, trailing, sole := frameSpans(child.Content)
		if sole {
			leading = flatSpans(child.Content)
		}
		if len(segments) == 0 {
			segments = append(segments, ruleSegmentsAt(leading, width)...)
			segments = append(segments, algoSegment{caption: true})
		} else {
			segments = append(segments, ruleSegmentsAt(leading, width)...)
		}
		segments = append(segments, ruleSegmentsAt(trailing, width)...)
	}
	if len(segments) == 0 {
		segments = append(segments, algoSegment{caption: true})
	}
	return segments
}

// paragraphSegments: one body paragraph's segments: its leading frame rules, the paragraph
// itself, its closing frame rules; a sole-rule paragraph is only its rules.
func paragraphSegments(part *paperdoc.Node, width int64) []algoSegment {
	leading, trailing, sole := frameSpans(part.Content)
	if sole {
		return ruleSegmentsAt(flatSpans(part.Content), width)
	}
	segments := ruleSegmentsAt(leading, width)
	segments = append(segments, algoSegment{part: part})
	return append(segments, ruleSegmentsAt(trailing, width)...)
}

// algorithmSegments: the float's parts as ordered segments with its frame rules among them,
// or nil when the model records no frame (or the float holds more than one caption).
func (e *exporter) algorithmSegments(parts []*paperdoc.Node, caption *paperdoc.Node) []algoSegment {
	captions := 0
	for _, part := range parts {
		if part.Type == "float_caption" {
			captions++
		}
	}
	if captions != 1 {
		return nil
	}
	width := e.algorithmFrameWidth(parts, caption)
	if width == 0 {
		return nil
	}
	segments := []algoSegment{}
	for _, part := range parts {
		switch {
		case part.ID == caption.ID:
			segments = append(segments, e.captionSegments(caption, width)...)
		case part.Type != "paragraph":
			segments = append(segments, algoSegment{part: part})
		default:
			segments = append(segments, paragraphSegments(part, width)...)
		}
	}
	for _, segment := range segments {
		if segment.rule != nil {
			return segments
		}
	}
	return nil
}

// algorithmFloatBody: an Algorithm float's body as its lines: each child a line, joined by
// forced breaks, a nested line indented by its opening blanks.
func (e *exporter) algorithmFloatBody(parts []*paperdoc.Node, skipID string) string {
	segments := make([]algoSegment, 0, len(parts))
	for _, part := range parts {
		segments = append(segments, algoSegment{part: part, caption: part.ID == skipID})
	}
	return e.algorithmSegmentsBody(segments, false, nil)
}

// algorithmSegmentsBody: the segments as the float's left-aligned body, each piece a line:
// a frame rule as its line, a body part as its rendered lines, the caption in place only
// when captionInBody (fullCaption then renders it whole, head included).
func (e *exporter) algorithmSegmentsBody(segments []algoSegment, captionInBody bool, fullCaption func() string) string {
	e.floatDepth++
	e.algorithmFloat++
	previous := e.colorText
	e.colorText = true
	defer func() { e.floatDepth--; e.algorithmFloat--; e.colorText = previous }()
	body := e.nested(func() string {
		outputs := []string{}
		for _, segment := range segments {
			if output := e.algorithmSegmentLine(segment, captionInBody, fullCaption); output != "" {
				outputs = append(outputs, output)
			}
		}
		return joinLines(outputs)
	})
	if body == "" {
		return "[]"
	}
	return "align(left)[" + body + "]"
}

// algorithmSegmentLine: one segment as its line(s): a frame rule as its line, the caption
// in place only when captionInBody, a body part as its rendered lines (a nested line
// indented by its opening blanks); "" where a segment writes nothing.
func (e *exporter) algorithmSegmentLine(segment algoSegment, captionInBody bool, fullCaption func() string) string {
	if segment.rule != nil {
		return algoRuleLine(segment.rule)
	}
	if segment.caption {
		if captionInBody && fullCaption != nil {
			return fullCaption()
		}
		return ""
	}
	part := segment.part
	output := e.renderNode(part.ID)
	if output == "" {
		return ""
	}
	if part.Type == "paragraph" {
		if depth := leadingIndent(part); depth > 0 {
			output = strings.Repeat("#h(1em) ", depth) + output
		}
	}
	return output
}

// algorithmCaptionAbove: the caption precedes the first line with text among the float's children
// (the ruled and boxed algorithm styles print it above the lines; the plain style below them).
func algorithmCaptionAbove(parts []*paperdoc.Node, captionID string) bool {
	for _, part := range parts {
		switch {
		case part.ID == captionID:
			return true
		case part.Type == "paragraph" && slices.ContainsFunc(part.Content, func(span *paperdoc.Span) bool {
			return span.Type != "rule" && (span.Type != "text" || strip(ptrText(span.Text)) != "")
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
			if strings.HasPrefix(line, "#line(") || strings.HasPrefix(lines[index-1], "#line(") {
				out.WriteString("\n")
			} else {
				out.WriteString(" \\\n")
			}
		}
		out.WriteString(line)
	}
	return out.String()
}
