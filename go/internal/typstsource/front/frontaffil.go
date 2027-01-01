package front

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// Affiliation labelling (frontaffil.go, split from front.go): the distinct affiliations in
// printed order, each with the mark the model printed with it in the author blocks.

// affiliationList: the distinct affiliations in the order the author blocks print them (the front matter lists them
// author by author: papers6/1253's first author is of 1, 2 and 3 and lists 2, 3, 1), each
// with the mark the model printed with it (none when the model gives none: a label is never
// computed). An affiliation that only repeats an author's name (amsart's address block names) is
// no affiliation.
func affiliationList(ctx *core.Ctx) (order []string, labels map[string][]markPart) {
	seen := map[string]bool{}
	for _, author := range fm(ctx).authors {
		for _, affiliation := range author.Affiliations {
			if !seen[affiliation] && !isAuthorName(ctx, affiliation) && printedInAuthorBlocks(ctx, affiliation) {
				seen[affiliation] = true
				order = append(order, affiliation)
			}
		}
	}
	return inPrintedOrder(ctx, order), affiliationMarks(ctx, order)
}

// inPrintedOrder: the affiliations by where the author blocks first print them; one they do not print as a whole
// follows the one it was listed after.
func inPrintedOrder(ctx *core.Ctx, order []string) []string {
	var text strings.Builder
	for _, id := range fm(ctx).authorBlocks {
		text.WriteString(markup.ComparableText(remainingText(markup.BlockSpans(ctx.Node(id)))))
	}
	places := map[string]int{}
	last := 0
	for _, affiliation := range order {
		if at := strings.Index(text.String(), markup.ComparableText(affiliation)); at >= 0 {
			last = at
		}
		places[affiliation] = last
	}
	sorted := slices.Clone(order)
	slices.SortStableFunc(sorted, func(a, b string) int { return places[a] - places[b] })
	return sorted
}

// isAuthorName: the line is an author's name (with a title or a colon), not an affiliation.
func isAuthorName(ctx *core.Ctx, line string) bool {
	extra := map[string]bool{"ph": true, "d": true, "dr": true, "prof": true, "professor": true, "mr": true, "ms": true}
	for _, author := range fm(ctx).authors {
		name := map[string]bool{}
		for _, word := range markup.WordPattern.FindAllString(strtext.Downcase(author.Name), -1) {
			name[word] = true
		}
		words := markup.WordPattern.FindAllString(strtext.Downcase(line), -1)
		all := len(words) > 0
		for _, word := range words {
			all = all && (name[word] || extra[word])
		}
		if all {
			return true
		}
	}
	return false
}

// affiliationMarks: the mark each affiliation carries in the author blocks: a run of marks
// (math spans, or a first word that is a mark) directly before the affiliation's text, wherever
// it stands — at a block's start, or mid-block after the names (IEEEtran's \IEEEauthorblockA
// inside the author paragraph). Marks before a blank span are stale once another mark follows
// (the last author's own mark, then the affiliation's, part at the blanks between them).
func affiliationMarks(ctx *core.Ctx, order []string) map[string][]markPart {
	labels := map[string][]markPart{}
	flats := map[string]string{}
	for _, affiliation := range order {
		flats[affiliation] = markup.ComparableText(affiliation)
	}
	for _, id := range fm(ctx).authorBlocks {
		affiliationMarksIn(ctx, rowSpans(ctx.Node(id).Content), order, flats, labels)
	}
	return labels
}

// rowSpans: a block's spans with its grids flattened (as blockSpans) and each new grid row
// opened by a line break: a mark run never carries across rows (papers5/1397: the last
// author's ∗,1,2 ends the first row, the affiliation's own 1 opens a later one, with only
// an empty row between), while the cells of one row still read on in order.
func rowSpans(content []*paperdoc.Span) []*paperdoc.Span {
	spans := []*paperdoc.Span{}
	for _, span := range content {
		if span.Type != "table_grid" {
			spans = append(spans, span)
			continue
		}
		if span.Grid == nil {
			continue
		}
		row := int64(-1)
		for _, cell := range span.Grid.Cells {
			if cell.Row != nil && *cell.Row != row {
				spans = append(spans, &paperdoc.Span{Type: "text", LineBreak: true})
				row = *cell.Row
			}
			spans = append(spans, rowSpans(cell.Content)...)
		}
	}
	return spans
}

