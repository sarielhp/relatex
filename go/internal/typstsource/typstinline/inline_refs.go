package typstinline

import (
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/fold"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/typstsource/bibliography"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/footnotes"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/typsttables"
)

// Math runs, references, citations, footnotes, images and external links for inline rendering.

// MathRun is the link a URL the reading took for a formula (\url set in math mode) prints:
// its target, or the characters it shows.
func MathRun(ctx *core.Ctx, span *paperdoc.Span) string {
	shown := fold.Minus(strings.ReplaceAll(ctx.MathText(span), " ", ""))
	if !markup.URLText.MatchString(shown) {
		node := ctx.Node(markup.ReqStr(span.Node, "node"))
		if strtext.PtrText(span.Decoration) == "strike" {
			return "#ltd-struck($" + mathBody(ctx, node) + "$)"
		}
		return brokenAsPrinted(ctx.Page.Printed.Glyphs(node.ID), mathBody(ctx, node))
	}
	href := shown
	if span.ExternalLink != nil {
		if found := ctx.ExternalHref(*span.ExternalLink); found != "" {
			href = found
		}
	}
	return "#link(" + strtext.TypstString(href) + ")"
}

func mathBody(ctx *core.Ctx, node *paperdoc.Node) (body string) {
	defer ctx.Lost(node.ID, &body)
	return ctx.Math.ConvertInLine(markup.ReqStr(node.MathML, "mathml"))
}

// RefMark is @label, marked where the reference ends.
func RefMark(label string) string { return refStart + "@" + label + refEnd }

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

// continues tells whether Typst would read the first characters of rest as more of a label: a letter, a digit, "_" or "-", also behind
// points and colons ("@a::2"). It looks at no more than these: a paragraph may have a thousand references.
func continues(rest string) bool {
	next, _ := utf8.DecodeRuneInString(strings.TrimLeft(rest, ".:"))
	return next != utf8.RuneError && (strtext.LetterOrNumber(next) || next == '_' || next == '-')
}

// Reference is a reference span: \ref prints the number; @label prints the same number when the
// target's numbering matches it, else the printed text links to the target.
func Reference(ctx *core.Ctx, span *paperdoc.Span) string {
	text := markup.ReqStr(span.Text, "text")
	leading := strtext.Lead(text)
	printed := strtext.Strip(text)
	name := strtext.PtrText(span.Label)
	label, labelled := ctx.LabelReader().Lookup(name)
	placed := ctx.LabelReader().Before(name)
	if span.Label == nil || !labelled || placed == "" {
		return leading + strtext.Escape(printed)
	}
	if placed == markup.Anchor {
		return leading + "#link(<" + label + ">)[" + strtext.Escape(printed) + "]"
	}
	shown, known := ctx.LabelReader().Number(name)
	return leading + numberedReference(ctx, name, label, printed, shown, known)
}

// LinkedFormula is a formula set wholly inside a \hyperref text: it is part of that link,
// where the link's label is placed; elsewhere it stays as set. One inside an \href leads to its address.
func LinkedFormula(ctx *core.Ctx, span *paperdoc.Span, formula string) string {
	if span.ExternalLink != nil && strings.HasPrefix(formula, "$") {
		if href := ctx.ExternalHref(*span.ExternalLink); href != "" {
			return "#link(" + strtext.TypstString(href) + ")[" + formula + "]"
		}
	}
	if span.LinkLabel == nil {
		return formula
	}
	name := *span.LinkLabel
	label, labelled := ctx.LabelReader().Lookup(name)
	if !labelled || ctx.LabelReader().Before(name) == "" {
		return formula
	}
	return "#link(<" + label + ">)[" + formula + "]"
}

func numberedReference(ctx *core.Ctx, name, label, printed, shown string, known bool) string {
	if known && ctx.LabelReader().Equation(name) {
		return equationReference(label, printed, shown)
	}
	// A thin space in the number (REVTeX's III\,B) may be lost from the reading.
	if known && strings.ReplaceAll(printed, " ", "") == strings.ReplaceAll(shown, " ", "") {
		return RefMark(label)
	}
	if known && printed == "("+shown+")" {
		return "(" + RefMark(label) + ")"
	}
	if known {
		supplement := regexp.MustCompile(`\A(.+?)[ ~]` + regexp.QuoteMeta(shown) + `\z`)
		if match := supplement.FindStringSubmatch(printed); match != nil {
			return "#ref(<" + label + ">, supplement: [" + strtext.Escape(match[1]) + "])"
		}
	}
	ctx.Losses.Freeze()
	return "#link(<" + label + ">)[" + strtext.Escape(printed) + "]"
}

