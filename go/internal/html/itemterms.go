package html

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The label of a list item (decision 214): the document says where it ends (paperdoc.ItemLabel); a document without that is read by the
// patterns of listlabels.go. The label of a description item is its term, a <dt> of its own.

// termMark stands in the markup of a description item's first block where its label ends, until takeTerm cuts there.
const termMark = "\x00term\x00"

// termCSS sets the term on the first line of its item, where it stood as the first words of the paragraph: the term, the body and the first
// paragraph run in one line, the item has the paragraph's margin above, and the empty block at the paragraph's end its margin below. A term
// with a formula is a block in that line: Orca said "Determining ." without the formula of "Determining $s_5$." (papers3/0817).
const termCSS = `dt.description-term { display: inline; white-space: pre-wrap; }
dt.description-term:has(math) { display: inline-block; }
dt.description-term[data-cell-block] { white-space: normal; }
dt.description-term[aria-hidden] { display: none; }
dt.description-term:not([aria-hidden]) + dd, dt.description-term:not([aria-hidden]) + dd > p:first-of-type { display: inline; }
.list_item:has(> dt.description-term:not([aria-hidden])) { margin-top: 1rem; }
dt.description-term:not([aria-hidden]) + dd > p[data-block]:first-of-type::after { content: ""; display: block; margin-bottom: 1rem; }
`

// labelledSpans are the spans of a block with the label of its list item set apart, the marks of the label's spans, and, in a description
// list, the index of the first span behind the label.
func (p *Paper) labelledSpans(content []*paperdoc.Span) (spans []*paperdoc.Span, marks map[int]listSpanMark, termEnd int) {
	kind, label := p.pendingListKind, p.pendingLabel
	p.pendingListKind, p.pendingLabel = "", nil
	if kind == "" {
		return content, nil, 0
	}
	if label == nil && p.labelsNamed && kind != "bib" && (kind == "desc" || !opensWithHead(content)) {
		return content, nil, 0
	}
	spans, marks, end := p.recordedLabel(content, kind, label)
	if marks == nil {
		spans, marks = p.prepareListSpans(content, kind)
		end = labelSpans(marks)
	}
	if kind != "desc" {
		end = 0
	}
	return spans, marks, end
}

// opensWithHead tells whether an item without a label at its beginning opens with bold words: the head of the theorem or the label of the
// outer item, which TeX sets before the item's label on the same line. They stand in the margin.
func opensWithHead(content []*paperdoc.Span) bool {
	head, rest := splitLeadingBoldTerm(content)
	return len(head) > 0 && len(rest) > 0
}

// recordedLabel sets the label apart that the document names; the marks are nil when it names none, or when the text it ends in is not to
// be cut (a link in it).
func (p *Paper) recordedLabel(content []*paperdoc.Span, kind string, label *paperdoc.ItemLabel) ([]*paperdoc.Span, map[int]listSpanMark, int) {
	before, after := label.Split(content)
	if before == nil {
		return content, nil, 0
	}
	cut := label.Characters > 0
	if cut && !p.listSplitSafe(content[label.Spans]) {
		return content, nil, 0
	}
	spans, marks := slices.Concat(before, after), map[int]listSpanMark{}
	if p.labelHangs(content, kind) {
		spans, marks = p.markExistingLabelSpans(spans, kind, len(before))
	}
	if cut { // the same piece of text as the end of the label
		mark := marks[len(before)]
		mark.cont = true
		marks[len(before)] = mark
	}
	return spans, marks, len(before)
}

// labelHangs tells whether the label stands in the margin. The document does not say how far a description list is indented, which is
// nothing in some (papers4/1082), so there only the bold terms hang, as the patterns read them.
func (p *Paper) labelHangs(content []*paperdoc.Span, kind string) bool {
	if kind != "desc" {
		return true
	}
	_, marks := p.prepareListSpans(content, kind)
	return marks != nil
}

// labelSpans is how many spans the marks give the label.
func labelSpans(marks map[int]listSpanMark) int {
	for index, mark := range marks {
		if mark.attr == "data-list-label-end" {
			return index + 1
		}
	}
	return min(len(marks), 1)
}

// takeTerm keeps the markup before the mark as the term of the description item, and returns the rest. A block with a place or an
// alignment of its own keeps its label.
func (p *Paper) takeTerm(content string, plain bool) string {
	term, rest, found := strings.Cut(content, termMark)
	if !found {
		return content
	}
	if !plain {
		return term + rest
	}
	p.term = term
	return rest
}

// termHTML is the <dt> of a description item, empty and hidden for an item without a label.
func termHTML(term string) string {
	if term == "" {
		return `<dt class="description-term" aria-hidden="true"></dt>`
	}
	return `<dt class="description-term">` + term + `</dt>`
}