// affiliationMarksIn: one block's labels, from the mark runs before affiliation texts.
func affiliationMarksIn(ctx *core.Ctx, spans []*paperdoc.Span, order []string, flats map[string]string, labels map[string][]markPart) {
	pending := []markPart{}
	stale := 0
	leading := true
	for index, span := range spans {
		if span.LineBreak {
			pending, stale = nil, 0
			continue
		}
		switch span.Type {
		case "math":
			pending, stale = pendingMathMark(ctx, span, pending, stale), 0
		case "text", "symbol":
			raised := strtext.PtrText(span.Script) == "super" || fusedLeadingMark(ctx.Doc.FirstWords, strtext.PtrText(span.Text), spans[index+1:])
			pending, stale, leading = labelAtText(spans, index, raised, pending, stale, leading, order, flats, labels)
		}
	}
}

// pendingMathMark: a math mark joins the pending run (dropping the stale run before a blank
// span); a non-mark math span clears it.
func pendingMathMark(ctx *core.Ctx, span *paperdoc.Span, pending []markPart, stale int) []markPart {
	if !isRoleMark(ctx, span) && len(mathMarks(ctx.MathText(span))) == 0 {
		return nil
	}
	if stale > 0 {
		pending = pending[stale:]
	}
	return append(pending, markPart{text: strtext.Strip(ctx.MathText(span)), span: span})
}

// labelAtText: at a text span, the pending marks (with a leading mark word of the span) label
// the affiliation whose text starts here (or, at the block's head, is contained here). Returns
// the cleared run state; a blank span only marks the run stale.
func labelAtText(spans []*paperdoc.Span, index int, raised bool, pending []markPart, stale int, leading bool, order []string, flats map[string]string, labels map[string][]markPart) ([]markPart, int, bool) {
	text := strtext.PtrText(spans[index].Text)
	if strtext.Strip(text) == "" {
		if len(pending) > 0 {
			stale = len(pending)
		}
		return pending, stale, leading
	}
	scaled := raised && strtext.PtrText(spans[index].Script) != "super"
	candidate, remainder := leadingTextMark(slices.Clone(pending), text, raised, scaled)
	if len(candidate) == 0 {
		return nil, 0, false
	}
	following := spans[index+1:]
	direct := directlyFollowing(following)
	suffix := markup.ComparableText(remainder + " " + remainingText(direct))
	affiliation := affiliationStartingAt(suffix, order, flats, labels, true)
	if affiliation == "" && leading {
		affiliation = affiliationStartingAt(markup.ComparableText(remainder+" "+remainingText(following)), order, flats, labels, false)
	}
	// elsarticle's \ inside \address splits an affiliation over paragraphs: the block's text from
	// the mark to its end is the affiliation's opening (papers2/0389's b and c).
	if affiliation == "" && len(direct) == len(following) {
		affiliation = affiliationContinuing(suffix, order, flats, labels)
	}
	if affiliation != "" {
		labels[affiliation] = candidate
	}
	return nil, 0, false
}

// affiliationContinuing: the one unlabelled affiliation whose text starts with the whole suffix
// and goes on past it; none when no affiliation or more than one does.
func affiliationContinuing(suffix string, order []string, flats map[string]string, labels map[string][]markPart) string {
	found := ""
	for _, affiliation := range order {
		flat := flats[affiliation]
		if _, has := labels[affiliation]; has || suffix == "" || len(flat) <= len(suffix) || !strings.HasPrefix(flat, suffix) {
			continue
		}
		if found != "" && found != affiliation {
			return ""
		}
		found = affiliation
	}
	return found
}

