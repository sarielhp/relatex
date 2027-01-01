// Package code writes the Typst markup of code listings and algorithm lines: a listing as its lines'
// raw text or styled spans, and an algorithm body and float guards as its printed lines.
package code

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"regexp"
	"slices"
	"strings"
)

// Code is a listing (decision 120): a raw block of its lines' printed text, one per line, after
// the anchors of labels on its lines. A line holding anything but plain text (escaped math, a
// link, styling, color, language, or an explicit break) is not raw text: the listing is then
// written as its lines in one labeled paragraph (<ltd-code>), a forced break between them, so
// no line is lost to a blank-line paragraph break (slides/0013), no styled span is flattened away,
// and the acceptance checker marks the block without changing the rendered layout. Floating
// children interleaved inside a listing are emitted after it so they neither split the listing
// nor enter its code marker.
func Code(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	paragraphs, floats, allFloats := splitCodeChildren(ctx, node.Children)
	if !allFloats {
		rendered := ctx.Renderer().RenderNodes(ctx, node.Children, env)
		if rendered == "" {
			return ""
		}
		return "#[" + rendered + "] <ltd-code>"
	}
	anchors := []string{}
	for _, id := range paragraphs {
		if anchor := ctx.AnchorPlacer().Anchors(ctx.Node(id).ID); anchor != "" {
			anchors = append(anchors, anchor)
		}
	}
	codeBody := sized(ctx, paragraphs, renderCodeParagraphs(ctx, env, paragraphs))
	listing := markup.JoinPresent(" ", strings.Join(anchors, " "), codeBody)
	if len(floats) == 0 {
		return listing
	}
	return markup.JoinPresent("\n\n", listing, ctx.Renderer().RenderNodes(ctx, floats, env))
}

// splitCodeChildren separates floating children (figure_float, table_float) from a listing's
// own paragraph lines. Any other non-paragraph child keeps the RenderNodes fallback in order.
func splitCodeChildren(ctx *core.Ctx, ids []string) (paragraphs, floats []string, allFloats bool) {
	allFloats = true
	for _, id := range ids {
		switch ctx.Node(id).Type {
		case "paragraph":
			paragraphs = append(paragraphs, id)
		case "figure_float", "table_float":
			floats = append(floats, id)
		default:
			allFloats = false
		}
	}
	return paragraphs, floats, allFloats
}

// isPlainCodeSpan reports whether a listing span can stay inside #raw(block: true, ...) without
// losing line breaks, inline styles, decorations, scripts, language, or foreground color.
func isPlainCodeSpan(span *paperdoc.Span) bool {
	if span.Type == "rule" {
		return true
	}
	if span.Type != "text" || span.LineBreak {
		return false
	}
	if markup.SpanInk(strtext.PtrText(span.Color)) != "" ||
		strtext.PtrText(span.Decoration) != "" ||
		strtext.PtrText(span.Script) != "" ||
		strtext.PtrText(span.Lang) != "" {
		return false
	}
	if span.Style != nil {
		shape := strtext.PtrText(span.Style.Shape)
		series := strtext.PtrText(span.Style.Series)
		if shape == "sc" || shape == "it" || shape == "sl" || strings.HasPrefix(series, "b") {
			return false
		}
	}
	return true
}

