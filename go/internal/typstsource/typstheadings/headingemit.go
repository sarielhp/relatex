package typstheadings

import (
	"fmt"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/numbering"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/slides"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"maps"
	"slices"
	"sort"
	"strings"
	"unicode"
)

// headingBreak is the page break before a heading: a slide frame's new page, else a
// chapter's recorded break.
func headingBreak(ctx *core.Ctx, node *paperdoc.Node, level int) string {
	if slides.SlideFrameBreak(ctx, node, level) {
		return "#pagebreak()"
	}
	return chapterBreak(ctx, node.ID, level)
}

// chapterBreak is the recorded page break before a chapter heading: a new page when the
// heading's printed page follows the preceding content's, odd-page when it was odd and the
// page setup is two-sided (a one-sided book's chapters open on any page). The title of a part that has a page of its own is like one.
func chapterBreak(ctx *core.Ctx, id string, level int) string {
	chapter := level == 1 && partPage(ctx, id)
	for node := ctx.Node(id); level == 1 && node != nil; node = parentOf(ctx, node) {
		if node.Semantics != nil && strtext.PtrText(node.Semantics.Counter) == "chapter" {
			chapter = true
			break
		}
	}
	pages := []int(nil)
	if chapter && ctx.Page.Printed != nil {
		pages = ctx.Page.Printed.Of(id)
	}
	if len(pages) == 0 {
		return ""
	}
	before := pageBefore(ctx, id)
	if before == 0 || pages[0] <= before {
		return ""
	}
	mark := ""
	if id == ctx.Page.MainHeading {
		mark = "\n" + pagesetup.MainMark
	}
	if ctx.Page.TwoSided && pages[0]%2 == 1 {
		if behindPart(ctx, id) && !pagesetup.Decorated(ctx.Doc.Document, pages[0]-1) {
			return "#page(header: none, footer: none)[]\n#pagebreak(weak: true, to: \"odd\")" + mark
		}
		return "#pagebreak(to: \"odd\")" + mark
	}
	return "#pagebreak()" + mark
}

// partPage tells whether the block is the title of a part with nothing below it on its page but another line of the title.
func partPage(ctx *core.Ctx, id string) bool {
	node := ctx.Node(id)
	if node == nil || node.Semantics == nil || strtext.PtrText(node.Semantics.Counter) != "part" {
		return false
	}
	own := ctx.Page.Printed.Of(id)
	order := ctx.Doc.Document.MainBlockOrder
	for _, next := range order[slices.Index(order, id)+1:] {
		pages := ctx.Page.Printed.Of(next)
		if len(own) == 0 || len(pages) == 0 {
			continue
		}
		if below := pages[0] <= own[len(own)-1]; !below || ctx.Node(next).Type != "heading" {
			return !below
		}
	}
	return false
}

// behindPart tells whether the heading stands two pages behind the title page of a part, whose back is blank.
func behindPart(ctx *core.Ctx, id string) bool {
	order := ctx.Doc.Document.MainBlockOrder
	at := slices.Index(order, id)
	for at--; at >= 0; at-- {
		if pages := ctx.Page.Printed.Of(order[at]); len(pages) > 0 {
			return partPage(ctx, order[at]) && ctx.Page.Printed.Of(id)[0] == pages[len(pages)-1]+2
		}
	}
	return false
}

// pageBefore is the last page that something before the block is printed on, 0 for none.
func pageBefore(ctx *core.Ctx, id string) int {
	state := headings(ctx)
	if state.pagesBefore == nil {
		state.pagesBefore = map[string]int{}
		order := ctx.Doc.Document.MainBlockOrder
		if len(order) == 0 {
			order = ctx.Doc.Document.BlockOrder
		}
		last := 0
		for _, block := range order {
			state.pagesBefore[block] = last
			if pages := ctx.Page.Printed.Of(block); len(pages) > 0 {
				last = max(last, pages[len(pages)-1])
			}
		}
		state.pagesBefore[""] = last
	}
	if before, ok := state.pagesBefore[id]; ok {
		return before
	}
	return state.pagesBefore[""]
}

