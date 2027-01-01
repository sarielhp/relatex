package theorems

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/ieeehead"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/numbering"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/slides"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// ---- theorems and proofs ----

// Theorem is a theorem environment: its head as a helper call and its body, or a beamer block.
func Theorem(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	if output, ok := beamerBlock(ctx, env, node); ok {
		return output
	}
	parts := ctx.ChildNodes(node)
	index := slices.IndexFunc(parts, func(part *paperdoc.Node) bool {
		_, ok := TheoremHead(ctx, env, node, headParagraph(ctx, part))
		return ok
	})
	if index < 0 {
		return ctx.Renderer().RenderNodes(ctx, node.Children, env)
	}
	first, rest := parts[index], parts[index+1:]
	lead := headParagraph(ctx, first)
	head, _ := TheoremHead(ctx, env, node, lead)
	head.stop = printedStop(markup.Marked(lead)[:head.end])
	if lead != first {
		// The head opens the first item of a list that opens the theorem: the list is the body, without the head.
		if theoremsOf(ctx).headSkips == nil {
			theoremsOf(ctx).headSkips = map[string]int{}
		}
		theoremsOf(ctx).headSkips[lead.ID] = head.skip
		first, rest = nil, parts[index:]
	} else if len(rest) > 0 && theoremTitleOnly(first, head) && leavesOutTitleBar(ctx, rest[0], first) {
		// A theme draws a theorem's title bar as a picture right after its title paragraph; the
		// picture owns the title paragraph's glyphs inside its box and shows the title again,
		// which the head printed, so it is not body content.
		rest = rest[1:]
	}
	label := elementLabel(ctx, node, head.number)
	// A run-in heading TeX set inside the theorem's first paragraph is printed before it.
	outputs := []string{}
	for _, part := range parts[:index] {
		if output := ctx.Render(part.ID, env); output != "" {
			outputs = append(outputs, output)
		}
	}
	outputs = append(outputs, theoremCall(ctx, env, node, first, rest, head, label))
	return strings.Join(outputs, "\n\n")
}

// beamerBlock renders a beamer block, without its title-bar picture when it follows the title the
// writer prints as the head.
func beamerBlock(ctx *core.Ctx, env core.Env, node *paperdoc.Node) (string, bool) {
	if node.Semantics == nil || node.Semantics.BeamerBlock == nil {
		return "", false
	}
	parts := ctx.ChildNodes(node)
	if len(parts) > 1 && blockTitlePrinted(node, parts[0]) &&
		leavesOutTitleBar(ctx, parts[1], parts[0]) {
		filtered := *node
		filtered.Children = slices.Concat(node.Children[:1], node.Children[2:])
		node = &filtered
	}
	return slides.BeamerBlock(ctx, env, node)
}

// blockTitlePrinted reports whether a block's title paragraph prints a title head.
func blockTitlePrinted(node *paperdoc.Node, part *paperdoc.Node) bool {
	return part.Type == "paragraph" && !markup.SemanticsUntitled(node.Semantics) &&
		strings.TrimSpace(markup.Marked(part)) != ""
}

// theoremTitleOnly reports whether the theorem's head paragraph carries the printed head alone:
// a title bar follows the recorded title/head node, never a whole first paragraph with body text.
func theoremTitleOnly(first *paperdoc.Node, head Head) bool {
	if first == nil {
		return false
	}
	text := markup.Marked(first)
	if head.end < 0 || head.end > len(text) {
		return false
	}
	return strings.TrimSpace(text[head.end:]) == ""
}

// leavesOutTitleBar reports whether a paragraph is a theme's title-bar picture directly after a
// printed title: a drawn image with no other content than white space beside it, not described
// as content, whose recorded picture box holds glyphs owned by the title paragraph. The picture
// is then recorded for the export's report as left out.
func leavesOutTitleBar(ctx *core.Ctx, part, titleNode *paperdoc.Node) bool {
	if part == nil || part.Type != "paragraph" {
		return false
	}
	var image *paperdoc.Span
	for _, span := range part.Content {
		switch {
		case span.Type == "text" && strings.TrimSpace(strtext.PtrText(span.Text)) == "":
		case span.Type == "image" && image == nil:
			image = span
		default:
			return false
		}
	}
	if image == nil || !titleBarImage(ctx, image, titleNode) {
		return false
	}
	state := theoremsOf(ctx)
	if state.titleBars == nil {
		state.titleBars = map[string]bool{}
	}
	state.titleBars[*image.ID] = true
	return true
}

