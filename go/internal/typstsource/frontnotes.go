package typstsource

import (
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// indexFrontNotices: a short front paragraph standing between the title blocks and the first
// author block (\IEEEspecialpapernotice's "(Invited Paper)", papers5/1445) prints there, in the
// front matter, in its own place: left unconsumed it would print after the whole author block.
func (e *exporter) indexFrontNotices() {
	e.frontNotices = []string{}
	if len(e.titleBlocks) == 0 || len(e.authorBlocks) == 0 {
		return
	}
	afterTitle := false
	for _, id := range e.frontBlocks {
		if id == e.authorBlocks[0] {
			break
		}
		if slices.Contains(e.titleBlocks, id) {
			afterTitle = true
			continue
		}
		if !afterTitle || e.consumed[id] || e.emailLines[id] || slices.Contains(e.abstractBlocks, id) || id == e.abstractHeadingBlock {
			continue
		}
		node := e.node(id)
		if node.Type != "paragraph" || len(fields(plain(node))) > 40 {
			continue
		}
		e.frontNotices = append(e.frontNotices, id)
		e.consumed[id] = true
	}
}

// indexAltaffilNotes: a paragraph of numbered affiliation notes (\altaffiltext in emulateapj,
// papers/0220) the model set among the first section's paragraphs, splitting a body sentence:
// LaTeX prints them as footnotes of the title page. Consume the paragraph and keep each chunk
// as a footnote the front matter writes; its neighbours, halves of one split sentence, rejoin.
func (e *exporter) indexAltaffilNotes() {
	lists := [][]string{e.frontBlocks}
	for _, id := range e.node(e.document.Root).Children {
		if e.node(id).Type == "section" {
			lists = append(lists, e.node(id).Children)
			break
		}
	}
	for _, siblings := range lists {
		for index, id := range siblings {
			if e.consumed[id] || slices.Contains(e.abstractBlocks, id) || slices.Contains(e.titleBlocks, id) ||
				slices.Contains(e.authorBlocks, id) || e.emailLines[id] {
				continue
			}
			node := e.node(id)
			if node.Type != "paragraph" {
				continue
			}
			chunks, ok := e.altaffilChunks(node)
			if !ok {
				continue
			}
			e.altaffilNotes = append(e.altaffilNotes, chunks...)
			e.consumed[id] = true
			e.rejoinSplitSentence(siblings, index)
		}
	}
}

// rejoinSplitSentence: the paragraphs either side of a consumed altaffil paragraph are halves
// of one sentence the collector split at the notes (papers/0220): the first ends mid-sentence
// and the next begins lowercase. Join them, carrying the next one's labels to the first.
func (e *exporter) rejoinSplitSentence(siblings []string, index int) {
	if index == 0 || index+1 >= len(siblings) {
		return
	}
	prev, next := e.node(siblings[index-1]), e.node(siblings[index+1])
	if prev.Type != "paragraph" || next.Type != "paragraph" ||
		e.consumed[prev.ID] || e.consumed[next.ID] || len(e.bibliography[next.ID]) > 0 ||
		slices.Contains(e.abstractBlocks, next.ID) {
		return
	}
	before, after := strip(plain(prev)), strip(plain(next))
	if before == "" || after == "" {
		return
	}
	last := []rune(before)[len([]rune(before))-1]
	first := []rune(after)[0]
	if strings.ContainsRune(".?!:;", last) || !unicode.IsLower(first) {
		return
	}
	prev.Content = append(prev.Content, next.Content...)
	e.labelsByTarget[prev.ID] = append(e.labelsByTarget[prev.ID], e.labelsByTarget[next.ID]...)
	delete(e.labelsByTarget, next.ID)
	e.consumed[next.ID] = true
}

// altaffilChunks: the paragraph's chunks at its leading affiliation numbers, when every chunk
// is one of the authors' affiliations and every distinct affiliation is chunked: numbered
// affiliation notes and nothing else.
func (e *exporter) altaffilChunks(node *paperdoc.Node) ([]altaffilNote, bool) {
	affiliations := e.altaffilAffiliations()
	if len(affiliations) == 0 {
		return nil, false
	}
	chunks, ok := splitAltaffilChunks(node)
	if !ok {
		return nil, false
	}
	matched := map[string]bool{}
	for _, chunk := range chunks {
		text := comparableText(e.textWithMath(chunk.spans))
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
func (e *exporter) altaffilAffiliations() []string {
	affiliations := []string{}
	seen := map[string]bool{}
	for _, author := range e.authors {
		for _, affiliation := range author.affiliations {
			if !seen[affiliation] && !e.isAuthorName(affiliation) {
				seen[affiliation] = true
				affiliations = append(affiliations, comparableText(affiliation))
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
			current, started = altaffilNote{owner: node.ID, number: strip(ptrText(span.Text))}, true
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
	text := strip(ptrText(span.Text))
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

// stackedEmailSpans: a short title-page paragraph the author blocks never consumed (its
// front matter names no author of it, papers/0089) whose fields LaTeX stacked with \\ after
// the e-mail: the model's spans hold the e-mail and the address back to back with only the
// space the break left. A break goes after the span holding an address, before the next field.
func (e *exporter) stackedEmailSpans(node *paperdoc.Node, spans []*paperdoc.Span) []*paperdoc.Span {
	if slices.Contains(e.abstractBlocks, node.ID) || len(fields(plain(node))) > 40 {
		return spans
	}
	out := []*paperdoc.Span{}
	for index, span := range spans {
		out = append(out, span)
		if index+1 >= len(spans) || !strings.Contains(plainTextOf(span), "@") {
			continue
		}
		next := spans[index+1]
		if (next.Type == "text" || next.Type == "symbol") && strip(plainTextOf(next)) != "" && !next.LineBreak {
			space := " "
			out = append(out, &paperdoc.Span{Type: "text", Text: &space, LineBreak: true})
		}
	}
	return out
}