// renderCodeParagraphs emits a listing's paragraph lines as a raw block when every span is plain,
// or as a <ltd-code>-labeled content sequence preserving inline styling, color, breaks, and math.
func renderCodeParagraphs(ctx *core.Ctx, env core.Env, paragraphs []string) string {
	lines, plain := []string{}, true
	for _, id := range paragraphs {
		line := ctx.Node(id)
		var text strings.Builder
		for _, span := range line.Content {
			if !isPlainCodeSpan(span) {
				plain = false
				break
			}
			if span.Type == "text" {
				text.WriteString(strtext.PtrText(span.Text))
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
		return "#raw(block: true, " + strtext.TypstString(strings.Join(lines, "\n")) + ")"
	}
	lines = lines[:0]
	for _, id := range paragraphs {
		if rendered := codeLine(ctx, env, ctx.Node(id)); rendered != "" {
			lines = append(lines, rendered)
		}
	}
	body := joinCodeLines(lines)
	if body == "" {
		return ""
	}
	// The lines' indents are their own: the first takes no paragraph indent of the document, and a float that centres its
	// body centres none of them.
	return "#align(left)[#par(first-line-indent: 0pt)[" + body + "] <ltd-code>]"
}

// joinCodeLines joins listing lines with forced breaks, without doubling a break the line
// itself ends with (an explicit line-break span).
func joinCodeLines(lines []string) string {
	var out strings.Builder
	for index, line := range lines {
		if index > 0 && !strings.HasSuffix(lines[index-1], "\\\n") {
			out.WriteString(" \\\n")
		}
		out.WriteString(line)
	}
	return out.String()
}

// codeLine: a listing line holding more than text (a formula in it) as its spans: a text
// span as a raw string of exactly the characters the model records (a straight ' stays
// straight, a '*' stays '*', a U+2212 stays U+2212 — markup would smart-quote and
// re-glyph them), in the span's recorded colour and inline style, a line break as a forced
// Typst break, a formula as its formula.
func codeLine(ctx *core.Ctx, env core.Env, line *paperdoc.Node) string {
	var builder strings.Builder
	for _, span := range line.Content {
		switch span.Type {
		case "text":
			if span.LineBreak {
				if builder.Len() > 0 {
					builder.WriteString(" \\\n")
				}
			} else if text := markup.SpokenText(span); text != "" {
				builder.WriteString(codeStyledSpan(span, "#raw("+strtext.TypstString(text)+")"))
			}
		case "rule":
		case "math":
			formula := ctx.Renderer().LinkedFormula(ctx, span, ctx.Renderer().MathRun(ctx, span, env), env)
			builder.WriteString(codeColor(span, formula))
		case "symbol":
			if span.Image != nil {
				builder.WriteString(ctx.Renderer().Image(ctx, span.Image))
			} else if text := strtext.PtrText(span.Text); text != "" {
				builder.WriteString(codeStyledSpan(span, "#raw("+strtext.TypstString(text)+")"))
			}
		default:
			builder.WriteString(ctx.Renderer().InlineRun(ctx, span, line.ID, env))
		}
	}
	return strings.TrimRight(builder.String(), " ")
}

// codeStyledSpan puts a raw listing run in its recorded inline style and foreground colour.
func codeStyledSpan(span *paperdoc.Span, body string) string {
	if body == "" {
		return ""
	}
	shape, series := "", ""
	if span.Style != nil {
		shape = strtext.PtrText(span.Style.Shape)
		series = strtext.PtrText(span.Style.Series)
	}
	if shape == "sc" {
		body = "#smallcaps[" + body + "]"
	}
	if shape == "it" || shape == "sl" {
		body = "#emph[" + body + "]"
	}
	if strings.HasPrefix(series, "b") {
		body = "#strong[" + body + "]"
	}
	switch strtext.PtrText(span.Decoration) {
	case "underline":
		body = "#underline[" + body + "]"
	case "strike":
		body = "#strike[" + body + "]"
	}
	switch strtext.PtrText(span.Script) {
	case "super", "sub":
		body = "#" + strtext.PtrText(span.Script) + "(typographic: false)[" + body + "]"
	}
	if lang := strtext.PtrText(span.Lang); lang != "" {
		body = "#text(" + strtext.TypstLanguage(lang) + ")[" + body + "]"
	}
	return codeColor(span, body)
}

// codeColor wraps markup in the span's recorded foreground ink, when it has one.
func codeColor(span *paperdoc.Span, body string) string {
	ink := markup.SpanInk(strtext.PtrText(span.Color))
	if ink == "" || body == "" {
		return body
	}
	return "#text(fill: rgb(" + strtext.TypstString(ink) + "))[" + body + "]"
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
	algoNumber = regexp.MustCompile(`\A\s*\d+(?:\.\d+)*[.:](?:\D|\z)`) // no "0.5"
	algoHead   = regexp.MustCompile(`\A\s*(Input|Output|Require|Ensure):`)
	// algoLead: a line's own opening (its number or head), which a keyword after it does not split off.
	algoLead = regexp.MustCompile(`\A\s*(\d+[.:]|Input:|Output:|Require:|Ensure:|Init)\s*\z`)
)

// AlgorithmParagraph reports a paragraph that is an algorithm body set as running text: at least two
// lines open with a printed number, and a block rule, an Input:/Output: head or enough numbered
// lines say it is no enumerated prose.
func AlgorithmParagraph(env core.Env, node *paperdoc.Node) bool {
	if env.AlgorithmFloat > 0 && len(splitAlgorithmLines(node.Content)) > 1 {
		return true
	}
	numbered, heads, openers := 0, 0, 0
	for _, span := range node.Content {
		if span.Type == "text" {
			if algoNumber.MatchString(strtext.PtrText(span.Text)) {
				numbered++
			}
			if algoHead.MatchString(strtext.PtrText(span.Text)) {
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
			return span.Type != "text" || strtext.Strip(strtext.PtrText(span.Text)) != ""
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
		case span.Type == "text" && (algoNumber.MatchString(strtext.PtrText(span.Text)) || opensHeadLine(spans, index, current.spans)):
			if content() {
				flush()
			} else {
				// The blanks after a break separate nothing: the pending bars belong to the
				// line this span opens, not to the one a later flush would seed with them.
				current.openers = append(current.openers, pending...)
				pending = nil
				current.spans = current.spans[:0]
			}
			trimmed := strings.TrimLeft(strtext.PtrText(span.Text), " \t")
			if trimmed != strtext.PtrText(span.Text) {
				span = markup.WithText(span, trimmed)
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
			return span.Type != "text" || strtext.Strip(strtext.PtrText(span.Text)) != ""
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
	text := strings.TrimSpace(strtext.PtrText(span.Text))
	if algoHead.MatchString(strtext.PtrText(span.Text)) {
		return true
	}
	if text == "Init" && index+1 < len(spans) && spans[index+1].Type == "text" && strings.HasPrefix(strtext.PtrText(spans[index+1].Text), ":") {
		return true
	}
	if !slices.Contains(algoKeywords, text) {
		return false
	}
	for _, before := range slices.Backward(current) {
		previous := strings.TrimSpace(strtext.PtrText(before.Text))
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

// AlgorithmText returns the paragraph rebuilt line by line: printed numbers kept as text, one line per
// algorithm line, a level's indent of horizontal space before a nested line. A flat frame rule
// the paragraph opens or closes with (a ruled [H] body, papers6/0302) is drawn as a full-width
// line of its recorded thickness, unless an algorithm float's segments already drew it.
func AlgorithmText(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	lines := splitAlgorithmLines(node.Content)
	depths := algoDepths(lines)
	env.ColorText = true
	parts := []string{}
	for index, line := range lines {
		text := strtext.Strip(ctx.Renderer().Inline(ctx, line.spans, node.ID, 0, env))
		if text == "" {
			continue
		}
		if depths[index] > 0 {
			text = strings.Repeat("#h(1em) ", depths[index]) + text
		}
		parts = append(parts, text)
	}
	if env.AlgorithmFloat == 0 {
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
		if span.Type != "text" || strtext.Strip(strtext.PtrText(span.Text)) != "" {
			break
		}
		depth++
	}
	if depth > 4 {
		return 4
	}
	return depth
}