// runinTitle: a run-in heading's title as the paragraph sets it: the title spans' own styling
// (bold or italic as printed), its printed number (the heading counter prints nothing here: a
// run-in title is paragraph text, so a number the head pattern reads ("1.", "3.1.1") must stay
// in the spans it opens, as an IEEE "1)" already did), and a trailing stop the class adds dropped.
func runinTitle(ctx *core.Ctx, env core.Env, node *paperdoc.Node, info *headingInfo, _ string) string {
	skip := info.skip
	if info.number != nil {
		if start := strtext.LeadingSpace([]rune(markup.Marked(node))); start < info.titleEnd {
			skip = start
		}
	}
	spans := markup.TakeText(markup.DropText(node.Content, skip), info.titleEnd-skip)
	printed := ""
	if info.number == nil {
		// The printed number the counter will not say ("1)", "2)"): it opens the title's spans.
		if text := markup.Marked(node); info.skip > 0 && info.skip <= strtext.Size(text) {
			printed = strtext.Strip(string([]rune(text)[:info.skip]))
		}
	}
	title := strtext.Strip(ctx.Renderer().Inline(ctx, spans, node.ID, 0, env))
	title = strtext.Strip(trailingStop.ReplaceAllString(title, ""))
	if printed != "" && !strings.HasPrefix(title, printed) {
		title = printed + " " + title
	}
	return strtext.Strip(title)
}

// runinLabelSuffix: a run-in heading's label as a link target right after its title, with
// LaTeX's printed number recorded for its references (the title carries it as text, so a
// reference by number would print the wrong thing through the counter).
func runinLabelSuffix(ctx *core.Ctx, node *paperdoc.Node, info *headingInfo, label string) string {
	if label == "" {
		return ""
	}
	if info.number == nil && node.Semantics != nil {
		if number := strtext.PtrText(node.Semantics.PrintedNumber); number != "" {
			ctx.Labels.SetNumber(label, number)
		}
	}
	return ctx.LabelSuffix(label, false, nil)
}

func headingDirectives(ctx *core.Ctx, directive numbering.HeadingDirective) []string {
	lines := []string{}
	if directive.Numbering != "" {
		lines = append(lines, ctx.Scope.Scoped("#set heading(numbering: "+directive.Numbering+")"))
		segment := "main"
		if directive.HasSegment {
			segment = directive.Segment
		}
		headings(ctx).segment = &segment
		lines = append(lines, "#ltd-segment.update("+strtext.TypstString(segment)+")")
	}
	if directive.Update != nil {
		values := make([]string, len(directive.Update))
		for index, item := range directive.Update {
			values[index] = item.String()
		}
		lines = append(lines, "#counter(heading).update(("+strings.Join(values, ", ")+",))")
	}
	return lines
}

// headingTitle: the class's heading style (bold, small caps) and printed full stop are not
// the author's; inline emphasis and monospace contrast inside the title stay.
func headingTitle(ctx *core.Ctx, env core.Env, node *paperdoc.Node, info *headingInfo) string {
	spans := markup.TakeText(markup.DropText(node.Content, info.skip), info.titleEnd-info.skip)
	cleaned := make([]*paperdoc.Span, len(spans))
	for index, span := range spans {
		copied := *span
		copied.Style = headingTitleStyle(span.Style)
		cleaned[index] = &copied
	}
	dropTrailingTitleStop(cleaned)
	return trailingStop.ReplaceAllString(strtext.Strip(ctx.Renderer().Inline(ctx, cleaned, node.ID, 0, env)), "")
}

// dropTrailingTitleStop removes the class's printed full stop from the title before styling
// wraps the last run, so the stop is gone even when that run is italic or raw.
func dropTrailingTitleStop(spans []*paperdoc.Span) {
	for _, span := range slices.Backward(spans) {
		switch {
		case span.Type == "math", span.Type == "image", span.Type == "reference", span.Type == "citation":
			return // "0.$5$": the stop is none of the title's end
		case span.Type != "text" || span.LineBreak || span.Text == nil:
			continue
		}
		if trimmed, found := strings.CutSuffix(*span.Text, "."); found {
			span.Text = &trimmed
		}
		return
	}
}

// headingTitleStyle removes the class-level bold, small caps and size from a title span's
// style, keeping inline shape (italic) and monospace generic contrast.
func headingTitleStyle(style *paperdoc.Style) *paperdoc.Style {
	if style == nil {
		return nil
	}
	cleaned := *style
	cleaned.Series = nil
	cleaned.SizeSP = nil
	if strtext.PtrText(style.Shape) == "sc" {
		shape := "n"
		cleaned.Shape = &shape
	}
	return &cleaned
}

func headingLine(ctx *core.Ctx, info *headingInfo, directive numbering.HeadingDirective, title, label string) string {
	if directive.Shifted != nil && info.printed != nil {
		return shiftedHeadingLine(ctx, info, directive, title, label)
	}
	if directive.Unnumbered && headings(ctx).numbered {
		return fmt.Sprintf("#heading(level: %d, numbering: none)[%s]%s", info.level, title, ctx.LabelSuffix(label, false, nil))
	}
	return strings.Repeat("=", info.level) + " " + title + ctx.LabelSuffix(label, headingLabel(ctx, label, info), nil)
}