// Citation is a citation call: its printed labels become @key references ([@a, @b] prints
// [1, 2]); a compressed range [2–8] keeps its form; an author-year call keeps its printed
// text. A formula in it (mnras's $et~al$) reads as its characters where a label is looked for.
func Citation(ctx *core.Ctx, group []*paperdoc.Span, callID string) string {
	var text strings.Builder
	for _, span := range group {
		if span.Type == "math" {
			text.WriteString(ctx.MathText(span))
		} else if span.Text != nil {
			text.WriteString(*span.Text)
		}
	}
	call, ok := ctx.Citations.Call(callID)
	if !ok {
		return strtext.Escape(text.String())
	}
	keys := call.Keys
	authorYear := slices.ContainsFunc(keys, func(key string) bool {
		return ctx.LabelReader().Before(core.CitationLabel(key)) == markup.Anchor && !ctx.LabelReader().Merged(key)
	})
	if !authorYear {
		return numberedCitation(ctx, text.String(), keys, citedFormulas(ctx, group), linkedRunes(ctx, group))
	}
	if linked := linkedCitation(ctx, group); linked != "" {
		return linked
	}
	var markupText strings.Builder
	for _, span := range group {
		markupText.WriteString(citedMarkup(ctx, span))
	}
	return authorYearCitation(ctx, text.String(), keys, markupText.String())
}

// raisedAsPrinted sets a citation call as a superscript when TeX raised all of its text (a journal's superscript
// numbers, papers/0077): the call's dashes and commas are raised with its numbers.
func raisedAsPrinted(group []*paperdoc.Span, citation string) string {
	raised := false
	for _, span := range group {
		if blankTextSpan(span) {
			continue
		}
		if strtext.PtrText(span.Script) != "super" {
			return citation
		}
		raised = true
	}
	if !raised {
		return citation
	}
	return strtext.Lead(citation) + "#super[" + strtext.Strip(citation) + "]" + strtext.Trail(citation)
}

type citationPosition struct {
	position int
	key      string
	printed  string
}

// citedFormula: a formula of a citation call as Typst math, and the runes of the call's text it reads as.
type citedFormula struct {
	start, end int
	markup     string
}

func citedFormulas(ctx *core.Ctx, group []*paperdoc.Span) []citedFormula {
	formulas := []citedFormula{}
	at := 0
	for _, span := range group {
		if span.Type != "math" {
			at += strtext.Size(strtext.PtrText(span.Text))
			continue
		}
		start := at
		at += strtext.Size(ctx.MathText(span))
		formulas = append(formulas, citedFormula{start, at, "$" + mathBody(ctx, ctx.Node(markup.ReqStr(span.Node, "node"))) + "$"})
	}
	return formulas
}

// citedText is the call's text from one rune to another; a formula that is no part of a label (the fraction of
// \cite[3$\frac12$.15]{G}, papers6/1114) prints as math.
func citedText(runes []rune, from, to int, formulas []citedFormula, brackets bool) string {
	var parts strings.Builder
	for _, formula := range formulas {
		if formula.start < from || formula.end > to || formula.start == formula.end {
			continue
		}
		parts.WriteString(strtext.EscapeBrackets(string(runes[from:formula.start]), brackets) + formula.markup)
		from = formula.end
	}
	parts.WriteString(strtext.EscapeBrackets(string(runes[from:to]), brackets))
	return parts.String()
}

func numberedCitation(ctx *core.Ctx, text string, keys []string, formulas []citedFormula, linked []string) string {
	brackets := !balanced(text)
	found := citationPositions(ctx, text, keys, linked)
	slices.SortStableFunc(found, func(a, b citationPosition) int { return a.position - b.position })
	runes := []rune(text)
	cursor := 0
	var parts strings.Builder
	for _, entry := range found {
		if entry.position < cursor {
			continue
		}
		parts.WriteString(citedText(runes, cursor, entry.position, formulas, brackets))
		parts.WriteString(citationReference(ctx, entry.key, entry.printed))
		cursor = entry.position + strtext.Size(entry.printed)
	}
	// Keys merged into one entry (REVTeX's \bibitem lists) share its printed label.
	missing := 0
	for _, key := range keys {
		label, ok := ctx.Citations.Label(key)
		if !ok || !slices.ContainsFunc(found, func(entry citationPosition) bool { return entry.printed == label }) {
			missing++
		}
	}
	if !(dashes.MatchString(text) && missing < len(keys)) {
		ctx.Losses.Unexpress(missing)
	}
	if cursor > len(runes) {
		cursor = len(runes)
	}
	parts.WriteString(citedText(runes, cursor, len(runes), formulas, brackets))
	return parts.String()
}