// TitleBars is the image ids of the title bars left out, sorted: the title each shows is printed as its block's head.
func TitleBars(ctx *core.Ctx) []string { return slices.Sorted(maps.Keys(theoremsOf(ctx).titleBars)) }

// titleBarImage reports whether a span is a theme's title-bar picture: a PDF crop with no
// alternative text that is not explicitly non-decorative, whose recorded picture box holds
// glyphs owned by the title paragraph (their ink reaches down into the box from the baseline
// just above it).
func titleBarImage(ctx *core.Ctx, span *paperdoc.Span, titleNode *paperdoc.Node) bool {
	if titleNode == nil || span.Decorative != nil && !*span.Decorative {
		return false
	}
	if span.Alt != nil || span.LongDescription != nil || span.DescriptionDetails != nil {
		return false
	}
	if !strings.HasPrefix(strtext.PtrText(span.Source), "rendered/") {
		return false
	}
	if span.ID == nil {
		return false
	}
	printed := ctx.Page.Printed
	if printed == nil {
		return false
	}
	picture, ok := printed.Picture(*span.ID)
	if !ok {
		return false
	}
	descent := titleDescentBP(titleNode)
	for _, glyph := range printed.Glyphs(titleNode.ID) {
		if glyphInPicture(glyph, picture, descent) {
			return true
		}
	}
	return false
}

// glyphInPicture reports whether a glyph's ink lies in the picture's box on its page.
func glyphInPicture(glyph pagesetup.Glyph, picture pagesetup.Picture, descent float64) bool {
	if glyph.Page != picture.Page {
		return false
	}
	left, top, right, bottom := picture.Box[0], picture.Box[1], picture.Box[2], picture.Box[3]
	if glyph.X < left || glyph.X > right {
		return false
	}
	return glyph.Y <= bottom && glyph.Y+descent >= top
}

// titleDescentBP is how far a title glyph's ink extends below its baseline: the owners record
// the baseline origin, not the outline. LaTeX's sans-serif title fonts descend about a third
// of an em (LM Sans 12pt: 3.68 bp).
func titleDescentBP(titleNode *paperdoc.Node) float64 {
	size := 0.0
	for _, span := range titleNode.Content {
		if span == nil || span.Style == nil || span.Style.SizeSP == nil {
			continue
		}
		if pt := float64(*span.Style.SizeSP) / 65536; pt > size {
			size = pt
		}
	}
	if size == 0 {
		size = 10
	}
	return float64(0.35 * size)
}

func theoremCall(ctx *core.Ctx, env core.Env, node, first *paperdoc.Node, rest []*paperdoc.Node, head Head, label string) string {
	helper := theoremHelper(ctx, node, head)
	series := ctx.Counters.SeriesFor(helper.kind)
	environment := ""
	if node.Semantics != nil {
		environment = strtext.PtrText(node.Semantics.Environment)
	}
	isRestated := environment == "document" || (head.number != nil && series.Seen(*head.number))
	directive := numbering.SeriesDirective{}
	if head.number != nil && !isRestated {
		directive = series.Next(*head.number)
	}
	lines := theoremDirectives(ctx, helper, directive)
	if label != "" && head.number != nil {
		ctx.Labels.SetNumber(label, *head.number)
	}
	env.TheoremDepth++
	body := ctx.Scope.Nested(func() string {
		parts := []string{}
		if text := theoremTargets(ctx, env, node, first, head, label); text != "" {
			parts = append(parts, text)
		}
		for _, child := range rest {
			if output := ctx.Render(child.ID, env); output != "" {
				parts = append(parts, output)
			}
		}
		return strings.Join(parts, "\n\n")
	})
	suffix := ctx.LabelSuffix(label, head.number != nil, head.number)
	if directive.Override == nil && !ctx.Scope.TopLevel() && theoremsOf(ctx).switchedInside[helper.kind] {
		directive.Override = head.number
	}
	args := theoremArguments(head, directive, isRestated)
	if head.stop != helper.ends {
		args = append(args, strings.TrimPrefix(stopArgument("stop", head.stop), ", "))
	}
	if head.ornament > 0 {
		args = append(args, "mark: ["+headMark(ctx, env, first, head.ornament)+"]")
	}
	// A restatement that carries a label is referred to: it needs a numbering to be referred to.
	if isRestated && head.number != nil && strings.Contains(suffix, "<") {
		args = append(args, "referable: true")
	}
	call := "#" + helper.name
	if len(args) > 0 {
		call += "(" + strings.Join(args, ", ") + ")"
	}
	lines = append(lines, call+"["+body+"]"+suffix)
	return strings.Join(lines, "\n")
}