// shiftedHeadingLine is a heading whose printed number ends in 0 (a section set with
// \setcounter{section}{-1}). Typst's heading counter cannot be negative, so the heading carries
// the number LaTeX printed as its own numbering, and the counter is set to the printed values
// right after it: what follows (equation 0.1, the next section 1) counts from them. A
// reference to it prints the same number.
func shiftedHeadingLine(ctx *core.Ctx, info *headingInfo, directive numbering.HeadingDirective, title, label string) string {
	printed := strtext.Strip(*info.printed)
	values := make([]string, len(directive.Shifted))
	for index, item := range directive.Shifted {
		values[index] = item.String()
	}
	line := fmt.Sprintf("#heading(level: %d, numbering: (..) => %s)[%s]", info.level, strtext.TypstString(printed), title)
	suffix := ctx.LabelSuffix(label, headingLabel(ctx, label, info), nil)
	if suffix != "" {
		headings(ctx).shiftedLabels[ctx.Labels.Typst(label)] = strtext.TypstString(printed)
	}
	return line + suffix + "\n#counter(heading).update((" + strings.Join(values, ", ") + ",))"
}

// headingLabel: a heading's \ref may print more than the heading (REVTeX's II A for A.), but
// its last numeral is the heading's own; a label that ends otherwise belongs to something
// else.
func headingLabel(ctx *core.Ctx, label string, info *headingInfo) bool {
	if label == "" || info.number == nil {
		return true
	}
	latex := texSpace.ReplaceAllString(ctx.LabelNumber(label), " ")
	parts := []string{}
	for _, part := range labelParts.Split(latex, -1) {
		if part != "" {
			parts = append(parts, part)
		}
	}
	own := numbering.RubySplit(*info.number)
	if len(parts) == 0 || len(own) == 0 {
		return len(parts) == 0 && len(own) == 0
	}
	return parts[len(parts)-1] == own[len(own)-1]
}

// recordHeadingReference: the \ref form of a labelled heading, per level and segment: a
// leading word (elsarticle's "Appendix A"), numerals and separators.
func recordHeadingReference(ctx *core.Ctx, info *headingInfo, label string) {
	latex := strtext.Strip(strtext.Squeeze(texSpace.ReplaceAllString(ctx.LabelNumber(label), " "), ' '))
	word := referenceWord(latex)
	tokens := splitKeeping(strings.TrimPrefix(latex, word))
	parts := []formatPart{}
	unknown := false
	for index := 0; index < len(tokens); index += 2 {
		found, ok := numbering.ParseComponent(tokens[index])
		if index == 0 {
			found = romanLetter(ctx, found, tokens[0])
		}
		unknown = unknown || !ok
		part := formatPart{kind: found.Kind}
		if index+1 < len(tokens) {
			separator := tokens[index+1]
			part.separator = &separator
		}
		parts = append(parts, part)
	}
	ctx.Labels.SetNumber(label, latex)
	if latex == "" {
		ctx.Labels.SetNumber(label, *info.number)
	}
	if unknown || len(parts) > info.level {
		return
	}
	segment := "main"
	if headings(ctx).segment != nil {
		segment = *headings(ctx).segment
	}
	key := headingKey{info.level, segment}
	if _, ok := headings(ctx).headingFormats[key]; !ok {
		headings(ctx).headingFormats[key] = headingFormat{prefix: word, parts: parts, rooted: ctx.Counters.Top() != nil}
	}
}

// romanLetter: the first numeral of a reference to a roman section, V among I to IV, is roman.
func romanLetter(ctx *core.Ctx, found numbering.Component, text string) numbering.Component {
	if found.Kind != numbering.Upper || !ctx.Counters.SectionIsRoman() {
		return found
	}
	if numeral := numbering.RomanValue(text); numeral.Valid && numeral.Equal(ctx.Counters.Top().Value) {
		return numbering.Component{Value: numeral, Kind: numbering.Roman}
	}
	return found
}

// referenceWord is latex[/\A((?![IVXLC]+\s)\p{L}{2,}\s+)(?=\S)/, 1].
func referenceWord(latex string) string {
	runes := []rune(latex)
	romans := 0
	for romans < len(runes) && strings.ContainsRune("IVXLC", runes[romans]) {
		romans++
	}
	if romans > 0 && romans < len(runes) && strtext.IsSpace(runes[romans]) {
		return ""
	}
	letters := 0
	for letters < len(runes) && unicode.IsLetter(runes[letters]) {
		letters++
	}
	spaces := letters
	for spaces < len(runes) && strtext.IsSpace(runes[spaces]) {
		spaces++
	}
	if letters < 2 || spaces == letters || spaces == len(runes) {
		return ""
	}
	return string(runes[:spaces])
}

