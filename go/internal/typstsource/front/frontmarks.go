package front

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// Author marks (frontmarks.go, split from front.go): the printed marks and called notes read
// after each author's name in the author blocks, and how they render.

// markPart: one printed mark: a text token, or the math span the model set it in (kept, so the
// mark prints as the same formula).
type markPart struct {
	text string
	span *paperdoc.Span
	// scaled: read raised from the layout's script run, whose glyphs LaTeX prints smaller (not a
	// font's superscript glyph): it prints as raised, shrunk letters (superOpen).
	scaled bool
}

// markItem: one piece of an author block in reading order, for reading the marks after a name.
type markItem struct {
	kind     string // "text", "image", "math", "note", "break"
	text     string
	super    bool
	roleMark bool
	span     *paperdoc.Span
	note     *paperdoc.Node
}

// isRoleMark reports whether span references a math node stamped role_mark: true by the collector.
func isRoleMark(ctx *core.Ctx, span *paperdoc.Span) bool {
	if span == nil || span.Type != "math" || span.Node == nil {
		return false
	}
	node := ctx.Node(*span.Node)
	return node != nil && node.RoleMark
}

// authorPart: one recorded piece after an author's name in printed order: a mark, an inline
// image (an ORCID iD icon) or a called note.
type authorPart struct {
	kind  string // "mark", "image", "note"
	mark  markPart
	image *paperdoc.Span
	note  *paperdoc.Node
}

// authorItems: the author blocks' spans in reading order, a break between blocks.
func authorItems(ctx *core.Ctx) []markItem {
	items := []markItem{}
	for _, id := range fm(ctx).authorBlocks {
		for _, span := range markup.BlockSpans(ctx.Node(id)) {
			switch span.Type {
			case "text", "symbol":
				items = append(items, markItem{kind: "text", text: strtext.PtrText(span.Text), super: strtext.PtrText(span.Script) == "super"})
			case "image":
				items = append(items, markItem{kind: "image", span: span})
			case "math":
				items = append(items, markItem{kind: "math", text: ctx.MathText(span), roleMark: isRoleMark(ctx, span), span: span})
			case "note_reference":
				items = append(items, markItem{kind: "note", note: ctx.Node(markup.ReqStr(span.Target, "target"))})
			default:
				items = append(items, markItem{kind: "break"})
			}
		}
		items = append(items, markItem{kind: "break"})
	}
	return items
}

// indexAuthorMarks: each author's printed marks and called notes, read in order: an author's
// name is searched after the previous author's, so a block listing several names serves all.
func indexAuthorMarks(ctx *core.Ctx) {
	items := authorItems(ctx)
	// In the shared-list form a mark right before an affiliation's text labels that affiliation,
	// not the name before it (the last author's name stands next to the list's first mark).
	affixes := []string{}
	if !fm(ctx).perAuthor {
		for _, author := range fm(ctx).authors {
			for _, affiliation := range author.Affiliations {
				if text := markup.ComparableText(affiliation); text != "" && !isAuthorName(ctx, affiliation) {
					affixes = append(affixes, text)
				}
			}
		}
	}
	from := 0
	scripts := authorScriptRuns(ctx)
	for index := range fm(ctx).authors {
		parts, end := readMarks(items, markup.ComparableText(fm(ctx).authors[index].Name), from, affixes, scripts[index])
		author := &fm(ctx).authors[index]
		author.parts = parts
		author.notes = nil
		for _, part := range parts {
			if part.kind == "note" {
				author.notes = append(author.notes, part.note)
			}
		}
		if end >= 0 {
			from = end
		}
	}
}