// headMark is the spans of the mark a head opens with, as Typst: the theorem writes the head's name and number
// itself, so the mark before them would be skipped with them (papers4/1021 lost every "▶").
func headMark(ctx *core.Ctx, env core.Env, first *paperdoc.Node, size int) string {
	return strtext.Strip(ctx.Inline(markup.TakeText(first.Content, size), first.ID, 0, env))
}

// theoremTargets: the theorem's and its head paragraph's link targets at the body's start.
func theoremTargets(ctx *core.Ctx, env core.Env, node, first *paperdoc.Node, head Head, label string) string {
	targets := ctx.Labels.Of(node.ID)
	if first != nil {
		targets = slices.Concat(targets, ctx.Labels.Of(first.ID))
	}
	text := ctx.Labels.AnchorsOf(targets, label)
	if first != nil {
		text = markup.JoinPresent(" ", text, strtext.Strip(ctx.Inline(first.Content, first.ID, head.skip, env)))
	}
	return text
}

func theoremArguments(head Head, directive numbering.SeriesDirective, isRestated bool) []string {
	args := []string{}
	if head.lead != "" {
		args = append(args, "lead: "+strtext.TypstString(head.lead))
	}
	if head.title != nil {
		args = append(args, "title: ["+*head.title+"]")
	}
	switch {
	case head.number == nil && isRestated:
		args = append(args, "number: none, restated: true")
	case head.number == nil:
		args = append(args, "number: none")
	case isRestated:
		// A restatement shows its theorem's number again without counting.
		args = append(args, "number: "+strtext.TypstString(strtext.PtrText(head.number))+", restated: true")
	case directive.Override != nil:
		args = append(args, "number: "+strtext.TypstString(*directive.Override))
	}
	return args
}

// numbersItself are the blocks inside a theorem with a number of their own.
var numbersItself = map[string]bool{"display_math": true, "heading": true, "list_item": true, "theorem": true, "figure_float": true,
	"table_float": true, "math_row": true, "math": true, "note": true}

// elementLabel: the element's label: its own, or one set on a block inside it that prints
// its number. A numbered block inside has its label for itself: Equation 1 in Theorem 1 is no other name of the theorem.
func elementLabel(ctx *core.Ctx, node *paperdoc.Node, number *string) string {
	if own := ctx.Labels.Own(node.ID); own != "" {
		return own
	}
	found := ""
	ctx.Walk(node.ID, func(inner *paperdoc.Node) {
		if found != "" || number == nil || inner != node && numbersItself[inner.Type] {
			return
		}
		for _, name := range ctx.Labels.Of(inner.ID) {
			if ctx.LabelNumber(name) == *number {
				found = name
				return
			}
		}
	})
	if found != "" {
		ctx.Labels.Claim(found)
	}
	return found
}

// Head is "Theorem 1.3 (Key)." as supplement, number, note, and the characters it takes.
type Head struct {
	supplement string
	number     *string
	title      *string
	skip       int
	// lead is what a head printing its number first opens with ("3.2."): the number as printed.
	lead string
	// ornament is the characters of a mark the head opens with (LIPIcs's "▶").
	ornament int
	// end is the byte offset in the paragraph's text where the head ends, its trailing white space aside.
	end           int
	formulaSource string // the supplement as Typst when it holds a formula
	stop          string // what the printed head ends with: ".", ":" or ""
}

// Supplement is the theorem's printed name.
func (h Head) Supplement() string { return h.supplement }

// Number is the theorem's printed number, nil for none.
func (h Head) Number() *string { return h.number }

// Title is the theorem's note, nil for none.
func (h Head) Title() *string { return h.title }

// Skip is the characters of the paragraph's text the head takes.
func (h Head) Skip() int { return h.skip }

