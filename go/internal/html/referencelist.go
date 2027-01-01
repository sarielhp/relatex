package html

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The references as a list (decision 095, amendment 8): a screen reader says how many entries there are and moves between
// them. The entries stay paragraphs, in a list by their roles alone, so the page looks the same. The runs are those of
// the tagged PDF's list (pdftag/labels.go), so both have the same entries.

// referenceLabel opens a bibliography entry: its key or number in brackets ("[Gup00]", "[12]").
var referenceLabel = regexp.MustCompile(`\A\s*\[[^\]\s]{1,16}\](\s+|\z)`)

// namesLabel is the label of an entry of the bibliography that names its authors in words.
var namesLabel = regexp.MustCompile(`\A\s*\[\pL[^\[\]]{1,79}\](\s+|\z)`)

// namesOpen is the beginning of such a label.
var namesOpen = regexp.MustCompile(`\A\s*\[\pL[^\[\]]*\z`)

// referenceItem is an entry of a list: the children from first to last.
type referenceItem struct{ first, last int }

// listedReferences is the markup before and behind each child that begins or ends an entry of a list: the children's runs
// of at least two entries, and an entry alone under a heading the bibliography goes on under. An entry stands in an item, where the marker of a page that begins with it has a place too. A
// run ends at the bounds of the bibliography's wrapper.
func (p *Paper) listedReferences(node *paperdoc.Node) (before, after map[int]string) {
	parent, first, last, wrapped := p.bibliographyRun()
	wrapped = wrapped && parent == node.ID
	before, after = map[int]string{}, map[int]string{}
	run, listed := []referenceItem{}, false
	closeRun := func() {
		if len(run) > 1 || len(run) == 1 && listed && p.underHeading(node, run[0].first) {
			listed = true
			for _, item := range run {
				before[item.first], after[item.last] = `<div role="listitem">`, "</div>"
				p.noteEntryEnd(node.Children[item.first : item.last+1])
			}
			before[run[0].first] = `<div role="list">` + before[run[0].first]
			after[run[len(run)-1].last] += "</div>"
		}
		run = run[:0]
	}
	for index, child := range node.Children {
		if wrapped && (index == first || index == last+1) {
			closeRun()
		}
		switch {
		case len(run) > 0 && p.continuesReference(node.Children[run[len(run)-1].first], child):
			run[len(run)-1].last = index
		case p.opensReference(child):
			run = append(run, referenceItem{first: index, last: index})
		default:
			closeRun()
		}
	}
	closeRun()
	return before, after
}

// noteEntryEnd records the last paragraph of an entry of several, for its back links.
func (p *Paper) noteEntryEnd(blocks []string) {
	last := len(blocks) - 1
	for last > 0 && p.doc.Nodes[blocks[last]].Type != "paragraph" {
		last--
	}
	if last == 0 {
		return
	}
	if p.entryEnds == nil {
		p.entryEnds = map[string]string{}
	}
	p.entryEnds[blocks[0]] = blocks[last]
}

// underHeading tells whether the child is an entry the model marks and stands right behind a heading ("References II").
func (p *Paper) underHeading(node *paperdoc.Node, index int) bool {
	return index > 0 && p.doc.Nodes[node.Children[index-1]].Type == "heading" && entryNumber(p.doc.Nodes[node.Children[index]]) > 0
}

// opensReference tells whether the node is a paragraph the model marks as a bibliography entry, or one that opens with a
// label in brackets.
func (p *Paper) opensReference(identifier string) bool {
	node := p.doc.Nodes[identifier]
	if node == nil || node.Type != "paragraph" || len(node.Content) == 0 ||
		(node.Content[0].Type != "text" && node.Content[0].Type != "rule") ||
		slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool { return span.Type == "table_grid" }) {
		return false
	}
	return entryNumber(node) > 0 || opensWithLabel(node)
}

// continuesReference tells whether the node is a further paragraph or a display of the entry that begins with the other; it may open
// with a word in brackets, "[Preprint]".
func (p *Paper) continuesReference(opening, identifier string) bool {
	entry, node := entryNumber(p.doc.Nodes[opening]), p.doc.Nodes[identifier]
	return entry > 0 && node != nil && entryNumber(node) == entry &&
		(node.Type == "display_math" || node.Type == "paragraph")
}

// entryNumber is the number of the bibliography entry the node's content begins in, 0 for none.
func entryNumber(node *paperdoc.Node) int64 {
	for _, span := range node.Content {
		if span == nil {
			continue
		}
		if span.BibliographyEntry != nil {
			return *span.BibliographyEntry
		}
		if span.Type == "rule" || (span.Type == "text" && span.Text != nil && strings.TrimSpace(*span.Text) == "") {
			continue
		}
		return 0
	}
	return 0
}

func opensWithLabel(node *paperdoc.Node) bool {
	return len(node.Content) > 0 && node.Content[0].Text != nil && referenceLabel.MatchString(*node.Content[0].Text)
}

// bibDashRuleIndex returns the index of a bibliography entry's leading horizontal same-author rule
// span, or -1 if none. Rules in prose, form fields, tables, or overlay fills return -1.
func bibDashRuleIndex(content []*paperdoc.Span) int {
	if !slices.ContainsFunc(content, func(s *paperdoc.Span) bool { return s != nil && s.BibliographyEntry != nil && *s.BibliographyEntry > 0 }) {
		return -1
	}
	i := 0
	if len(content) > 0 && content[0] != nil && content[0].Type == "text" && content[0].Text != nil {
		if cut, ok := matchBibPrefix(*content[0].Text, content[0].BibliographyEntry); ok && cut == len(*content[0].Text) {
			i = 1
		} else if end, _, ok := findDelimitedMultiSpan(content, "[", "]"); ok {
			i = end
		}
	}
	for i < len(content) && content[i] != nil && content[i].Type == "text" && content[i].Text != nil &&
		strings.TrimSpace(*content[i].Text) == "" {
		i++
	}
	if i < len(content) && isHorizontalBibRule(content[i]) {
		return i
	}
	return -1
}

func isHorizontalBibRule(span *paperdoc.Span) bool {
	if span == nil || span.Type != "rule" || span.Extra["frame_hidden"] == true {
		return false
	}
	if span.MarginLeftSP != nil || span.MarginRightSP != nil || span.Extra["margin_left_sp"] != nil {
		return false
	}
	w := ruleDimSP(span.WidthSP, span.Extra, "width_sp")
	h := ruleDimSP(span.HeightSP, span.Extra, "height_sp")
	d := ruleDimSP(span.DepthSP, span.Extra, "depth_sp")
	return w > 0 && h+d > 0 && w > h+d
}

func ruleDimSP(val *int64, extra map[string]any, key string) int64 {
	if val != nil {
		return *val
	}
	if v, ok := extra[key].(int64); ok {
		return v
	}
	return 0
}