// readMarks finds the name in the items (from the item index `from` on) and reads what the model
// printed right after it: marks (digits and symbols, letters only where raised or in math) and the
// notes it calls, up to the first text of words. A letter is raised where the model set it as a
// superscript or the layout printed it in the script run fused after this name (script, see
// authorScriptRuns). It returns the item index to continue from, or -1 when the name is not
// found: no marks then.
func readMarks(items []markItem, name string, from int, affixes []string, script string) (parts []authorPart, end int) {
	if name == "" {
		return nil, -1
	}
	flat := ""
	starts := []int{}
	for _, item := range items {
		starts = append(starts, len(flat))
		if item.kind == "text" && item.text != "" {
			flat += markup.ComparableText(item.text)
		}
	}
	base := 0
	if from < len(starts) {
		base = starts[from]
	}
	at := strings.Index(flat[base:], name)
	if at < 0 {
		return nil, -1
	}
	last := base + at + len(name)
	index := itemEndingAt(items, starts, last)
	if index < 0 {
		return nil, -1
	}
	rest := restAfter(items[index].text, last-starts[index])
	parts = marksOf(items[index+1:], rest, affixes, &script)
	return parts, index + 1
}

// itemEndingAt: the text item whose comparable text ends the name at byte `last` of the joined text.
func itemEndingAt(items []markItem, starts []int, last int) int {
	for index, item := range items {
		if item.kind != "text" || markup.ComparableText(item.text) == "" {
			continue
		}
		if starts[index] < last && last <= starts[index]+len(markup.ComparableText(item.text)) {
			return index
		}
	}
	return -1
}

// restAfter: the raw text after the first `count` comparable bytes of text.
func restAfter(text string, count int) string {
	seen := 0
	for position, char := range text {
		if seen >= count {
			return text[position:]
		}
		if strtext.LetterOrNumber(char) {
			seen += len(markup.ComparableText(string(char)))
		}
	}
	return ""
}

// marksOf: the marks, inline images and called notes in rest (the unread text of the name's own
// span) and in the items after it, in recorded order, until the first piece of ordinary text. A
// mark directly before an affiliation's text labels that affiliation (affixes), not this name,
// and stops the reading.
func marksOf(items []markItem, rest string, affixes []string, script *string) (parts []authorPart) {
	if strtext.Strip(rest) != "" {
		scaled := recordedRaised(script, rest)
		tokens, ok := markTokens(rest, scaled)
		if !ok || textStartsAffiliation(items, affixes) {
			return nil
		}
		parts = appendMarkParts(parts, tokens, scaled)
	}
	for index, item := range items {
		var stop bool
		parts, stop = collectMark(item, items[index+1:], affixes, parts, script)
		if stop {
			return parts
		}
	}
	return parts
}

// appendMarkParts: mark tokens appended as author parts, scaled when read from the layout's
// script run.
func appendMarkParts(parts []authorPart, tokens []string, scaled bool) []authorPart {
	for _, token := range tokens {
		parts = append(parts, authorPart{kind: "mark", mark: markPart{text: token, scaled: scaled}})
	}
	return parts
}

// collectMark: one item after a name as a mark, inline image or called note; stop when the
// reading ends: ordinary text, a break, or a mark that labels a following affiliation.
func collectMark(item markItem, rest []markItem, affixes []string, parts []authorPart, script *string) ([]authorPart, bool) {
	switch item.kind {
	case "note":
		return append(parts, authorPart{kind: "note", note: item.note}), false
	case "image":
		if item.span == nil {
			return parts, false
		}
		return append(parts, authorPart{kind: "image", image: item.span}), false
	case "math":
		if !item.roleMark && len(mathMarks(item.text)) == 0 && !isOrcidMark(item.text) {
			return parts, false
		}
		if textStartsAffiliation(rest, affixes) {
			return parts, true
		}
		return append(parts, authorPart{kind: "mark", mark: markPart{text: strtext.Strip(item.text), span: item.span}}), false
	case "text":
		if strtext.Strip(item.text) == "" || strtext.Strip(item.text) == "," {
			return parts, false
		}
		scaled := !item.super && recordedRaised(script, item.text)
		tokens, ok := markTokens(item.text, item.super || scaled)
		if !ok || textStartsAffiliation(rest, affixes) {
			return parts, true
		}
		return appendMarkParts(parts, tokens, scaled), false
	default:
		return parts, true
	}
}