// TheoremHead reads the theorem head opening the paragraph first.
func TheoremHead(ctx *core.Ctx, env core.Env, node, first *paperdoc.Node) (Head, bool) {
	if first == nil || first.Type != "paragraph" {
		return Head{}, false
	}
	text := markup.Marked(first)
	if node.Semantics != nil && node.Semantics.PrintedHead != nil {
		return printedTheoremHead(ctx, env, node, first, text, *node.Semantics.PrintedHead)
	}
	return derivedTheoremHead(ctx, env, node, first, text)
}

// printedTheoremHead is the head the collector saw the theorem print (the head switch, collector step 7): none for a
// head observed empty; where the paragraph opens with it, its name, number and note as the head pattern reads them in
// it, past an ornament ("▶"), and the body after it. The derived head stands where it ends where the printed one does
// (the same head), and where the paragraph does not open with the printed head (another part of the theorem, a head
// the text cannot place): a disagreement is reported by the reconcile stage (collector.printed_theorem_head).
func printedTheoremHead(ctx *core.Ctx, env core.Env, node, first *paperdoc.Node, text, printed string) (Head, bool) {
	if printed == "" {
		return derivedOrTranslatedHead(ctx, env, node, first, text)
	}
	derived, derivedOK := derivedTheoremHead(ctx, env, node, first, text)
	start, end, found := paperdoc.PrintedHeadSpan(text, printed, []rune(markup.Marker)[0])
	if !found {
		return derived, derivedOK
	}
	head, ok := derived, derivedOK
	if !derivedOK || derived.end != end {
		head, ok = printedPatternHead(ctx, env, node, first, text, printed, start, end, derived, derivedOK)
	}
	if ok && paperdoc.HeadOrnamentEnd(printed) > 0 {
		head.ornament = strtext.Size(text[:start+paperdoc.HeadOrnamentEnd(text[start:end])])
	}
	return head, ok
}

// derivedOrTranslatedHead is the head of a theorem the collector observed with no printed head.
func derivedOrTranslatedHead(ctx *core.Ctx, env core.Env, node, first *paperdoc.Node, text string) (Head, bool) {
	// A translated name (beamer's deftranslation) set as a lone word paragraph is read as the head.
	if match := translatedHeadMatch(node, text, strtext.PtrText(node.Semantics.Title)); match != nil && node.Semantics.Title != nil {
		return headFromMatch(ctx, env, first, text, match), true
	}
	if match := ieeehead.BodyTextHeadMatch(ctx, node, text); match != nil {
		return headFromMatch(ctx, env, first, text, match), true
	}
	return Head{}, false
}

// printedPatternHead reads the head pattern inside a printed head span that disagrees with the derived head.
func printedPatternHead(ctx *core.Ctx, env core.Env, node, first *paperdoc.Node, text, printed string, start, end int,
	derived Head, derivedOK bool) (Head, bool) {
	open := start + paperdoc.HeadOrnamentEnd(text[start:end])
	window := text[open:end]
	title := printedHeadTitle(node, window)
	match, lead := resolveHeadMatch(title, window)
	if title == "" || match == nil {
		return unmatchedPrintedHead(ctx, env, node, first, text, printed, start, end, title, derived, derivedOK)
	}
	for index := range match {
		if match[index] >= 0 {
			match[index] += open
		}
	}
	match[1] = headBody(text, end)
	result := headFromMatch(ctx, env, first, text, match)
	result.lead = lead
	return result, true
}

// printedHeadTitle is the recorded name, else the printed window's first word.
func printedHeadTitle(node *paperdoc.Node, window string) string {
	if node.Semantics != nil {
		if title := strtext.PtrText(node.Semantics.Title); title != "" {
			return title
		}
	}
	title, _ := theoremWord(window)
	return title
}

// resolveHeadMatch reads the head pattern for title, falling back to its first word or its leading number.
func resolveHeadMatch(title, window string) ([]int, string) {
	match := paperdoc.TheoremHeadPattern(title).FindStringSubmatchIndex(window)
	if word, ok := theoremWord(window); match == nil && ok && word != title {
		// The recorded name is longer than the printed one (an environment's own name after the printed word).
		match = paperdoc.TheoremHeadPattern(word).FindStringSubmatchIndex(window)
	}
	if match == nil && title != "" {
		return numberFirstMatch(title, window)
	}
	return match, ""
}

