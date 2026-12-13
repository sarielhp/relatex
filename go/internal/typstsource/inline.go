package typstsource

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/fold"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Inline content of the source-faithful writer (TypstSourceInline): styled text,
// references, citations, footnotes, links, inline math and images.

const (
	refStart = "\x01"
	refEnd   = "\x02"
	marker   = "\x00"
)

type textStyle struct {
	bold, italic, mono, caps, underline, strike, super bool
	lang                                               string // a BCP 47 tag other than the document's (decision 080)
	color                                              string // recorded ink, where the writer keeps it (algorithm bodies)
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
	callEnd    = regexp.MustCompile(`[)\]][ \t\n\v\f\r]*\z`)
	callFollow = regexp.MustCompile(`\A[(\[.;]`)
	urlText    = regexp.MustCompile(`\A[a-z]+://[^ \t\n\v\f\r]+\z`)
	dashes     = regexp.MustCompile(`[–-]`)
)

// inline is TypstSourceInline#inline: spans as markup. skip drops the first characters (see
// marked).
func (e *exporter) inline(spans []*paperdoc.Span, ownerID string, skip int) string {
	spans = dropText(spans, skip)
	runs := []run{}
	for index := 0; index < len(spans); {
		span := spans[index]
		if citeID, ok := spanCitationID(span); ok {
			end := index
			for end < len(spans) {
				nextID, nextOK := spanCitationID(spans[end])
				if !nextOK || nextID != citeID {
					break
				}
				end++
			}
			runs = append(runs, run{raw: true, text: e.citation(spans[index:end], citeID)})
			index = end
			continue
		}
		runs = append(runs, e.inlineRun(span, ownerID))
		index++
	}
	// A text run that lands at a line start -- the start of the block this inline markup
	// fills (a table cell, a list item, a caption, a content block), or just after a hard
	// break -- must not open a heading, list, enum or term there (slides/0018). escape()
	// already covers the other markup characters everywhere.
	return protectMarkup(dropTrailingBreaks(terminateReferences(e.joinRuns(runs))))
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

// marked: text with each non-text span as one marker character: offsets into it address spans.
func marked(node *paperdoc.Node) string {
	var builder strings.Builder
	for _, span := range node.Content {
		if span.Type == "text" {
			builder.WriteString(reqStr(span.Text, "text"))
		} else {
			builder.WriteString(marker)
		}
	}
	return builder.String()
}

func plain(node *paperdoc.Node) string {
	var builder strings.Builder
	for _, span := range node.Content {
		if span.Type == "text" {
			builder.WriteString(reqStr(span.Text, "text"))
		}
	}
	return builder.String()
}

func withText(span *paperdoc.Span, text string) *paperdoc.Span {
	copied := *span
	copied.Text = &text
	return &copied
}

// dropText: the spans after the first count characters of marked.
func dropText(spans []*paperdoc.Span, count int) []*paperdoc.Span {
	if count <= 0 {
		return spans
	}
	result := []*paperdoc.Span{}
	for _, span := range spans {
		if count > 0 {
			length := 1
			if span.Type == "text" {
				length = size(reqStr(span.Text, "text"))
			}
			if length <= count {
				count -= length
				continue
			}
			span = withText(span, from(reqStr(span.Text, "text"), count))
			count = 0
		}
		result = append(result, span)
	}
	return result
}

// takeText: the spans of the first count characters of marked.
func takeText(spans []*paperdoc.Span, count int) []*paperdoc.Span {
	result := []*paperdoc.Span{}
	for _, span := range spans {
		if count <= 0 {
			break
		}
		if span.Type == "text" {
			text := reqStr(span.Text, "text")
			result = append(result, withText(span, prefix(text, count)))
			count -= size(text)
			continue
		}
		result = append(result, span)
		count--
	}
	return result
}

func (e *exporter) inlineRun(span *paperdoc.Span, ownerID string) run {
	switch span.Type {
	case "text":
		if span.LineBreak {
			// A heading set in several lines (decision 126): its space, then a visible break.
			return run{raw: true, text: ` \ `}
		}
		return run{text: spokenText(span), style: e.styleOfSpan(span), link: ptrText(span.ExternalLink)}
	case "math":
		text := e.linkedFormula(span, e.mathRun(span))
		if e.colorText {
			if ink := spanInk(ptrText(span.Color)); ink != "" {
				text = "#text(fill: rgb(" + typstString(ink) + "))[" + text + "]"
			}
		}
		return run{raw: true, text: text}
	case "reference":
		return run{raw: true, text: e.reference(span)}
	case "note_reference":
		return run{raw: true, text: e.footnote(e.node(reqStr(span.Target, "target")))}
	case "image":
		return run{raw: true, text: e.image(span)}
	case "table_grid":
		return run{raw: true, text: e.table(span.Grid)}
	case "symbol":
		// An author's QED mark shows its image (decision 176).
		if span.Image != nil {
			return run{raw: true, text: e.image(span.Image)}
		}
		text := escape(ptrText(span.Text))
		if e.colorText {
			if ink := spanInk(ptrText(span.Color)); ink != "" {
				text = "#text(fill: rgb(" + typstString(ink) + "))[" + text + "]"
			}
		}
		return run{raw: true, text: text}
	case "rule":
		return run{raw: true}
	}
	fail("Unsupported inline node for Typst: %s in %s", span.Type, ownerID)
	return run{}
}

// spokenText is a text span's text, or for a glyph with no character but a name (marvosym's
// Tumbler) the name in brackets in place of U+FFFD.
func spokenText(span *paperdoc.Span) string {
	if span.GlyphName != nil {
		return "[" + inline.GlyphLabel(*span.GlyphName) + "]"
	}
	return reqStr(span.Text, "text")
}

// spanInk: a recorded ink worth printing, "" for none or the default black. Only a hex
// ink is taken: anything else would not compile as an rgb() the reader can trust.
var inkPattern = regexp.MustCompile(`\A#[0-9a-fA-F]{3,8}\z`)

func spanInk(value string) string {
	if !inkPattern.MatchString(value) || strings.EqualFold(value, "#000000") {
		return ""
	}
	return value
}

func styleOf(span *paperdoc.Span, upright bool) textStyle {
	shape, series, generic := "", "", ""
	if span.Style != nil {
		shape = ptrText(span.Style.Shape)
		series = ptrText(span.Style.Series)
		generic = ptrText(span.Style.Generic)
	}
	return textStyle{
		bold:      strings.HasPrefix(series, "b"),
		italic:    !upright && (shape == "it" || shape == "sl"),
		mono:      generic == "monospace",
		caps:      shape == "sc",
		lang:      ptrText(span.Lang),
		underline: ptrText(span.Decoration) == "underline",
		strike:    ptrText(span.Decoration) == "strike",
		super:     ptrText(span.Script) == "super",
	}
}

// styleOfSpan is styleOf with the span's recorded colour where this writer keeps it
// (algorithm bodies: a comment marker's following text keeps its ink and weight).
func (e *exporter) styleOfSpan(span *paperdoc.Span) textStyle {
	style := styleOf(span, e.upright)
	if e.colorText {
		style.color = spanInk(ptrText(span.Color))
	}
	return style
}

// joinRuns: adjacent text runs of one style become one styled run; whitespace is collapsed. A run
// that writes nothing (a rule) separates nothing: text escaped in two parts around it would meet
// unescaped ("-" and "93" a minus sign, "/" and "/" a comment; decision 154).
func (e *exporter) joinRuns(runs []run) string {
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
	pieces := make([]string, len(merged))
	for index, current := range merged {
		if current.raw {
			pieces[index] = current.text
		} else {
			pieces[index] = e.styled(current.text, current.style, current.link)
		}
	}
	return runSpaces.ReplaceAllString(strings.Join(ended(pieces), ""), " ")
}

// ended: text right after an embedded call that starts with ( [ . or ; would continue it (or lose
// its semicolon): end the call with ;.
// The text that follows is the next piece that writes anything: a rule between them writes
// nothing, so `#raw("…")` and "(1)" still meet (books/0001: a listing, a rule, its tag).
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
			result[index] = rstrip(piece) + ";"
		} else {
			result[index] = piece
		}
	}
	return result
}

