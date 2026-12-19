package typstinline

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/typstsource/code"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/typsttables"
)

// Inline content of the source-faithful writer (TypstSourceInline): styled text,
// references, citations, footnotes, links, inline math and images.

const (
	refStart = "\x01"
	refEnd   = "\x02"
)

type textStyle struct {
	bold, italic, mono, caps, underline, strike bool
	script                                      string // recorded "super"/"sub" script, "" when none
	typographicSub                              bool   // attached TeX script-size run with no recorded Script
	size                                        int    // recorded size in hundredths of a point, 0 when none
	baseSize                                    int    // the block's baseline size in hundredths of a point, 0 when unknown
	lang                                        string // a BCP 47 tag other than the document's (decision 080)
	color                                       string // recorded ink, where the writer keeps it (algorithm bodies)
}

// run is one inline run: text with its style and link, or raw markup.
type run struct {
	raw   bool
	text  string
	style textStyle
	link  string
}

var (
	runSpaces  = regexp.MustCompile(`[ \t\n]+`)
	callPiece  = regexp.MustCompile(`\A[ \t\n\v\f\r]*#`)
	callEnd    = regexp.MustCompile(`[)\]]\z`)
	callFollow = regexp.MustCompile(`\A[(\[.;]`)
	dashes     = regexp.MustCompile(`[–-]`)
)

// Inline is TypstSourceInline#inline: spans as markup. skip drops the first characters (see
// marked).
func Inline(ctx *core.Ctx, env core.Env, spans []*paperdoc.Span, ownerID string, skip int) string {
	spans = markup.DropText(spans, skip)
	baseSize := inlineBaseline(ctx, spans)
	runs := []run{}
	for index := 0; index < len(spans); {
		span := spans[index]
		if block, end, ok := frameBlock(ctx, env, spans, index); ok {
			runs = append(runs, run{raw: true, text: block})
			index = end
			continue
		}
		if citeID, ok := spanCitationID(span); ok {
			end := index
			for end < len(spans) {
				nextID, nextOK := spanCitationID(spans[end])
				if !nextOK || nextID != citeID {
					break
				}
				end++
			}
			runs = append(runs, run{raw: true, text: Citation(ctx, spans[index:end], citeID)})
			index = end
			continue
		}
		// An algorithm float written as nested blocks draws its lines' bars and end ticks itself.
		if env.AlgorithmNesting && code.LineMark(ctx, ownerID, spans, index) {
			index++
			continue
		}
		inlinePicture := span.Type == "image" && inlineImageSpan(spans, index)
		var current run
		if inlinePicture {
			// Typst sets a bare image as a block of its own: an image among other spans is an
			// inline box, keeping its recorded size and baseline in the line (slides/0031).
			current = run{raw: true, text: inlineImage(ctx, span)}
		} else {
			current = inlineRun(ctx, env, span, ownerID, baseSize)
		}
		runs = append(runs, current)
		index++
	}
	// A text run that lands at a line start -- the start of the block this inline markup
	// fills (a table cell, a list item, a caption, a content block), or just after a hard
	// break -- must not open a heading, list, enum or term there (slides/0018). escape()
	// already covers the other markup characters everywhere.
	return strtext.ProtectMarkup(dropTrailingBreaks(terminateReferences(joinRuns(ctx, runs))))
}