// unmatchedPrintedHead is the head when no pattern reads the printed span: a printed name head for an
// unnumbered theorem, else the derived head.
func unmatchedPrintedHead(ctx *core.Ctx, env core.Env, node, first *paperdoc.Node, text, printed string, start, end int,
	title string, derived Head, derivedOK bool) (Head, bool) {
	if !derivedOK && title != "" && node.Semantics != nil && node.Semantics.Numbered != nil && !*node.Semantics.Numbered {
		head := printedNameHead(ctx, env, first, text, printed, start, end)
		if strings.Contains(title, "$") {
			head.formulaSource = headWithFormula(ctx, env, first, text[:start], text[start:end])
		}
		return head, true
	}
	return derived, derivedOK
}

// headBody is where the head's body starts: past the white space after end.
func headBody(text string, end int) int {
	return end + len(text[end:]) - len(strings.TrimLeft(text[end:], " \t\n\v\f\r"))
}

// printedNameHead is the head of an unnumbered theorem whose name holds math ("Well ordering property of N."): the
// name's pattern cannot read the formula in the paragraph's text, so the head is the printed span itself, its closing
// full stop dropped, the supplement the printed name.
func printedNameHead(ctx *core.Ctx, env core.Env, first *paperdoc.Node, text, printed string, start, end int) Head {
	body := end + len(text[end:]) - len(strings.TrimLeft(text[end:], " \t\n\v\f\r"))
	head := headFromMatch(ctx, env, first, text, []int{start, body, start, end, -1, -1, -1, -1, -1, -1})
	head.supplement = strings.TrimSuffix(strings.Join(strings.Fields(printed), " "), ".")
	return head
}

// headWithFormula is the head's spans as Typst, its closing full stop dropped, when they hold a formula: the printed
// head's characters spell ℕ as a plain N. "" for a head of text alone.
func headWithFormula(ctx *core.Ctx, env core.Env, first *paperdoc.Node, before, window string) string {
	spans, left, formula := []*paperdoc.Span{}, strtext.Size(window), false
	for _, span := range markup.DropText(first.Content, strtext.Size(before)) {
		if left <= 0 {
			break
		}
		if span.Type != "text" {
			formula = formula || span.Type == "math"
			spans, left = append(spans, span), left-1
			continue
		}
		runes := []rune(markup.ReqStr(span.Text, "text"))
		taken := min(left, len(runes))
		spans, left = append(spans, markup.WithText(span, strings.TrimSuffix(string(runes[:taken]), "."))), left-taken
	}
	if !formula {
		return ""
	}
	return strings.TrimSpace(ctx.Renderer().Inline(ctx, spans, "", 0, env))
}

// numberFirstMatch reads a head printing its number first as a TheoremHeadPattern match (title group 1, number group 2,
// the note groups) and the head's opening as printed (the number with its punctuation, "3.2.").
func numberFirstMatch(title, text string) ([]int, string) {
	found := paperdoc.NumberFirstHeadPattern(title).FindStringSubmatchIndex(text)
	if found == nil {
		return nil, ""
	}
	lead := strings.TrimSpace(text[found[2]:found[4]])
	return []int{found[0], found[1], found[4], found[5], found[2], found[3], found[6], found[7], found[8], found[9]}, lead
}

// headParagraph is the paragraph a theorem's head opens in: the part itself, or the first paragraph of the first item
// of a list (the head TeX prints with the list's first label).
func headParagraph(ctx *core.Ctx, part *paperdoc.Node) *paperdoc.Node {
	if part == nil || (part.Type != "ordered_list" && part.Type != "unordered_list" && part.Type != "description_list") || len(part.Children) == 0 {
		return part
	}
	item := ctx.Node(part.Children[0])
	if item.Type != "list_item" || len(item.Children) == 0 {
		return part
	}
	if inner := ctx.Node(item.Children[0]); inner.Type == "paragraph" {
		return inner
	}
	return part
}

// theoremTitle is the theorem's recorded name, else the first word of text (theoremWord).
func theoremTitle(node *paperdoc.Node, text string) (string, bool) {
	if node.Semantics != nil && node.Semantics.Title != nil {
		return *node.Semantics.Title, true
	}
	return theoremWord(text)
}