// textStartsAffiliation: the next text item (past blanks, commas and called notes) starts with
// one of the affiliations.
func textStartsAffiliation(items []markItem, affixes []string) bool {
	for _, item := range items {
		switch item.kind {
		case "text":
			if strtext.Strip(item.text) == "" || strtext.Strip(item.text) == "," {
				continue
			}
			flat := markup.ComparableText(item.text)
			for _, affix := range affixes {
				if strings.HasPrefix(flat, affix) {
					return true
				}
			}
			return false
		case "note":
			continue
		default:
			return false
		}
	}
	return false
}

// authorScriptRuns: for each author, the script glyphs the page-1 layout prints fused right
// after the name's last word, as comparable text ("Changa,∗," prints "a,∗" raised after
// "Chang": "a"); "" where the layout records none. The authors are read in order, each from
// the word after the previous author's, the whole name read as consecutive words (wordsRead).
func authorScriptRuns(ctx *core.Ctx) []string {
	runs := make([]string, len(fm(ctx).authors))
	words := ctx.Doc.FirstWords
	from := 0
	for index, author := range fm(ctx).authors {
		tokens := strings.Fields(author.Name)
		if len(tokens) == 0 {
			continue
		}
		last := markup.ComparableText(tokens[len(tokens)-1])
		for at := from; at < len(words) && last != ""; at++ {
			if !wordsRead(words, at, tokens[:len(tokens)-1]) {
				continue
			}
			if script, ok := scriptAfter(words[at].Runs(), last); ok {
				runs[index], from = script, at+1
				break
			}
		}
	}
	return runs
}

// wordsRead: the words right before index at read as the name's first tokens, whole: the run after
// the surname is this author's only where the whole name stands (two Wangs keep their own marks).
func wordsRead(words []pagesetup.LayoutWord, at int, tokens []string) bool {
	if at < len(tokens) {
		return false
	}
	for offset, token := range tokens {
		if markup.ComparableText(words[at-len(tokens)+offset].Text) != markup.ComparableText(token) {
			return false
		}
	}
	return true
}

// scriptAfter: the script run a word prints right after its full-size run that is the whole
// token (a name "Li" never reads in "Lina").
func scriptAfter(runs []pagesetup.GlyphRun, token string) (string, bool) {
	for at := 0; at+1 < len(runs); at++ {
		if !runs[at].Script && runs[at+1].Script && markup.ComparableText(runs[at].Text) == token {
			return markup.ComparableText(runs[at+1].Text), true
		}
	}
	return "", false
}

// recordedRaised: the text is the next piece of the script run recorded after this name; the
// piece is consumed, so each mark is read raised once, in printed order.
func recordedRaised(script *string, text string) bool {
	flat := markup.ComparableText(text)
	if flat == "" || !strings.HasPrefix(*script, flat) {
		return false
	}
	*script = (*script)[len(flat):]
	return true
}

func appendTokens(marks []markPart, tokens []string) []markPart {
	for _, token := range tokens {
		marks = append(marks, markPart{text: token})
	}
	return marks
}

// authorMarks: an author's printed marks, in recorded order, for plain measuring.
func authorMarks(author AuthorInfo) []markPart {
	marks := []markPart{}
	for _, part := range author.parts {
		if part.kind == "mark" {
			marks = append(marks, part.mark)
		}
	}
	return marks
}

// renderAuthorParts: an author's recorded marks, inline images and notes in the order printed:
// consecutive marks share one superscript; an image prints through the writer's inline image
// path; a note as its footnote. Line groups box the marks at zero height so a raised mark does
// not raise the line above its recorded pitch.
func renderAuthorParts(ctx *core.Ctx, env core.Env, parts []authorPart, boxedMarks bool) string {
	var out strings.Builder
	for index := 0; index < len(parts); {
		part := parts[index]
		switch part.kind {
		case "mark":
			marks := []markPart{}
			for index < len(parts) && parts[index].kind == "mark" {
				marks = append(marks, parts[index].mark)
				index++
			}
			rendered := superOpen(marks) + renderMarks(ctx, env, marks) + "]"
			if boxedMarks {
				rendered = "#box(height: 0pt, clip: false)[" + rendered + "]"
			}
			out.WriteString(rendered)
		case "image":
			if part.image != nil && part.image.WidthSP != nil {
				out.WriteString(authorImage(ctx, env, part.image))
			}
			index++
		case "note":
			out.WriteString(ctx.Renderer().Footnote(ctx, part.note, env))
			index++
		default:
			index++
		}
	}
	return out.String()
}