// splitKeeping is String#split(/([. ])/): the separators kept, trailing empty fields dropped.
func splitKeeping(text string) []string {
	tokens := []string{}
	current := []rune{}
	for _, char := range text {
		if char == '.' || char == ' ' {
			tokens = append(tokens, string(current), string(char))
			current = []rune{}
			continue
		}
		current = append(current, char)
	}
	tokens = append(tokens, string(current))
	for len(tokens) > 0 && tokens[len(tokens)-1] == "" {
		tokens = tokens[:len(tokens)-1]
	}
	return tokens
}

// sectionReset: a new top-level section: section-relative series start again.
func sectionReset(ctx *core.Ctx, info *headingInfo) { ctx.Counters.EnterSection(info.number) }

// HeadingReferences is how a reference prints a heading's number: LaTeX's \ref form, else the
// heading's own number without its prefix and trailing dot or colon.
func HeadingReferences(ctx *core.Ctx) string {
	keys := make([]headingKey, 0, len(headings(ctx).headingFormats))
	for key := range headings(ctx).headingFormats {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(a, b int) bool {
		if keys[a].segment != keys[b].segment {
			return keys[a].segment < keys[b].segment
		}
		return keys[a].level < keys[b].level
	})
	cases := []string{}
	if len(headings(ctx).shiftedLabels) > 0 {
		// A heading printed with a 0 carries its own number (shiftedHeadingLine): its counter holds more.
		names := slices.Sorted(maps.Keys(headings(ctx).shiftedLabels))
		entries := make([]string, len(names))
		for index, name := range names {
			entries[index] = strtext.TypstString(name) + ": " + headings(ctx).shiftedLabels[name]
		}
		cases = append(cases, `if el.has("label") and str(el.label) in (`+strings.Join(entries, ", ")+
			`,) { (`+strings.Join(entries, ", ")+`,).at(str(el.label)) }`)
	}
	for _, key := range keys {
		format := headings(ctx).headingFormats[key]
		cases = append(cases, fmt.Sprintf("if n.len() == %d and segment == %s { %s }", key.level, strtext.TypstString(key.segment),
			strings.Join(referencePieces(format, key.level), " + ")))
	}
	cases = append(cases, `{ let shown = numbering(el.numbering, ..n); `+
		`if type(shown) == str { shown.trim(regex("[.:]"), at: end).trim("Appendix ", at: start) } else { shown } }`)
	return "#let ltd-heading-ref(el) = { let n = counter(heading).at(el.location()); let segment = ltd-segment.at(el.location()); " +
		strings.Join(cases, " else ") + " }\n" +
		"#show ref: it => if it.element != none and it.element.func() == heading and it.element.numbering != none {\n" +
		"  link(it.element.location(), if it.supplement in (none, auto) { ltd-heading-ref(it.element) } else [#it.supplement #ltd-heading-ref(it.element)])\n" +
		"} else { it }"
}

// counterPosition: the counter component the index-th printed part shows: the last parts of the level's
// counter (a section at level 2 prints one part), or the top level for a short number below one.
func counterPosition(format headingFormat, level, index int) int {
	if format.rooted && index == 0 && len(format.parts) > 1 {
		return 0
	}
	return level - len(format.parts) + index
}

// referencePieces: a reference's prefix word and numerals.
func referencePieces(format headingFormat, level int) []string {
	parts := format.parts
	pieces := []string{}
	if format.prefix != "" {
		pieces = append(pieces, strtext.TypstString(format.prefix))
	}
	for index, part := range parts {
		numeral := fmt.Sprintf("numbering(%s, n.at(%d))", strtext.TypstString(numbering.Patterns[part.kind]), counterPosition(format, level, index))
		if part.separator != nil {
			numeral += " + " + strtext.TypstString(*part.separator)
		}
		pieces = append(pieces, numeral)
	}
	return pieces
}

// runinReset is the restart of a sectioned series at a run-in level-1 heading, as the heading
// element's show rule does for an element heading: no element fires it for a run-in heading.
func runinReset(info *headingInfo) []string {
	if info.level != 1 {
		return nil
	}
	return []string{runinRestart}
}

const runinRestart = "#context { for c in ltd-reset.get() { c.update(0) } }"

// WithoutRestarts is the text of a document with no series that a section restarts: its run-in headings restart nothing, and the
// state that names the series is not defined.
func WithoutRestarts(body string) string { return strings.ReplaceAll(body, runinRestart+"\n", "") }

// RunIn reports whether the heading is run in (its paragraph continues on its line).
func (s *headingState) RunIn(id string) bool {
	heading := s.headingInfo[id]
	return heading != nil && heading.runin
}

// Numbered reports whether the block is a heading that prints a number.
func (s *headingState) Numbered(id string) bool {
	info := s.headingInfo[id]
	return info != nil && info.number != nil
}