// derivedTheoremHead (frozen legacy reading, for theorems without a printed head): the head pattern on the
// paragraph's text with the theorem's name or its first word.
func derivedTheoremHead(ctx *core.Ctx, env core.Env, node, first *paperdoc.Node, text string) (Head, bool) {
	title, ok := theoremTitle(node, text)
	if !ok {
		return Head{}, false
	}
	match := paperdoc.TheoremHeadPattern(title).FindStringSubmatchIndex(text)
	if match == nil {
		match = translatedHeadMatch(node, text, title)
	}
	if match == nil {
		return Head{}, false
	}
	return headFromMatch(ctx, env, first, text, match), true
}

// translatedHeadMatch reads the head of a theorem whose printed name is not its recorded one (beamer's
// deftranslation: "Esempio (Note)" for example "Example"): only a paragraph that is the head alone, its first word
// and an optional note, so a body paragraph is never taken for a head.
func translatedHeadMatch(node *paperdoc.Node, text, title string) []int {
	word, ok := theoremWord(text)
	if !ok || word == title || len(strings.Fields(word)) > 2 || node.Semantics == nil || node.Semantics.BeamerBlock != nil {
		return nil
	}
	match := paperdoc.TheoremHeadPattern(word).FindStringSubmatchIndex(text)
	if match == nil || match[4] >= 0 || strings.TrimSpace(text[match[1]:]) != "" ||
		strings.HasSuffix(strings.TrimSpace(text[:match[1]]), ".") {
		return nil
	}
	return match
}

// headFromMatch is the head a head-pattern match in the paragraph's text reads: its groups and the characters it
// takes (match[1]).
func headFromMatch(ctx *core.Ctx, env core.Env, first *paperdoc.Node, text string, match []int) Head {
	head := Head{supplement: text[match[2]:match[3]], skip: strtext.RuneOffset(text, match[1]),
		end: len(strings.TrimRight(text[:match[1]], " \t\n\v\f\r"))}
	if match[4] >= 0 {
		number := text[match[4]:match[5]]
		head.number = &number
	}
	group := 3
	if match[6] < 0 {
		group = 4
	}
	if start := match[2*group]; start >= 0 {
		noted := text[start:match[2*group+1]]
		spans := markup.TakeText(markup.DropText(first.Content, strtext.RuneOffset(text, start)), strtext.Size(noted))
		titled := strtext.Strip(ctx.Inline(spans, first.ID, 0, env))
		head.title = &titled
	}
	return head
}

// theoremWord is text[/\A\s*(\p{L}[\p{L} ]*?)(?=\s+[\dA-Z]|\s*[.(]|\z)/, 1].
func theoremWord(text string) (string, bool) {
	runes := []rune(text)
	start := strtext.LeadingSpace(runes)
	if start >= len(runes) || !unicode.IsLetter(runes[start]) {
		return "", false
	}
	for end := start + 1; ; end++ {
		if theoremWordEnds(runes, end) {
			return string(runes[start:end]), true
		}
		if end >= len(runes) || !(unicode.IsLetter(runes[end]) || runes[end] == ' ') {
			return "", false
		}
	}
}

func theoremWordEnds(runes []rune, at int) bool {
	if at == len(runes) {
		return true
	}
	spaces := at
	for spaces < len(runes) && strtext.IsSpace(runes[spaces]) {
		spaces++
	}
	if spaces == len(runes) {
		return false
	}
	next := runes[spaces]
	if spaces > at && (strtext.IsDigit(next) || (next >= 'A' && next <= 'Z')) {
		return true
	}
	return next == '.' || next == '('
}

func counterKey(s *paperdoc.Semantics) string {
	if s == nil || s.Counter == nil {
		return "\x00nil"
	}
	return *s.Counter
}