// authorImage: one recorded inline image in an author line, rendered by the writer's inline
// image path (text-width fit, placement scaling, recorded height and baseline, link when the
// model records one). A zero-output trailing symbol keeps the image among other spans so that
// path boxes it instead of setting a sole image as a block of its own. The zero-height outer
// box gives the image its width in the line without adding its height to the line's height:
// an author line with icons keeps the recorded line pitch (a 9pt icon otherwise raises a 12.4pt
// line to 14.8pt and shifts the body, e.g. papers2/0351 Table 2 across a page break).
func authorImage(ctx *core.Ctx, env core.Env, image *paperdoc.Span) string {
	rendered := ctx.Renderer().Inline(ctx, []*paperdoc.Span{image, {Type: "symbol"}}, "", 0, env)
	width := strtext.FormatPoints(ctx.ImageWidthPt(image))
	offset := ""
	if image.DepthSP != nil && *image.DepthSP != 0 {
		offset = ", dy: " + strtext.FormatPoints(authorImageDepth(ctx, image))
	}
	return "#box(width: " + width + ", height: 0pt)[#place(bottom + left" + offset + ")[" + rendered + "]]"
}

// authorImageDepth: the image's recorded depth scaled as the writer's inline image scales it
// (typstinline.inlineImageSize): #place(bottom + left) anchors the bottom of the placed box,
// so a nonzero depth moves the image down to its recorded baseline.
func authorImageDepth(ctx *core.Ctx, image *paperdoc.Span) float64 {
	if image.WidthSP == nil {
		return 0
	}
	recorded := geometry.SPToBP(float64(*image.WidthSP))
	displayed := min(recorded, ctx.TextWidthPt())
	base := recorded
	if image.Placement != nil {
		if original, ok := canonjson.AsNumber(image.Placement["width_sp"]); ok && original > 0 {
			base = geometry.SPToBP(original)
		}
	}
	scale := 1.0
	if base > 0 {
		scale = displayed / base
	}
	return strtext.RubyRound(geometry.SPToBP(float64(*image.DepthSP)) * scale)
}

// renderMarks: the marks as Typst content, comma-joined: a math mark as its own formula.
func renderMarks(ctx *core.Ctx, env core.Env, parts []markPart) string {
	rendered := make([]string, len(parts))
	for index, part := range parts {
		if part.span != nil {
			rendered[index] = scriptFormula(strtext.Strip(ctx.Renderer().Inline(ctx, []*paperdoc.Span{part.span}, "", 0, env)))
		} else {
			rendered[index] = strtext.Escape(part.text)
		}
	}
	return strings.Join(rendered, ",")
}

// scriptFormula: a mark formula as a superscript of an empty base. Typst's super raises and
// shrinks text only: an equation inside it keeps the text size on the baseline (a full-size ∗
// beside a raised a, papers3/0570), so the formula takes its own script size and raise, as
// LaTeX's ${}^{*}$ prints. A formula already a script of an empty base is left as it is, and so
// is one that is only quoted text, which super raises and shrinks as text (wrapped, it would
// rise twice: probed in Typst 0.15.1). A formula wrapped in a #link(...) or #text(...) block
// (a hyperref-linked or coloured mark) keeps its wrapper and transforms the formula inside.
func scriptFormula(rendered string) string {
	if open, inner, ok := formulaWrapper(rendered); ok {
		return open + scriptFormula(inner) + "]"
	}
	body, ok := strings.CutPrefix(rendered, "$")
	body, closed := strings.CutSuffix(body, "$")
	body = strings.TrimSpace(body)
	if !ok || !closed || strings.HasPrefix(body, `""^`) || quotedText.MatchString(body) {
		return rendered
	}
	return `$""^(` + body + `)$`
}