// dropTrailingBreaks: a line break ending inline text says nothing (the text ends there) and, before the
// bracket that closes its content block, reads as an escaped bracket that leaves the block unclosed
// (headings, theorems and bibliography items ending in \\, papers/0173, papers3/0528, papers6/0284).
func dropTrailingBreaks(text string) string {
	for {
		trimmed := strings.TrimRight(text, " \t\n")
		if !strings.HasSuffix(trimmed, ` \`) && trimmed != `\` {
			return text
		}
		text = strings.TrimRight(strings.TrimSuffix(trimmed, `\`), " \t\n")
	}
}

func inlineRun(ctx *core.Ctx, env core.Env, span *paperdoc.Span, ownerID string, baseSize int) run {
	switch span.Type {
	case "text":
		if span.LineBreak {
			// A heading set in several lines (decision 126): its space, then a visible break.
			return run{raw: true, text: ` \ `}
		}
		style := styleOfSpan(env, span)
		style.baseSize = baseSize
		if style.script == "" && style.size == 0 && baseSize > 0 {
			style.size = baseSize
		}
		return run{text: markup.SpokenText(span), style: style, link: strtext.PtrText(span.ExternalLink)}
	case "math":
		text := LinkedFormula(ctx, span, MathRun(ctx, span))
		if env.ColorText {
			if ink := markup.SpanInk(strtext.PtrText(span.Color)); ink != "" {
				text = "#text(fill: rgb(" + strtext.TypstString(ink) + "))[" + text + "]"
			}
		}
		return run{raw: true, text: text}
	case "reference":
		return run{raw: true, text: Reference(ctx, span)}
	case "note_reference":
		return run{raw: true, text: Footnote(ctx, env, ctx.Node(markup.ReqStr(span.Target, "target")))}
	case "image":
		return run{raw: true, text: Image(ctx, span)}
	case "table_grid":
		return run{raw: true, text: typsttables.Table(ctx, env, span.Grid)}
	case "symbol":
		// An author's QED mark shows its image (decision 176).
		if span.Image != nil {
			return run{raw: true, text: Image(ctx, span.Image)}
		}
		text := strtext.Escape(strtext.PtrText(span.Text))
		if env.ColorText {
			if ink := markup.SpanInk(strtext.PtrText(span.Color)); ink != "" {
				text = "#text(fill: rgb(" + strtext.TypstString(ink) + "))[" + text + "]"
			}
		}
		return run{raw: true, text: text}
	case "rule":
		if !markup.DrawnRule(span) || contrast.FillOfSpan(span) != "" {
			return run{raw: true}
		}
		return run{raw: true, text: ruleMarkup(span)}
	}
	stagefail.Fail("Unsupported inline node for Typst: %s in %s", span.Type, ownerID)
	return run{}
}

// InlineRun is one span's markup text in the block ownerID.
func InlineRun(ctx *core.Ctx, env core.Env, span *paperdoc.Span, ownerID string) string {
	current := inlineRun(ctx, env, span, ownerID, contextSizeKey(ctx))
	if current.raw {
		return terminateReferences(current.text)
	}
	return terminateReferences(styled(ctx, current.text, current.style, current.link))
}

// verticalRule reports a drawn, non-fill rule taller than it is wide: the side of a frame.
func verticalRule(span *paperdoc.Span) bool {
	return markup.DrawnRule(span) && contrast.FillOfSpan(span) == "" && *span.WidthSP <= *span.HeightSP+*span.DepthSP
}

// horizontalRule reports a drawn, non-fill rule wider than it is tall: a frame's top or bottom.
func horizontalRule(span *paperdoc.Span) bool {
	return markup.DrawnRule(span) && contrast.FillOfSpan(span) == "" && *span.WidthSP > *span.HeightSP+*span.DepthSP
}

func blankTextSpan(span *paperdoc.Span) bool {
	return span.Type == "text" && !span.LineBreak && strtext.Strip(strtext.PtrText(span.Text)) == ""
}

// frameBlock renders a complete rule frame around an image -- top and bottom horizontal rules
// of one recorded size, and vertical sides matching the image's recorded height -- as one
// block of lines: the rules stay inline boxes, each on its own line around the image.
func frameBlock(ctx *core.Ctx, env core.Env, spans []*paperdoc.Span, start int) (string, int, bool) {
	top := spans[start]
	if !horizontalRule(top) {
		return "", 0, false
	}
	index := start + 1
	skipBlank := func() { index = skipBlankSpans(spans, index) }
	skipBlank()
	left, index := frameSides(spans, index)
	if len(left) == 0 || index >= len(spans) || spans[index].Type != "image" || spans[index].HeightSP == nil {
		return "", 0, false
	}
	image := spans[index]
	// An image's height_sp is its whole canvas (height plus depth), like a rule's height_sp+depth_sp.
	height := *image.HeightSP
	for _, side := range left {
		if *side.HeightSP+*side.DepthSP != height {
			return "", 0, false
		}
	}
	index++
	skipBlank()
	right, index := frameSides(spans, index)
	if len(right) == 0 || index >= len(spans) {
		return "", 0, false
	}
	for _, side := range right {
		if *side.HeightSP+*side.DepthSP != height {
			return "", 0, false
		}
	}
	bottom := spans[index]
	if !horizontalRule(bottom) || *bottom.WidthSP != *top.WidthSP || *bottom.HeightSP != *top.HeightSP || *bottom.DepthSP != *top.DepthSP {
		return "", 0, false
	}
	var middle strings.Builder
	for _, side := range left {
		middle.WriteString(ruleMarkup(side))
	}
	middle.WriteString("#box[" + Image(ctx, image) + "]")
	for _, side := range right {
		middle.WriteString(ruleMarkup(side))
	}
	lines := []string{ruleMarkup(top), middle.String(), ruleMarkup(bottom)}
	// A breakable block nested in a float crashes Typst 0.15.1's PDF tag builder
	// (papers5/1210): inside a float the frame block is set whole.
	if env.FloatDepth > 0 {
		return "#block(breakable: false)[" + strings.Join(lines, " \\\n") + "]", index + 1, true
	}
	return "#block[" + strings.Join(lines, " \\\n") + "]", index + 1, true
}

// framedImage reports whether a vertical rule stands directly on each side of the image at
// index with the image's recorded height: a frame's sides, in the recorded order left rule,
// image, right rule (with top/bottom rules, if any, outside them). Its box then keeps the
// image in the line with the frame's rules instead of Typst setting the bare image as a block
// of its own.
func framedImage(spans []*paperdoc.Span, index int) bool {
	image := spans[index]
	if image.Type != "image" || image.HeightSP == nil {
		return false
	}
	height := *image.HeightSP
	sides := func(step int) bool {
		found := false
		for at := index + step; at >= 0 && at < len(spans); at += step {
			span := spans[at]
			if blankTextSpan(span) {
				continue
			}
			if !verticalRule(span) || *span.HeightSP+*span.DepthSP != height {
				break
			}
			found = true
		}
		return found
	}
	return sides(-1) && sides(1)
}

// ruleLength is a recorded scaled-point length as Typst points, keeping zero and negative
// lengths (FormatPoints treats them as a hairline).
func ruleLength(sp int64) string {
	return strconv.FormatFloat(strtext.RubyRound(geometry.SPToBP(float64(sp))), 'f', -1, 64) + "pt"
}

// ruleMarkup: a recorded rule span as decision 059 draws it -- a filled box of its recorded
// width, height plus depth and baseline at its depth, in its recorded ink (black when none),
// keeping its place in the text line; its recorded margins are #h().
func ruleMarkup(span *paperdoc.Span) string {
	width := ruleLength(*span.WidthSP)
	height := ruleLength(*span.HeightSP + *span.DepthSP)
	baseline := ruleLength(*span.DepthSP)
	fill := "black"
	if ink := markup.SpanInk(strtext.PtrText(span.Color)); ink != "" {
		fill = "rgb(" + strtext.TypstString(ink) + ")"
	}
	box := "#box(width: " + width + ", height: " + height + ", baseline: " + baseline + ", fill: " + fill + ")"
	if span.MarginLeftSP == nil && span.MarginRightSP == nil {
		return box
	}
	left, right := int64(0), int64(0)
	if span.MarginLeftSP != nil {
		left = *span.MarginLeftSP
	}
	if span.MarginRightSP != nil {
		right = *span.MarginRightSP
	}
	return "#h(" + ruleLength(left) + ")" + box + "#h(" + ruleLength(right) + ")"
}

func styleOf(span *paperdoc.Span, upright bool) textStyle {
	shape, series, generic := "", "", ""
	size := 0
	if span.Style != nil {
		shape = strtext.PtrText(span.Style.Shape)
		series = strtext.PtrText(span.Style.Series)
		generic = strtext.PtrText(span.Style.Generic)
		if span.Style.SizeSP != nil {
			size = sizeKeySP(*span.Style.SizeSP)
		}
	}
	script := strtext.PtrText(span.Script)
	if script != "super" && script != "sub" {
		script = ""
	}
	return textStyle{
		bold:      strings.HasPrefix(series, "b"),
		italic:    !upright && (shape == "it" || shape == "sl"),
		mono:      generic == "monospace",
		caps:      shape == "sc",
		script:    script,
		size:      size,
		lang:      strtext.PtrText(span.Lang),
		underline: strtext.PtrText(span.Decoration) == "underline",
		strike:    strtext.PtrText(span.Decoration) == "strike",
	}
}

// styleOfSpan is styleOf with the span's recorded colour where this writer keeps it
// (algorithm bodies: a comment marker's following text keeps its ink and weight).
func styleOfSpan(env core.Env, span *paperdoc.Span) textStyle {
	style := styleOf(span, env.Upright)
	if env.ColorText {
		style.color = markup.SpanInk(strtext.PtrText(span.Color))
	}
	return style
}

// sizeKeySP converts a recorded size_sp to hundredths of a Typst point, the same precision
// the writer prints sizes at; 0 when the length is not positive.
func sizeKeySP(sp int64) int {
	if sp <= 0 {
		return 0
	}
	return int(math.Round(strtext.RubyRound(geometry.SPToBP(float64(sp))) * 100))
}

// contextSizeKey is the document's base text size in hundredths of a point:
// the page setup's normalsize, else the document's, else Typst's default 11pt.
func contextSizeKey(ctx *core.Ctx) int {
	base := pagesetup.DefaultTextSizePt
	if ctx != nil && ctx.Page.TextSize > 0 {
		base = ctx.Page.TextSize
	} else if ctx != nil && ctx.Doc.Document != nil {
		if docSize := pagesetup.DocumentTextSize(ctx.Doc.Document); docSize > 0 {
			base = docSize
		}
	}
	return int(math.Round(strtext.RubyRound(base) * 100))
}

// inlineBaseline: the page's or document's normalsize when a non-script run records it, else
// the size most non-script text records (larger on a tie), else the context size.
func inlineBaseline(ctx *core.Ctx, spans []*paperdoc.Span) int {
	context := contextSizeKey(ctx)
	counts := map[int]int64{}
	for _, span := range spans {
		if span == nil || span.Type != "text" || span.LineBreak || span.Style == nil || span.Style.SizeSP == nil {
			continue
		}
		if script := strtext.PtrText(span.Script); script == "super" || script == "sub" {
			continue
		}
		key := sizeKeySP(*span.Style.SizeSP)
		if key <= 0 {
			continue
		}
		runes := int64(strtext.Size(strtext.PtrText(span.Text)))
		counts[key] += max(runes, 1)
	}
	if len(counts) == 0 || counts[context] > 0 {
		return context
	}
	bestKey, bestCount := 0, int64(0)
	for key, count := range counts {
		if count > bestCount || (count == bestCount && key > bestKey) {
			bestKey, bestCount = key, count
		}
	}
	return bestKey
}

// joinRuns: adjacent text runs of one style become one styled run; whitespace is collapsed. A run
// that writes nothing (an undrawn rule or a fill rule) separates nothing: text escaped in two parts
// around it would meet unescaped ("-" and "93" a minus sign, "/" and "/" a comment; decision 154).
func joinRuns(ctx *core.Ctx, runs []run) string {
	merged := []run{}
	for _, current := range runs {
		if current.raw && current.text == "" {
			continue
		}
		if count := len(merged); count > 0 && !current.raw && !merged[count-1].raw && merged[count-1].style == current.style &&
			merged[count-1].link == current.link {
			merged[count-1].text += current.text
			continue
		}
		merged = append(merged, current)
	}
	for index := 1; index < len(merged); index++ {
		if attachedTeXSubscript(merged[index-1], merged[index]) {
			merged[index].style.typographicSub = true
		}
	}
	pieces := make([]string, len(merged))
	for index, current := range merged {
		if current.raw {
			pieces[index] = current.text
		} else {
			pieces[index] = styled(ctx, current.text, current.style, current.link)
		}
	}
	return runSpaces.ReplaceAllString(strings.Join(ended(pieces), ""), " ")
}

// ended: text right after an embedded call that starts with ( [ . or ; would continue it (or lose
// its semicolon): end the call with ;.
// The text that follows is the next piece that writes anything: a rule span that writes nothing
// (undrawn or a fill) between them writes nothing, so `#raw("…")` and "(1)" still meet
// (books/0001: a listing, a rule, its tag).
func ended(pieces []string) []string {
	result := make([]string, len(pieces))
	for index, piece := range pieces {
		following := ""
		for _, next := range pieces[index+1:] {
			if next != "" {
				following = next
				break
			}
		}
		if callPiece.MatchString(piece) && callEnd.MatchString(piece) && callFollow.MatchString(following) {
			result[index] = strtext.Rstrip(piece) + ";"
		} else {
			result[index] = piece
		}
	}
	return result
}

func styled(ctx *core.Ctx, text string, style textStyle, link string) string {
	text = runSpaces.ReplaceAllString(text, " ")
	core := strtext.Strip(text)
	if core == "" {
		return text
	}
	body := escapeNBSP(core)
	if style.mono {
		body = "#raw(" + strtext.TypstString(core) + ")"
	} else if wrapped(style, link) {
		// A content block starts a line: "- ", "/ ", "1. " there would open a list or a term
		// (decision 154, found by the escaping fuzz).
		body = strtext.ProtectStart(body)
	}
	if style.caps {
		body = "#smallcaps[" + body + "]"
	}
	if style.italic {
		body = "#emph[" + body + "]"
	}
	if style.bold {
		body = "#strong[" + body + "]"
	}
	// Text-mode \underline and soul's \ul: underlined text; soul's \st: struck-out text.
	if style.underline {
		body = "#underline[" + body + "]"
	}
	if style.strike {
		body = "#strike[" + body + "]"
	}
	// Typst's typographic scripts keep the PDF font size so pdftotext's bbox stream keeps
	// attached words whole (H2O, 3rd, MLPvis) and avoid inline #set text(size:) lint noise;
	// Typst falls back to synthesized scripts for characters lacking subs/sups glyphs.
	switch {
	case style.script != "":
		body = "#" + style.script + "(typographic: true)[" + body + "]"
	case style.typographicSub:
		// An attached run at TeX's script-size factor lost its Script mark (legacy cached
		// document.json before tex/ emitted script: "sub"); keep the same typographic form.
		body = "#sub(typographic: true)[" + body + "]"
	case nonScriptSizeDiffers(style):
		body = "#[#set text(size: " + strtext.FormatPoints(float64(style.size)/100) + ");" + body + "]"
	}
	if style.lang != "" {
		body = "#text(" + strtext.TypstLanguage(style.lang) + ")[" + body + "]"
	}
	if style.color != "" {
		body = "#text(fill: rgb(" + strtext.TypstString(style.color) + "))[" + body + "]"
	}
	if link != "" {
		if href := ctx.ExternalHref(link); href != "" {
			body = "#link(" + strtext.TypstString(href) + ")[" + body + "]"
		}
	}
	return strtext.Lead(text) + body + strtext.Trail(text)
}

// wrapped: styled puts the text in a content block of its own.
func wrapped(style textStyle, link string) bool {
	return style.caps || style.italic || style.bold || style.underline || style.strike || style.script != "" ||
		style.typographicSub || nonScriptSizeDiffers(style) || style.lang != "" || style.color != "" || link != ""
}

// attachedTeXSubscript: an attached, unspaced run whose only style difference is TeX's ~0.7
// script-size factor with no recorded Script mark.
func attachedTeXSubscript(previous, current run) bool {
	prior, next := previous.style, current.style
	delta := next.size*100 - prior.size*70
	if previous.raw || current.raw || previous.link != current.link || prior.script != "" || next.script != "" ||
		!nonScriptSizeDiffers(next) || prior.size <= 0 || next.size >= prior.size ||
		delta > prior.size*2 || delta < -prior.size*2 {
		return false
	}
	before, after := []rune(previous.text), []rune(current.text)
	if len(before) == 0 || len(after) == 0 || unicode.IsSpace(before[len(before)-1]) || unicode.IsSpace(after[0]) {
		return false
	}
	prior.size, prior.baseSize, prior.typographicSub = 0, 0, false
	next.size, next.baseSize, next.typographicSub = 0, 0, false
	return prior == next
}

// nonScriptSizeDiffers reports a non-script run whose recorded size differs from its block's.
func nonScriptSizeDiffers(style textStyle) bool {
	return style.script == "" && style.size > 0 && style.baseSize > 0 && style.size != style.baseSize
}

// escapeNBSP: a no-break space is Typst's ~; everything else is escaped text.
func escapeNBSP(text string) string {
	parts := strings.Split(text, "\u00a0")
	for index, part := range parts {
		parts[index] = strtext.Escape(part)
	}
	return strings.Join(parts, "~")
}

// skipBlankSpans is the index of the first span at or after index that is not blank text.
func skipBlankSpans(spans []*paperdoc.Span, index int) int {
	for index < len(spans) && blankTextSpan(spans[index]) {
		index++
	}
	return index
}

// frameSides reads the vertical rules from index on (blank text between them skipped):
// the rules and the index after them.
func frameSides(spans []*paperdoc.Span, index int) ([]*paperdoc.Span, int) {
	sides := []*paperdoc.Span{}
	for index < len(spans) && verticalRule(spans[index]) {
		sides = append(sides, spans[index])
		index = skipBlankSpans(spans, index+1)
	}
	return sides, index
}