// theoremCounter: environments sharing a LaTeX counter register share a kind; a thm-restate
// restatement (set under a dummy counter) joins the kind of its counter's name.
func theoremCounter(ctx *core.Ctx, semantics *paperdoc.Semantics) (string, bool) {
	if !theoremsOf(ctx).registersReady {
		theoremsOf(ctx).counterRegister = map[string]string{}
		for _, id := range ctx.SortedIDs() {
			own := ctx.Node(id).Semantics
			if own == nil || !own.KindIs("theorem") || slices.Contains(markup.Restated, strtext.PtrText(own.Environment)) {
				continue
			}
			key := counterKey(own)
			if _, has := theoremsOf(ctx).counterRegister[key]; !has {
				if reg, ok := markup.SemanticsCounterRegister(own); ok {
					theoremsOf(ctx).counterRegister[key] = reg
				}
			}
		}
		theoremsOf(ctx).registersReady = true
	}
	if semantics == nil {
		return "", false
	}
	if slices.Contains(markup.Restated, strtext.PtrText(semantics.Environment)) {
		if found, ok := theoremsOf(ctx).counterRegister[counterKey(semantics)]; ok {
			return found, true
		}
		return markup.SemanticsCounterRegister(semantics)
	}
	if reg, ok := markup.SemanticsCounterRegister(semantics); ok {
		return reg, true
	}
	if semantics.Counter != nil {
		return *semantics.Counter, true
	}
	return "", false
}

// helper is a theorem helper: one Typst name per environment, supplement and kind.
type helper struct {
	key           string
	name          string
	kind          string
	supplement    string
	defined       bool
	used          bool
	formulaSource string
	ends          string // what its heads end with, by the first one
}

func theoremHelper(ctx *core.Ctx, node *paperdoc.Node, head Head) *helper {
	semantics := node.Semantics
	kind := "ltd-thm-" + strtext.Downcase(head.supplement)
	if counter, ok := theoremCounter(ctx, semantics); ok {
		kind = "ltd-thm-" + counter
	}
	var env *string
	if semantics != nil {
		env = semantics.Environment
		if slices.Contains(markup.Restated, strtext.PtrText(semantics.Environment)) {
			env = semantics.Counter
		}
	}
	name := head.supplement
	if env != nil {
		name = *env
	}
	name = markup.NonIdentifier.ReplaceAllString(strtext.Downcase(name), "")
	if slices.Contains(markup.Reserved, name) || name == "" || strtext.IsDigit([]rune(name)[0]) {
		name = "env-" + name
	}
	key := name + "\x00" + head.supplement + "\x00" + kind
	for _, existing := range theoremsOf(ctx).theoremKinds {
		if existing.key == key {
			return existing
		}
	}
	created := newHelper(ctx, key, name, kind, head)
	theoremsOf(ctx).theoremKinds = append(theoremsOf(ctx).theoremKinds, created)
	return created
}

func newHelper(ctx *core.Ctx, key, name, kind string, head Head) *helper {
	taken := []string{}
	for _, existing := range theoremsOf(ctx).theoremKinds {
		taken = append(taken, existing.name)
	}
	base := name
	for suffix := 2; slices.Contains(taken, name); suffix++ {
		name = fmt.Sprintf("%s%d", base, suffix)
	}
	return &helper{key: key, name: name, kind: kind, supplement: head.supplement, formulaSource: head.formulaSource, ends: head.stop}
}

// theoremDirectives: a helper is defined where it is first used, and every helper of a kind
// again where the kind's numbering pattern changes: environments sharing a LaTeX counter
// share it.
func theoremDirectives(ctx *core.Ctx, current *helper, directive numbering.SeriesDirective) []string {
	kind := current.kind
	reset := ""
	if directive.Mode != nil {
		if before := theoremsOf(ctx).kindNumbering[kind]; before != "" && !ctx.Scope.TopLevel() {
			theoremsOf(ctx).switchedInside[kind] = true
		}
		theoremsOf(ctx).kindNumbering[kind] = ctx.Counters.SeriesFor(kind).Numbering(*directive.Mode)
		counter := "counter(figure.where(kind: " + strtext.TypstString(kind) + "))"
		if directive.Mode.Kind == "sectioned" {
			reset = ctx.Counters.ResetBySection(counter)
		} else {
			reset = ctx.Counters.KeepOverSections(counter)
		}
		for _, other := range theoremsOf(ctx).theoremKinds {
			if other.kind == kind {
				other.defined = false
			}
		}
	}
	lines := []string{}
	for _, other := range theoremsOf(ctx).theoremKinds {
		if other.kind == kind && !other.defined && (other == current || other.used) {
			lines = append(lines, ctx.Scope.Scoped(theoremDefinition(ctx, other)))
		}
	}
	current.used = true
	if reset != "" {
		lines = append(lines, reset)
	}
	if directive.Update != nil {
		lines = append(lines, "#counter(figure.where(kind: "+strtext.TypstString(kind)+")).update("+directive.Update.String()+")")
	}
	return lines
}