// formulaWrapper: a formula wrapped by the writer in a #link(...) or #text(...) content
// block: the opening through its bracket, and the content the closing bracket holds.
func formulaWrapper(rendered string) (open, inner string, ok bool) {
	if !strings.HasPrefix(rendered, "#link(") && !strings.HasPrefix(rendered, "#text(") {
		return "", "", false
	}
	closeIndex, found := wrapperArgsEnd(rendered)
	if !found || closeIndex+2 >= len(rendered) || rendered[closeIndex+1] != '[' || rendered[len(rendered)-1] != ']' {
		return "", "", false
	}
	return rendered[:closeIndex+2], rendered[closeIndex+2 : len(rendered)-1], true
}

// wrapperArgsEnd: the index of the parenthesis closing a wrapper's argument list.
func wrapperArgsEnd(rendered string) (int, bool) {
	depth := 0
	quoted, escaped := false, false
	for index := 0; index < len(rendered); index++ {
		char := rendered[index]
		if quoted {
			switch {
			case escaped:
				escaped = false
			case char == '\\':
				escaped = true
			case char == '"':
				quoted = false
			}
			continue
		}
		switch char {
		case '"':
			quoted = true
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return 0, false
			}
			if depth == 0 {
				return index, true
			}
		}
	}
	return 0, false
}

// quotedText: a formula body that is one quoted string ("1,2", "∗").
var quotedText = regexp.MustCompile(`\A"[^"]*"\z`)

// markSymbols: the symbols classes print as author marks.
const markSymbols = "*∗†‡§¶#⋆★✉•●"

// markTokens: the marks of a text piece: its comma- or space-separated tokens of up to three
// characters, each digits or mark symbols (letters too when the piece is raised). Not a mark piece
// (ordinary words) reports false.
func markTokens(text string, raised bool) ([]string, bool) {
	tokens := []string{}
	for _, token := range strings.FieldsFunc(text, func(char rune) bool { return char == ',' || strtext.IsSpace(char) }) {
		if len([]rune(token)) > 3 || !markToken(token, raised) {
			return nil, false
		}
		tokens = append(tokens, token)
	}
	return tokens, true
}

func markToken(token string, raised bool) bool {
	for _, char := range token {
		if !unicode.IsDigit(char) && !strings.ContainsRune(markSymbols, char) && !(raised && unicode.IsLetter(char)) {
			return false
		}
	}
	return true
}

// orcidMark: a math span holding an ORCID iD ("[0000−0003−1180−2159]", llncs \orcidID,
// papers3/0812): longer than a mark token, yet the mark the model printed after the name.
var orcidMarkPattern = regexp.MustCompile(`\A[\[(]?\d{4}[-−]\d{4}[-−]\d{4}[-−][0-9Xx]{4}[\])]?\z`)

func isOrcidMark(text string) bool {
	return orcidMarkPattern.MatchString(strings.ReplaceAll(strtext.Strip(text), " ", ""))
}

// mathMarks: a math span after a name is a mark; its tokens (up to three characters each).
func mathMarks(text string) []string {
	tokens := []string{}
	for _, token := range strings.FieldsFunc(text, func(char rune) bool { return char == ',' || strtext.IsSpace(char) }) {
		if len([]rune(token)) <= 3 {
			tokens = append(tokens, token)
		}
	}
	return tokens
}

// appendScaled: the tokens as marks, scaled when read from the layout's script run.
func appendScaled(marks []markPart, tokens []string, scaled bool) []markPart {
	for _, token := range tokens {
		marks = append(marks, markPart{text: token, scaled: scaled})
	}
	return marks
}

// superOpen: the superscript opening the marks print in. The layout records a mark read from its
// script run at a smaller size on a raised baseline ("Lanskyb,": b at 7pt beside 10pt, papers3/0570),
// so it prints as raised, shrunk letters (typographic: false), not the font's superscript glyph
// at the text's own size.
func superOpen(marks []markPart) string {
	for _, mark := range marks {
		if mark.scaled {
			return "#super(typographic: false)["
		}
	}
	return "#super["
}
