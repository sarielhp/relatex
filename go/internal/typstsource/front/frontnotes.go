package front

import (
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// indexFrontNotices: short front paragraphs standing before the title blocks (AASTeX's "Draft
// version" / "Typeset using LaTeX", papers4/0887; A&A's manuscript header, papers4/1116) or
// between the title blocks and the first author block (\IEEEspecialpapernotice's "(Invited Paper)",
// papers5/1445) print in their own place in the front matter: left unconsumed they print after
// the whole title and author block.
func indexFrontNotices(ctx *core.Ctx) {
	fm(ctx).preTitleNotices = []string{}
	fm(ctx).frontNotices = []string{}
	if len(fm(ctx).titleBlocks) == 0 {
		return
	}
	afterTitle := false
	for _, id := range fm(ctx).frontBlocks {
		if slices.Contains(fm(ctx).titleBlocks, id) {
			afterTitle = true
			continue
		}
		if afterTitle && (len(fm(ctx).authorBlocks) == 0 || id == fm(ctx).authorBlocks[0]) {
			break
		}
		if ctx.Consumed(id) || fm(ctx).emailLines[id] || slices.Contains(fm(ctx).abstractBlocks, id) ||
			id == fm(ctx).abstractHeadingBlock || slices.Contains(fm(ctx).authorBlocks, id) {
			continue
		}
		node := ctx.Node(id)
		words := len(strtext.Fields(markup.Plain(node)))
		if node.Type != "paragraph" || words == 0 || words > 40 {
			continue
		}
		if afterTitle {
			fm(ctx).frontNotices = append(fm(ctx).frontNotices, id)
		} else {
			fm(ctx).preTitleNotices = append(fm(ctx).preTitleNotices, id)
		}
		ctx.Consume(id)
	}
}

// renderFrontNotices renders indexed front notices in order at their recorded small-print size.
func renderFrontNotices(ctx *core.Ctx, env core.Env, ids []string) []string {
	parts := []string{}
	for _, id := range ids {
		if notice := SmallPrint(ctx, env, ctx.Node(id), ctx.Renderer().Paragraph(ctx, ctx.Node(id), env)); notice != "" {
			parts = append(parts, notice)
		}
	}
	return parts
}

// indexAltaffilNotes: a paragraph of numbered affiliation notes (\altaffiltext in emulateapj,
// papers/0220) the model set among the first section's paragraphs, splitting a body sentence:
// LaTeX prints them as footnotes of the title page. Consume the paragraph and keep each chunk
// as a footnote the front matter writes; its neighbours, halves of one split sentence, rejoin.
func indexAltaffilNotes(ctx *core.Ctx) {
	lists := [][]string{fm(ctx).frontBlocks}
	for _, id := range ctx.Node(ctx.Doc.Document.Root).Children {
		if ctx.Node(id).Type == "section" {
			lists = append(lists, ctx.Node(id).Children)
			break
		}
	}
	for _, siblings := range lists {
		for index, id := range siblings {
			if ctx.Consumed(id) || slices.Contains(fm(ctx).abstractBlocks, id) || slices.Contains(fm(ctx).titleBlocks, id) ||
				slices.Contains(fm(ctx).authorBlocks, id) || fm(ctx).emailLines[id] {
				continue
			}
			node := ctx.Node(id)
			if node.Type != "paragraph" {
				continue
			}
			chunks, ok := altaffilChunks(ctx, node)
			if !ok {
				continue
			}
			fm(ctx).altaffilNotes = append(fm(ctx).altaffilNotes, chunks...)
			ctx.Consume(id)
			rejoinSplitSentence(ctx, siblings, index)
		}
	}
}

// rejoinSplitSentence: the paragraphs either side of a consumed altaffil paragraph are halves
// of one sentence the collector split at the notes (papers/0220): the first ends mid-sentence
// and the next begins lowercase. Join them, carrying the next one's labels to the first.
func rejoinSplitSentence(ctx *core.Ctx, siblings []string, index int) {
	if index == 0 || index+1 >= len(siblings) {
		return
	}
	prev, next := ctx.Node(siblings[index-1]), ctx.Node(siblings[index+1])
	if prev.Type != "paragraph" || next.Type != "paragraph" ||
		ctx.Consumed(prev.ID) || ctx.Consumed(next.ID) || len(ctx.Citations.InBlock(next.ID)) > 0 ||
		slices.Contains(fm(ctx).abstractBlocks, next.ID) {
		return
	}
	before, after := strtext.Strip(markup.Plain(prev)), strtext.Strip(markup.Plain(next))
	if before == "" || after == "" {
		return
	}
	last := []rune(before)[len([]rune(before))-1]
	first := []rune(after)[0]
	if strings.ContainsRune(".?!:;", last) || !unicode.IsLower(first) {
		return
	}
	prev.Content = append(prev.Content, next.Content...)
	ctx.Labels.MoveTargets(next.ID, prev.ID)
	ctx.Consume(next.ID)
}

// altaffilChunks: the paragraph's chunks at its leading affiliation numbers, when every chunk
// is one of the authors' affiliations and every distinct affiliation is chunked: numbered
// affiliation notes and nothing else.
func altaffilChunks(ctx *core.Ctx, node *paperdoc.Node) ([]altaffilNote, bool) {
	affiliations := altaffilAffiliations(ctx)
	if len(affiliations) == 0 {
		return nil, false
	}
	chunks, ok := splitAltaffilChunks(node)
	if !ok {
		return nil, false
	}
	matched := map[string]bool{}
	for _, chunk := range chunks {
		text := markup.ComparableText(ctx.TextWithMath(chunk.spans))
		found := false
		for _, affiliation := range affiliations {
			if affiliation != "" && strings.Contains(text, affiliation) {
				matched[affiliation] = true
				found = true
			}
		}
		if !found {
			return nil, false
		}
	}
	return chunks, len(matched) == len(affiliations)
}

// altaffilAffiliations: the authors' distinct affiliations, comparable, name lines excluded.
func altaffilAffiliations(ctx *core.Ctx) []string {
	affiliations := []string{}
	seen := map[string]bool{}
	for _, author := range fm(ctx).authors {
		for _, affiliation := range author.Affiliations {
			if !seen[affiliation] && !isAuthorName(ctx, affiliation) {
				seen[affiliation] = true
				affiliations = append(affiliations, markup.ComparableText(affiliation))
			}
		}
	}
	return affiliations
}

// splitAltaffilChunks: the paragraph's spans split at their leading affiliation numbers;
// false when text precedes the first number.
func splitAltaffilChunks(node *paperdoc.Node) ([]altaffilNote, bool) {
	chunks := []altaffilNote{}
	current := altaffilNote{owner: node.ID}
	started := false
	for _, span := range node.Content {
		if span.Type == "text" && affiliationNumber(span) {
			if started {
				chunks = append(chunks, current)
			}
			current, started = altaffilNote{owner: node.ID, number: strtext.Strip(strtext.PtrText(span.Text))}, true
			continue
		}
		if !started {
			return nil, false
		}
		current.spans = append(current.spans, span)
	}
	if !started {
		return nil, false
	}
	return append(chunks, current), true
}

// affiliationNumber: a span holding only an affiliation number (" 1", "2"): a chunk's label.
func affiliationNumber(span *paperdoc.Span) bool {
	text := strtext.Strip(strtext.PtrText(span.Text))
	if text == "" || len([]rune(text)) > 2 {
		return false
	}
	for _, char := range text {
		if !unicode.IsDigit(char) {
			return false
		}
	}
	return true
}

// StackedEmailSpans is a short title-page paragraph the author blocks never consumed (its
// front matter names no author of it, papers/0089) whose fields LaTeX stacked with \\ after
// the e-mail: the model's spans hold the e-mail and the address back to back with only the
// space the break left. A break goes after the span holding an address, before the next field.
func StackedEmailSpans(ctx *core.Ctx, node *paperdoc.Node, spans []*paperdoc.Span) []*paperdoc.Span {
	if slices.Contains(fm(ctx).abstractBlocks, node.ID) || len(strtext.Fields(markup.Plain(node))) > 40 {
		return spans
	}
	out := []*paperdoc.Span{}
	for index, span := range spans {
		out = append(out, span)
		if index+1 >= len(spans) || !strings.Contains(plainTextOf(span), "@") {
			continue
		}
		next := spans[index+1]
		if (next.Type == "text" || next.Type == "symbol") && strtext.Strip(plainTextOf(next)) != "" && !next.LineBreak {
			space := " "
			out = append(out, &paperdoc.Span{Type: "text", Text: &space, LineBreak: true})
		}
	}
	return out
}