// citationPositions: where each key's printed label stands, as a whole token: a sorting
// citation package prints the labels in its own order, and [12] does not contain [1]. linked is the key each rune is a link
// to: the number in "see Table 1 in [1]" is no label.
func citationPositions(ctx *core.Ctx, text string, keys, linked []string) []citationPosition {
	runes := []rune(text)
	taken := map[int]bool{}
	result := []citationPosition{}
	for _, key := range keys {
		printed, ok := ctx.Citations.Label(key)
		if !ok {
			continue
		}
		tokenLen := strtext.Size(printed)
		for _, start := range linkedFirst(runes, tokenPositions(runes, []rune(printed)), linked, key) {
			if !rangeTaken(taken, start, tokenLen) {
				for offset := start; offset < start+tokenLen; offset++ {
					taken[offset] = true
				}
				result = append(result, citationPosition{start, key, printed})
				break
			}
		}
	}
	return result
}

func rangeTaken(taken map[int]bool, start, length int) bool {
	for offset := start; offset < start+length; offset++ {
		if taken[offset] {
			return true
		}
	}
	return false
}

// tokenPositions is text.scan(/(?<![\p{L}\p{N}])printed(?![\p{L}\p{N}])/) as start offsets.
func tokenPositions(text, token []rune) []int {
	positions := []int{}
	for at := 0; at <= len(text)-len(token); {
		matches := slices.Equal(text[at:at+len(token)], token) && (at == 0 || !strtext.LetterOrNumber(text[at-1])) &&
			(at+len(token) == len(text) || !strtext.LetterOrNumber(text[at+len(token)]))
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

func authorYearCitation(ctx *core.Ctx, text string, keys []string, markup string) string {
	labels := []string{}
	for _, key := range keys {
		label, ok := ctx.LabelReader().Lookup(core.CitationLabel(key))
		if ok && ctx.LabelReader().Before(core.CitationLabel(key)) != "" {
			labels = append(labels, "<"+label+">")
		}
	}
	if len(labels) == 0 {
		return markup
	}
	return strtext.Lead(text) + "#citeas(" + strings.Join(labels, ", ") + ")[" + strtext.Strip(markup) + "]"
}

// citationReference: @key for an item's own key; a key merged into another item links to it
// with its label.
func citationReference(ctx *core.Ctx, key, printed string) string {
	if cite, ok := bibliography.StyledCitation(ctx, key); ok {
		return cite
	}
	label, ok := ctx.LabelReader().Lookup(core.CitationLabel(key))
	placed := ctx.LabelReader().Before(core.CitationLabel(key))
	if !ok || placed == "" {
		return strtext.Escape(printed)
	}
	if placed == markup.Anchor {
		return "#link(<" + label + ">)[" + strtext.Escape(printed) + "]"
	}
	return RefMark(label)
}

// Footnote is a footnote set where it is called; a second call refers to the first.
func Footnote(ctx *core.Ctx, env core.Env, note *paperdoc.Node) string {
	id := note.ID
	if label, ok := ctx.NoteNumbers.Label(id); ok {
		call := footnotes.Call(ctx, env, note)
		if call == "" {
			return footnotes.Again(ctx, note, label)
		}
		// The reference would print the footnote's numbering as text (a "1" even with an
		// empty numbering), so the recorded mark formula stands linked to the note instead.
		return "#link(<" + label + ">)[" + call + "]"
	}
	ctx.Notes.Mark(id)
	env.Ground = "" // the note's text stands at the foot of the page
	if mark := core.PrintedMark(note); mark != "" && len(note.Children) == 0 && noteCallsiteCount(note) > 0 {
		// \footnotemark: its text, if any, is a note of its own (papers6/1236), and an entry here would be empty.
		return "#super[" + strtext.Escape(mark) + "]"
	}
	directive, planned := ctx.NoteNumbers.Directive(id)
	if !planned {
		directive = ctx.NoteNumbers.Plan(id, core.PrintedMark(note))
	}
	update, after := "", ""
	if directive.Update != nil {
		if directive.Update.Valid && directive.Update.Number.Sign() < 0 {
			// Typst's footnote counter is nonnegative: a mark before the first step (LaTeX's
			// counter at 0 prints "0") is a constant numbering. numbering.Series.Next plans
			// Update as the counter value before the element's own step (expected - 1); the
			// footnote steps the counter once, so it restores Update + 1 afterwards for the
			// notes that follow. The update(-1) itself encodes that convention; the matching
			// comment belongs in numbering.Series.Next (outside this change's paths).
			printed := core.PrintedMark(note)
			directive.Override = &printed
			after = "#counter(footnote).update(" + new(big.Int).Add(directive.Update.Number, big.NewInt(1)).String() + ")"
			directive.Update = nil
		} else {
			update = "#counter(footnote).update(" + directive.Update.String() + ")"
		}
	}
	call, head, entry, formulaMarked := footnotes.Head(ctx, env, note, directive)
	if env.UncalledNote {
		call, head, entry = footnotes.Uncalled(note, entry)
		env.UncalledNote = false
	}
	label := footnoteLabel(ctx, note, formulaMarked)
	floated := env.PageFloat && env.NoteDepth == 0
	env.NoteDepth++
	env.PageFloat = false
	body := ctx.ScopeNester().Nested(func() string {
		parts := []string{}
		for _, child := range note.Children {
			if output := ctx.Render(child, env); output != "" {
				parts = append(parts, output)
			}
		}
		return strings.Join(parts, " #parbreak() ")
	})
	if floated {
		name, suffix := floatNoteLabel(ctx, note, label)
		return call + floatNote(head, name, update+head+"["+entry+strtext.Strip(body)+"]"+suffix+after)
	}
	return update + call + head + "[" + entry + strtext.Strip(body) + "]" + label + after
}

// footnoteLabel: a \label in a footnote names the footnote (\ref prints its number): it
// labels the element. A footnote called again needs a label too. A formula-marked note's
// numbering is empty (the formula is its mark), so its label is an anchor and \ref links
// the printed number instead of reading an empty footnote numbering.
func footnoteLabel(ctx *core.Ctx, note *paperdoc.Node, formulaMarked bool) string {
	id := note.ID
	name := ""
	ctx.Walk(id, func(inner *paperdoc.Node) {
		if name == "" && inner.ID != id {
			name = ctx.LabelReader().Own(inner.ID)
		}
	})
	if name != "" {
		number := strtext.PtrText(note.Number)
		ctx.Labels.Claim(name)
		ctx.Labels.SetNumber(name, number)
		ctx.NoteNumbers.SetLabel(id, ctx.LabelReader().Typst(name))
		return ctx.LabelSuffix(name, !formulaMarked, &number)
	}
	if noteCallsiteCount(note) <= 1 {
		return ""
	}
	label := "fn-" + strconv.Itoa(ctx.NoteNumbers.LabelCount()+1)
	ctx.NoteNumbers.SetLabel(id, label)
	return " <" + label + ">"
}

// Image is an image span's markup, bare: a block image alone in its block stays as it is.
func Image(ctx *core.Ctx, span *paperdoc.Span) string {
	width := strtext.RubyRound(geometry.SPToBP(float64(typsttables.ReqInt(span.WidthSP, "width_sp"))))
	widthArg := pointArg(width)
	if width > ctx.TextWidthPt() {
		widthArg = "100%"
	}
	return imageMarkup(ctx, span, widthArg, "")
}

// pointArg formats a length in points as Typst markup.
func pointArg(value float64) string {
	formatted, err := canonjson.Marshal(value)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	return string(formatted) + "pt"
}

// imageMarkup: an image file with its width, height when given, alt text, link when one, and
// its long description (decision 110) registered to follow the figure's block; a framed picture stands in its frame.
func imageMarkup(ctx *core.Ctx, span *paperdoc.Span, widthArg, heightArg string) string {
	alt := ""
	if span.Alt != nil && strings.TrimSpace(*span.Alt) != "" {
		alt = ", alt: " + strtext.TypstString(*span.Alt)
	}
	height := ""
	if heightArg != "" {
		height = ", height: " + heightArg
	}
	size := "width: " + widthArg + height
	frame, framed := markup.FrameOf(span)
	if framed {
		widthArg = "100%"
		if height != "" {
			height = ", height: 100%"
		}
	}
	image := "#image(" + strtext.TypstString(imageFile(ctx, span)) + ", width: " + widthArg + height + alt + ")"
	if framed {
		image = frame.Around(size, image)
	}
	// A long description (decision 110) follows the figure's block as text of its own.
	if span.LongDescription != nil && strings.TrimSpace(*span.LongDescription) != "" && alt != "" {
		ctx.Descriptions.Add("#block[#emph[Description of the figure:] #text(" + strtext.TypstString(*span.LongDescription) + ")]")
	}
	// The ORCID logo is its link.
	if span.ExternalLink != nil {
		return "#link(" + strtext.TypstString(strictExternalHref(ctx, span)) + ")[" + image + "]"
	}
	return image
}

// inlineImageSpan reports whether the image at index sits among other spans of its block; a
// block whose only span is one image stays a block image.
func inlineImageSpan(spans []*paperdoc.Span, index int) bool {
	for at, span := range spans {
		if at == index || span == nil || blankTextSpan(span) {
			continue
		}
		return true
	}
	return false
}

// InlineImage is an image span in a line of text: a box with the image's recorded size and
// baseline, so Typst keeps it in the line instead of setting the bare image as a block. A
// span's height_sp is the whole canvas (height plus depth); depth_sp is the baseline depth
// inside it, so Typst sets the box height to height_sp and its baseline to depth_sp.
func InlineImage(ctx *core.Ctx, span *paperdoc.Span) string {
	displayed, scale := inlineImageSize(ctx, span)
	widthPt := strtext.RubyRound(displayed)
	args := "width: " + pointArg(widthPt)
	heightArg := ""
	if span.HeightSP != nil {
		heightPt := strtext.RubyRound(geometry.SPToBP(float64(*span.HeightSP)) * scale)
		heightArg = pointArg(heightPt)
		args += ", height: " + heightArg
	}
	if span.DepthSP != nil {
		depthPt := strtext.RubyRound(geometry.SPToBP(float64(*span.DepthSP)) * scale)
		args += ", baseline: " + pointArg(depthPt)
	}
	return "#box(" + args + ")[" + imageMarkup(ctx, span, pointArg(widthPt), heightArg) + "]"
}

// inlineImageSize: an image's displayed width in points (fitted to the text width) and how far
// its recorded height and depth scale with it: a panels construct's scaled span keeps its
// original width in its placement, so the recorded height scales with the displayed width.
func inlineImageSize(ctx *core.Ctx, span *paperdoc.Span) (float64, float64) {
	recorded := geometry.SPToBP(float64(typsttables.ReqInt(span.WidthSP, "width_sp")))
	displayed := min(recorded, ctx.TextWidthPt())
	base := recorded
	if span.Placement != nil {
		if original, ok := canonjson.AsNumber(span.Placement["width_sp"]); ok && original > 0 {
			base = geometry.SPToBP(original)
		}
	}
	scale := 1.0
	if base > 0 {
		scale = displayed / base
	}
	return displayed, scale
}

// equationReference: a reference to a numbered display. The numbering's own parentheses are left off the
// printed reference (relatex-setup), so \ref's "1.3" is the reference alone and \eqref's "(1.3)" sets the
// parentheses around it: the printed text is LaTeX's, never "((1.3))". A tag that is the whole printed
// number ("(15a)") is read without its parentheses the same way.
func equationReference(label, printed, shown string) string {
	bare := strings.TrimSuffix(strings.TrimPrefix(shown, "("), ")")
	if strings.ReplaceAll(printed, " ", "") == strings.ReplaceAll(bare, " ", "") {
		return RefMark(label)
	}
	if printed == "("+bare+")" {
		return "(" + RefMark(label) + ")"
	}
	return "#link(<" + label + ">)[" + strtext.Escape(printed) + "]"
}

func strictExternalHref(ctx *core.Ctx, span *paperdoc.Span) string {
	href := paperdoc.ExternalHrefDoc(ctx.Doc.Document, span)
	if text, ok := href.(string); ok {
		return text
	}
	stagefail.Fail("expected a string, got %T", href)
	return ""
}

func spanCitationID(span *paperdoc.Span) (string, bool) {
	if span == nil {
		return "", false
	}
	return markup.IntOrExtraString(span.Citation, span.Extra, "citation")
}

func noteCallsiteCount(note *paperdoc.Node) int {
	if note == nil {
		return 0
	}
	if note.HasNote {
		return len(note.Callsites)
	}
	callsites, _ := note.Extra["callsites"].([]any)
	return len(callsites)
}
