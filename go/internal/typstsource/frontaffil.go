package typstsource

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Affiliation labelling (frontaffil.go, split from front.go): the distinct affiliations in
// printed order, each with the mark the model printed with it in the author blocks.

// affiliationList: the distinct affiliations in the order their first author prints them, each
// with the mark the model printed with it (none when the model gives none: a label is never
// computed). An affiliation that only repeats an author's name (amsart's address block names) is
// no affiliation.
func (e *exporter) affiliationList() (order []string, labels map[string][]markPart) {
	seen := map[string]bool{}
	for _, author := range e.authors {
		for _, affiliation := range author.affiliations {
			if !seen[affiliation] && !e.isAuthorName(affiliation) && e.printedInAuthorBlocks(affiliation) {
				seen[affiliation] = true
				order = append(order, affiliation)
			}
		}
	}
	return order, e.affiliationMarks(order)
}

// isAuthorName: the line is an author's name (with a title or a colon), not an affiliation.
func (e *exporter) isAuthorName(line string) bool {
	extra := map[string]bool{"ph": true, "d": true, "dr": true, "prof": true, "professor": true, "mr": true, "ms": true}
	for _, author := range e.authors {
		name := map[string]bool{}
		for _, word := range wordPattern.FindAllString(downcase(author.name), -1) {
			name[word] = true
		}
		words := wordPattern.FindAllString(downcase(line), -1)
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
func (e *exporter) affiliationMarks(order []string) map[string][]markPart {
	labels := map[string][]markPart{}
	flats := map[string]string{}
	for _, affiliation := range order {
		flats[affiliation] = comparableText(affiliation)
	}
	for _, id := range e.authorBlocks {
		e.affiliationMarksIn(rowSpans(e.node(id).Content), order, flats, labels)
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
func (e *exporter) affiliationMarksIn(spans []*paperdoc.Span, order []string, flats map[string]string, labels map[string][]markPart) {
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
			pending, stale = e.pendingMathMark(span, pending, stale), 0
		case "text", "symbol":
			pending, stale, leading = e.labelAtText(spans, index, span, pending, stale, leading, order, flats, labels)
		}
	}
}

// pendingMathMark: a math mark joins the pending run (dropping the stale run before a blank
// span); a non-mark math span clears it.
func (e *exporter) pendingMathMark(span *paperdoc.Span, pending []markPart, stale int) []markPart {
	if len(mathMarks(e.mathText(span))) == 0 {
		return nil
	}
	if stale > 0 {
		pending = pending[stale:]
	}
	return append(pending, markPart{text: strip(e.mathText(span)), span: span})
}

// labelAtText: at a text span, the pending marks (with a leading mark word of the span) label
// the affiliation whose text starts here (or, at the block's head, is contained here). Returns
// the cleared run state; a blank span only marks the run stale.
func (e *exporter) labelAtText(spans []*paperdoc.Span, index int, span *paperdoc.Span, pending []markPart, stale int, leading bool, order []string, flats map[string]string, labels map[string][]markPart) ([]markPart, int, bool) {
	text := ptrText(span.Text)
	if strip(text) == "" {
		if len(pending) > 0 {
			stale = len(pending)
		}
		return pending, stale, leading
	}
	candidate, remainder := leadingTextMark(slices.Clone(pending), text, ptrText(span.Script) == "super")
	if len(candidate) > 0 {
		following := spans[index+1:]
		suffix := comparableText(remainder + " " + remainingText(directlyFollowing(following)))
		if affiliation := affiliationStartingAt(suffix, order, flats, labels, true); affiliation != "" {
			labels[affiliation] = candidate
		} else if leading {
			suffix = comparableText(remainder + " " + remainingText(following))
			if affiliation := affiliationStartingAt(suffix, order, flats, labels, false); affiliation != "" {
				labels[affiliation] = candidate
			}
		}
	}
	return nil, 0, false
}

// directlyFollowing: the spans up to the next line break or the next span that is only marks:
// a mark labels the text printed right after it, never text past another mark or a line.
func directlyFollowing(spans []*paperdoc.Span) []*paperdoc.Span {
	for index, span := range spans {
		if span.LineBreak {
			return spans[:index]
		}
		if span.Type == "text" && strip(ptrText(span.Text)) != "" {
			if tokens, ok := markTokens(ptrText(span.Text), ptrText(span.Script) == "super"); ok && len(tokens) > 0 {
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
			text.WriteString(ptrText(span.Text) + " ")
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

// leadingTextMark: a first word that is a mark ("1 Institute") joins the marks.
func leadingTextMark(marks []markPart, text string, raised bool) ([]markPart, string) {
	words := strings.Fields(text)
	if len(words) == 0 {
		return marks, text
	}
	if tokens, ok := markTokens(words[0], raised); ok && len(tokens) > 0 {
		return appendTokens(marks, tokens), strings.Join(words[1:], " ")
	}
	return marks, text
}

// printedInAuthorBlocks: the line (an affiliation, an address) is what the consumed author blocks
// printed: an address as written, an affiliation by at least 60% of its words. A line the source
// printed elsewhere (in a note, say) or nowhere is not printed again by the author block.
func (e *exporter) printedInAuthorBlocks(line string) bool {
	var text strings.Builder
	for _, id := range e.authorBlocks {
		for _, span := range blockSpans(e.node(id)) {
			if span.Type == "text" || span.Type == "symbol" {
				text.WriteString(ptrText(span.Text) + " ")
			}
		}
	}
	lowered := downcase(text.String())
	if strings.Contains(lowered, downcase(line)) {
		return true
	}
	words := wordPattern.FindAllString(downcase(line), -1)
	have := map[string]bool{}
	for _, word := range wordPattern.FindAllString(lowered, -1) {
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