// directlyFollowing: the spans up to the next line break or the next span that is only marks:
// a mark labels the text printed right after it, never text past another mark or a line.
func directlyFollowing(spans []*paperdoc.Span) []*paperdoc.Span {
	for index, span := range spans {
		if span.LineBreak {
			return spans[:index]
		}
		if span.Type == "text" && strtext.Strip(strtext.PtrText(span.Text)) != "" {
			if tokens, ok := markTokens(strtext.PtrText(span.Text), strtext.PtrText(span.Script) == "super"); ok && len(tokens) > 0 {
				return spans[:index]
			}
		}
	}
	return spans
}

// remainingText: the text spans' text joined, for the text after a span.
func remainingText(spans []*paperdoc.Span) string {
	var text strings.Builder
	for _, span := range spans {
		if span.Type == "text" || span.Type == "symbol" {
			text.WriteString(strtext.PtrText(span.Text) + " ")
		}
	}
	return text.String()
}

// affiliationStartingAt: the unlabelled affiliation whose text the suffix starts with (prefix)
// or contains.
func affiliationStartingAt(suffix string, order []string, flats map[string]string, labels map[string][]markPart, prefix bool) string {
	for _, affiliation := range order {
		flat := flats[affiliation]
		if flat == "" {
			continue
		}
		if _, has := labels[affiliation]; has {
			continue
		}
		if (prefix && strings.HasPrefix(suffix, flat)) || (!prefix && strings.Contains(suffix, flat)) {
			return affiliation
		}
	}
	return ""
}

// leadingTextMark: a first word that is a mark ("1 Institute") joins the marks, scaled when read
// raised from the layout (superOpen).
func leadingTextMark(marks []markPart, text string, raised, scaled bool) ([]markPart, string) {
	words := strings.Fields(text)
	if len(words) == 0 {
		return marks, text
	}
	if tokens, ok := markTokens(words[0], raised); ok && len(tokens) > 0 {
		return appendScaled(marks, tokens, scaled), strings.Join(words[1:], " ")
	}
	return marks, text
}

// fusedLeadingMark: the page-1 layout prints the span's first word as a script run fused
// before the word that follows it ("aSchool": a raised "a", then "School"), so a letter there
// is a raised label, not a word.
func fusedLeadingMark(words []pagesetup.LayoutWord, text string, following []*paperdoc.Span) bool {
	tokens := strings.Fields(text + " " + remainingText(directlyFollowing(following)))
	if len(tokens) < 2 || markup.ComparableText(tokens[0]) == "" {
		return false
	}
	mark, next := markup.ComparableText(tokens[0]), markup.ComparableText(tokens[1])
	for _, word := range words {
		runs := word.Runs()
		if len(runs) >= 2 && runs[0].Script && !runs[1].Script &&
			markup.ComparableText(runs[0].Text) == mark && markup.ComparableText(runs[1].Text) == next {
			return true
		}
	}
	return false
}

// printedInAuthorBlocks: the line (an affiliation, an address) is what the consumed author blocks
// printed: an address as written, an affiliation by at least 60% of its words. A line the source
// printed elsewhere (in a note, say) or nowhere is not printed again by the author block.
func printedInAuthorBlocks(ctx *core.Ctx, line string) bool {
	var text strings.Builder
	for _, id := range fm(ctx).authorBlocks {
		for _, span := range markup.BlockSpans(ctx.Node(id)) {
			if span.Type == "text" || span.Type == "symbol" {
				text.WriteString(strtext.PtrText(span.Text) + " ")
			}
		}
	}
	lowered := strtext.Downcase(text.String())
	if strings.Contains(lowered, strtext.Downcase(line)) {
		return true
	}
	words := markup.WordPattern.FindAllString(strtext.Downcase(line), -1)
	have := map[string]bool{}
	for _, word := range markup.WordPattern.FindAllString(lowered, -1) {
		have[word] = true
	}
	found := 0
	for _, word := range words {
		if have[word] {
			found++
		}
	}
	return len(words) > 0 && found*10 >= len(words)*6
}