func (e *exporter) styled(text string, style textStyle, link string) string {
	text = runSpaces.ReplaceAllString(text, " ")
	core := strip(text)
	if core == "" {
		return text
	}
	body := escapeNBSP(core)
	if style.mono {
		body = "#raw(" + typstString(core) + ")"
	} else if wrapped(style, link) {
		// A content block starts a line: "- ", "/ ", "1. " there would open a list or a term
		// (decision 154, found by the escaping fuzz).
		body = protectStart(body)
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
	// A citation number TeX set raised (script super) is a superscript.
	if style.super {
		body = "#super[" + body + "]"
	}
	if style.lang != "" {
		body = "#text(" + typstLanguage(style.lang) + ")[" + body + "]"
	}
	if style.color != "" {
		body = "#text(fill: rgb(" + typstString(style.color) + "))[" + body + "]"
	}
	if link != "" {
		if href := e.externalHref(link); href != "" {
			body = "#link(" + typstString(href) + ")[" + body + "]"
		}
	}
	return lead(text) + body + trail(text)
}

// wrapped: styled puts the text in a content block of its own.
func wrapped(style textStyle, link string) bool {
	return style.caps || style.italic || style.bold || style.underline || style.strike || style.super || style.lang != "" || style.color != "" || link != ""
}

// escapeNBSP: a no-break space is Typst's ~; everything else is escaped text.
func escapeNBSP(text string) string {
	parts := strings.Split(text, " ")
	for index, part := range parts {
		parts[index] = escape(part)
	}
	return strings.Join(parts, "~")
}

func (e *exporter) externalHref(link string) string {
	if e.externalHrefs == nil {
		e.externalHrefs = decodeExternalLinks(e.document)
	}
	return e.externalHrefs[link]
}

// mathRun: a URL the reading took for a formula (\url set in math mode) is the link it
// prints: its target, or the characters it shows.
func (e *exporter) mathRun(span *paperdoc.Span) string {
	shown := fold.Minus(strings.ReplaceAll(e.mathText(span), " ", ""))
	if !urlText.MatchString(shown) {
		return "$" + e.mathBody(e.node(reqStr(span.Node, "node"))) + "$"
	}
	href := shown
	if span.ExternalLink != nil {
		if found := e.externalHref(*span.ExternalLink); found != "" {
			href = found
		}
	}
	return "#link(" + typstString(href) + ")"
}

func (e *exporter) mathBody(node *paperdoc.Node) (body string) {
	defer e.lost(node.ID, &body)
	return e.math.convert(reqStr(node.MathML, "mathml"))
}

// lost is the rescue of a formula Typst math cannot express: a loss, and a placeholder.
func (e *exporter) lost(nodeID string, body *string) {
	recovered := recover()
	if recovered == nil {
		return
	}
	message, ok := recoverLoss(recovered)
	if !ok {
		panic(recovered)
	}
	e.losses = append(e.losses, Loss{Node: nodeID, Reason: message})
	*body = `"[formula]"`
}

// refMark: @label, marked where the reference ends.
func refMark(label string) string { return refStart + "@" + label + refEnd }

// terminateReferences: a reference followed by a character Typst would read as part of the
// label ("@fig:2We", "@key998") is written #ref(<label>) instead.
func terminateReferences(text string) string {
	var builder strings.Builder
	for {
		start := strings.Index(text, refStart+"@")
		if start < 0 {
			break
		}
		end := strings.Index(text[start+2:], refEnd)
		if end <= 0 {
			builder.WriteString(text[:start+2])
			text = text[start+2:]
			continue
		}
		label := text[start+2 : start+2+end]
		rest := text[start+2+end+1:]
		builder.WriteString(text[:start])
		if continues(rest) {
			builder.WriteString("#ref(<" + label + ">);")
		} else {
			builder.WriteString("@" + label)
		}
		text = rest
	}
	builder.WriteString(text)
	return builder.String()
}

// continues is (?=([\p{L}\p{N}_-]|[.:][\p{L}\p{N}_])).
func continues(rest string) bool {
	runes := []rune(rest)
	if len(runes) == 0 {
		return false
	}
	if letterOrNumber(runes[0]) || runes[0] == '_' || runes[0] == '-' {
		return true
	}
	return (runes[0] == '.' || runes[0] == ':') && len(runes) > 1 && (letterOrNumber(runes[1]) || runes[1] == '_')
}

// reference: \ref prints the number; @label prints the same number when the target's
// numbering matches it, else the printed text links to the target.
func (e *exporter) reference(span *paperdoc.Span) string {
	text := reqStr(span.Text, "text")
	leading := lead(text)
	printed := strip(text)
	name := ptrText(span.Label)
	label, labelled := e.labels[name]
	placed := e.placedBefore[name]
	if span.Label == nil || !labelled || placed == "" {
		return leading + escape(printed)
	}
	if placed == anchor {
		return leading + "#link(<" + label + ">)[" + escape(printed) + "]"
	}
	shown, known := e.labelNumbers[name]
	return leading + e.numberedReference(name, label, printed, shown, known)
}

// linkedFormula: a formula set wholly inside a \hyperref text is part of that link, where the
// link's label is placed; elsewhere it stays as set.
func (e *exporter) linkedFormula(span *paperdoc.Span, formula string) string {
	if span.LinkLabel == nil {
		return formula
	}
	name := *span.LinkLabel
	label, labelled := e.labels[name]
	if !labelled || e.placedBefore[name] == "" {
		return formula
	}
	return "#link(<" + label + ">)[" + formula + "]"
}

func (e *exporter) numberedReference(name, label, printed, shown string, known bool) string {
	if known && e.equationLabels[name] {
		return equationReference(label, printed, shown)
	}
	// A thin space in the number (REVTeX's III\,B) may be lost from the reading.
	if known && strings.ReplaceAll(printed, " ", "") == strings.ReplaceAll(shown, " ", "") {
		return refMark(label)
	}
	if known && printed == "("+shown+")" {
		return "(" + refMark(label) + ")"
	}
	if known {
		supplement := regexp.MustCompile(`\A(.+?)[ ~]` + regexp.QuoteMeta(shown) + `\z`)
		if match := supplement.FindStringSubmatch(printed); match != nil {
			return "#ref(<" + label + ">, supplement: [" + escape(match[1]) + "])"
		}
	}
	e.frozen++
	return "#link(<" + label + ">)[" + escape(printed) + "]"
}

// citation: a citation call: its printed labels become @key references ([@a, @b] prints
// [1, 2]); a compressed range [2–8] keeps its form; an author-year call keeps its printed
// text. A formula in it (mnras's $et~al$) reads as its characters.
func (e *exporter) citation(group []*paperdoc.Span, callID string) string {
	var text strings.Builder
	for _, span := range group {
		if span.Type == "math" {
			text.WriteString(e.mathText(span))
		} else if span.Text != nil {
			text.WriteString(*span.Text)
		}
	}
	call, ok := e.citationCalls[callID]
	if !ok {
		return escape(text.String())
	}
	keys := call.keys
	authorYear := slices.ContainsFunc(keys, func(key string) bool {
		return e.placedBefore["cite:"+key] == anchor && !e.labelsMerged[key]
	})
	if !authorYear {
		return e.numberedCitation(text.String(), keys)
	}
	var markup strings.Builder
	for _, span := range group {
		if span.Type == "math" {
			// A formula in the label (ABC$^+$24a) prints as math: as emphasized text it is
			// no equation, and the model formula then pairs with nothing.
			markup.WriteString("$" + e.mathBody(e.node(reqStr(span.Node, "node"))) + "$")
		} else if span.Text != nil {
			markup.WriteString(escape(*span.Text))
		}
	}
	return e.authorYearCitation(text.String(), keys, markup.String())
}

type citationPosition struct {
	position int
	key      string
	printed  string
}

func (e *exporter) numberedCitation(text string, keys []string) string {
	brackets := !balanced(text)
	found := e.citationPositions(text, keys)
	slices.SortStableFunc(found, func(a, b citationPosition) int { return a.position - b.position })
	runes := []rune(text)
	cursor := 0
	var parts strings.Builder
	for _, entry := range found {
		parts.WriteString(escapeBrackets(string(runes[cursor:entry.position]), brackets))
		parts.WriteString(e.citationReference(entry.key, entry.printed))
		cursor = entry.position + size(entry.printed)
	}
	// Keys merged into one entry (REVTeX's \bibitem lists) share its printed label.
	missing := 0
	for _, key := range keys {
		label, ok := e.citationLabels[key]
		if !ok || !slices.ContainsFunc(found, func(entry citationPosition) bool { return entry.printed == label }) {
			missing++
		}
	}
	if !(dashes.MatchString(text) && missing < len(keys)) {
		e.unexpressed += missing
	}
	if cursor > len(runes) {
		cursor = len(runes)
	}
	parts.WriteString(escapeBrackets(string(runes[cursor:]), brackets))
	return parts.String()
}

// citationPositions: where each key's printed label stands, as a whole token: a sorting
// citation package prints the labels in its own order, and [12] does not contain [1].
func (e *exporter) citationPositions(text string, keys []string) []citationPosition {
	runes := []rune(text)
	taken := map[int]bool{}
	result := []citationPosition{}
	for _, key := range keys {
		printed, ok := e.citationLabels[key]
		if !ok {
			continue
		}
		for _, start := range tokenPositions(runes, []rune(printed)) {
			if !taken[start] {
				taken[start] = true
				result = append(result, citationPosition{start, key, printed})
				break
			}
		}
	}
	return result
}

// tokenPositions is text.scan(/(?<![\p{L}\p{N}])printed(?![\p{L}\p{N}])/) as start offsets.
func tokenPositions(text, token []rune) []int {
	positions := []int{}
	for at := 0; at <= len(text)-len(token); {
		matches := slices.Equal(text[at:at+len(token)], token) && (at == 0 || !letterOrNumber(text[at-1])) &&
			(at+len(token) == len(text) || !letterOrNumber(text[at+len(token)]))
		if !matches {
			at++
			continue
		}
		positions = append(positions, at)
		at += max(len(token), 1)
	}
	return positions
}

// balanced: [1, 2] with its brackets paired: they can stay literal.
func balanced(text string) bool {
	depth := 0
	for _, char := range text {
		if char == '[' {
			depth++
		}
		if char == ']' {
			depth--
		}
		if depth < 0 {
			return false
		}
	}
	return depth == 0
}

func (e *exporter) authorYearCitation(text string, keys []string, markup string) string {
	labels := []string{}
	for _, key := range keys {
		label, ok := e.labels["cite:"+key]
		if ok && e.placedBefore["cite:"+key] != "" {
			labels = append(labels, "<"+label+">")
		}
	}
	if len(labels) == 0 {
		return markup
	}
	return lead(text) + "#citeas(" + strings.Join(labels, ", ") + ")[" + strip(markup) + "]"
}

// citationReference: @key for an item's own key; a key merged into another item links to it
// with its label.
func (e *exporter) citationReference(key, printed string) string {
	if cite, ok := e.styledCitation(key); ok {
		return cite
	}
	label, ok := e.labels["cite:"+key]
	placed := e.placedBefore["cite:"+key]
	if !ok || placed == "" {
		return escape(printed)
	}
	if placed == anchor {
		return "#link(<" + label + ">)[" + escape(printed) + "]"
	}
	return refMark(label)
}

// notePrinted is the mark a note printed.
func notePrinted(note *paperdoc.Node) string {
	// A mark LaTeX left as code (amsart's title notes print \@thefnmark) prints no mark.
	printed := ptrText(note.Number)
	// A margin note (\marginpar, the number "marginpar") has no mark either.
	if strings.Contains(printed, `\`) || printed == "marginpar" {
		printed = ""
	}
	return printed
}

// footnote: a footnote is set where it is called; a second call refers to the first.
func (e *exporter) footnote(note *paperdoc.Node) string {
	id := note.ID
	if label, ok := e.footnoteLabels[id]; ok {
		return "#footnote(<" + label + ">)"
	}
	e.footnotesWritten[id] = true
	directive, planned := e.noteDirectives[id]
	if !planned {
		directive = e.footnotes.next(notePrinted(note))
	}
	update := ""
	if directive.update != nil {
		update = "#counter(footnote).update(" + directive.update.String() + ")"
	}
	label := e.footnoteLabel(note)
	call, head, entry := e.footnoteHead(note, directive, label != "")
	e.noteDepth++
	defer func() { e.noteDepth-- }()
	body := e.nested(func() string {
		parts := []string{}
		for _, child := range note.Children {
			if output := e.renderNode(child); output != "" {
				parts = append(parts, output)
			}
		}
		return strings.Join(parts, " #parbreak() ")
	})
	return update + call + head + "[" + entry + strip(body) + "]" + label
}

// footnoteLabel: a \label in a footnote names the footnote (\ref prints its number): it
// labels the element. A footnote called again needs a label too.
func (e *exporter) footnoteLabel(note *paperdoc.Node) string {
	id := note.ID
	name := ""
	e.walk(id, func(inner *paperdoc.Node) {
		if name == "" && inner.ID != id {
			name = e.ownLabel(inner)
		}
	})
	if name != "" {
		number := ptrText(note.Number)
		e.claimedLabels[name] = true
		e.labelNumbers[name] = number
		e.footnoteLabels[id] = e.labels[name]
		return e.labelSuffix(name, true, &number)
	}
	if noteCallsiteCount(note) <= 1 {
		return ""
	}
	label := "fn-" + strconv.Itoa(len(e.footnoteLabels)+1)
	e.footnoteLabels[id] = label
	return " <" + label + ">"
}

// textWidthPt is the default A4 page's text width (595.276pt with 2.5cm margins), used
// for a document with no derived page setup (pagesetup.go). An image LaTeX set wider
// than the containing width (width=\textwidth of a wider class, a wide float) would run
// into the Typst margin; it is set to the containing block's width instead, as LaTeX set
// it to \linewidth.
const textWidthPt = 453.54

// imageWidthPt is an image's recorded width in points, the width image() sets it at
// fitted to the text width.
func (e *exporter) imageWidthPt(span *paperdoc.Span) float64 {
	width := rubyRound(geometry.SPToBP(float64(reqInt(span.WidthSP, "width_sp"))))
	return min(width, e.textWidthPtValue())
}

func (e *exporter) image(span *paperdoc.Span) string {
	width := rubyRound(geometry.SPToBP(float64(reqInt(span.WidthSP, "width_sp"))))
	formatted, err := canonjson.Marshal(width)
	if err != nil {
		fail("%v", err)
	}
	widthArg := string(formatted) + "pt"
	if width > e.textWidthPtValue() {
		widthArg = "100%"
	}
	alt := ""
	if span.Alt != nil && strings.TrimSpace(*span.Alt) != "" {
		alt = ", alt: " + typstString(*span.Alt)
	}
	image := "#image(" + typstString(e.imagePrefix+e.materializeImageFile(span)) + ", width: " + widthArg + alt + ")"
	// A long description (decision 110) follows the figure's block as text of its own.
	if span.LongDescription != nil && strings.TrimSpace(*span.LongDescription) != "" && alt != "" {
		if text := "#block[#emph[Description of the figure:] #text(" + typstString(*span.LongDescription) + ")]"; !slices.Contains(e.longDescriptions, text) {
			e.longDescriptions = append(e.longDescriptions, text)
		}
	}
	// The ORCID logo is its link.
	if span.ExternalLink != nil {
		return "#link(" + typstString(e.strictExternalHref(span)) + ")[" + image + "]"
	}
	return image
}

var hundred = 100.0

// rubyRound is Float#round(2) (round half up, as Ruby's round_half_up corrects the
// scaled value): every caller rounds to two digits.
func rubyRound(number float64) float64 {
	if number == 0 {
		return number
	}
	scale := hundred
	scaled := number * scale
	rounded := math.Round(scaled)
	if number > 0 {
		if (rounded+0.5)/scale <= number {
			rounded++
		}
	} else if (rounded-0.5)/scale >= number {
		rounded--
	}
	return rounded / scale
}

// typstLanguage is a BCP 47 tag as Typst's text arguments: the language, and the region when the
// tag names one (de-AT is lang: "de", region: "AT").
func typstLanguage(tag string) string {
	parts := strings.Split(tag, "-")
	arguments := "lang: " + typstString(parts[0])
	for _, part := range parts[1:] {
		if len(part) == 2 {
			return arguments + ", region: " + typstString(part)
		}
	}
	return arguments
}

// equationReference: a reference to a numbered display. The numbering's own parentheses are left off the
// printed reference (relatex-setup), so \ref's "1.3" is the reference alone and \eqref's "(1.3)" sets the
// parentheses around it: the printed text is LaTeX's, never "((1.3))". A tag that is the whole printed
// number ("(15a)") is read without its parentheses the same way.
func equationReference(label, printed, shown string) string {
	bare := strings.TrimSuffix(strings.TrimPrefix(shown, "("), ")")
	if strings.ReplaceAll(printed, " ", "") == strings.ReplaceAll(bare, " ", "") {
		return refMark(label)
	}
	if printed == "("+bare+")" {
		return "(" + refMark(label) + ")"
	}
	return "#link(<" + label + ">)[" + escape(printed) + "]"
}
