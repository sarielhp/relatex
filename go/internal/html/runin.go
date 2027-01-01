package html

import (
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A run-in heading (\paragraph, a class's run-in \subsubsection) is set at the start of its
// paragraph, so its title cannot be a heading element: an h4 inside a p ends the p. Its title
// spans are a span with role="heading" and aria-level (decision 088, amendment 1): a real heading
// for assistive technology, in the paragraph's line, so the page looks as before.

// runinTitle is the title a paragraph's content opens with: its first spans and their level.
type runinTitle struct {
	spans int
	level int
}

// edge is what the content list writes before its span at index: the title's opening before the
// first span and its closing after the last.
func (t runinTitle) edge(index int) string {
	switch {
	case t.spans == 0:
		return ""
	case index == 0:
		return `<span class="runin-heading" role="heading" aria-level="` + strconv.Itoa(t.level) + `">`
	case index == t.spans:
		return "</span>"
	}
	return ""
}

// RuninSpansNode is how many of a paragraph's first spans are a run-in heading's title, 0 for none.
func RuninSpansNode(node *paperdoc.Node) int {
	if node == nil || node.Semantics == nil || node.Semantics.Runin == nil || !*node.Semantics.Runin {
		return 0
	}
	var count int
	if node.Semantics.TitleSpans != nil {
		count = int(*node.Semantics.TitleSpans)
	} else if value, ok := numberOf(node.Semantics.Extra["title_spans"]); ok {
		count = int(value)
	} else {
		return 0
	}
	if count > len(node.Content) {
		return 0
	}
	return count
}

// formatNumberedRunin formats the title spans of a numbered run-in heading without its full stop; "" for any other.
func formatNumberedRunin(node *paperdoc.Node, format func(*paperdoc.Node) string) string {
	spans := RuninSpansNode(node)
	if spans == 0 || node.Semantics.PrintedNumber == nil || *node.Semantics.PrintedNumber == "" {
		return ""
	}
	return strings.TrimSuffix(strings.TrimSpace(format(&paperdoc.Node{Content: node.Content[:spans]})), ".")
}

// numberedRunin is the title of a paragraph that opens with one that has a number, without its full stop; "" for any other. A title
// with no number (\paragraph) opens a paragraph, not a part of the paper that a list of contents names.
func (p *Paper) numberedRunin(node *paperdoc.Node) string {
	return formatNumberedRunin(node, p.headingText)
}

// numberedRuninHTML is numberedRunin formatted for the table of contents with subscripts and superscripts.
func (p *Paper) numberedRuninHTML(node *paperdoc.Node) string {
	return formatNumberedRunin(node, p.headingContentsHTML)
}

// runinRanks are the ranks (LaTeX's levels) of the run-in titles a section has open: amsart's 2.1.1 stands under its 2.1, and both open
// paragraphs of one section.
type runinRanks []int64

// enter opens a title of a rank and is how many it stands under; one without a rank stands under none.
func (open *runinRanks) enter(rank int64) int {
	if rank <= 0 {
		return 0
	}
	above := len(*open)
	for above > 0 && (*open)[above-1] >= rank {
		above--
	}
	*open = append((*open)[:above], rank)
	return above
}

func rankOf(node *paperdoc.Node) int64 {
	if node.Semantics == nil || node.Semantics.Level == nil {
		return 0
	}
	return *node.Semantics.Level
}

// runinTitleOf is a paragraph's run-in title: one level below the heading of the sections around
// it (h(2 + their number), at most 6) and the run-in titles it stands under, so the levels never skip.
func (p *Paper) runinTitleOf(identifier string, node *paperdoc.Node) runinTitle {
	spans := p.titleSpans(identifier, node)
	if spans == 0 {
		return runinTitle{}
	}
	return runinTitle{spans: spans, level: p.runinLevel(identifier)}
}

// runinLevel is the level of a heading that opens no section of its own.
func (p *Paper) runinLevel(identifier string) int {
	p.headingTag(identifier)
	return min(max(2+p.headingDepths[identifier], 2), 6)
}
