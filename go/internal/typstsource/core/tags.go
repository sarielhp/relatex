package core

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// Tags is the tag index (decision 204): the printed tags each display carries from tag paragraphs beside it (same
// equation entity), and those paragraphs' labels, built once when the writer indexes the document.
type Tags struct {
	tags   map[string][]printedTag
	labels map[string][]string
}

// printedTag is one tag paragraph's tag: its text and the spans that print it.
type printedTag struct {
	text  string
	spans []*paperdoc.Span
}

// Reset empties the index.
func (t *Tags) Reset() {
	t.tags = map[string][]printedTag{}
	t.labels = map[string][]string{}
}

// Add records a tag paragraph of the display: its tag, the spans that print it and its labels.
func (t *Tags) Add(display, tag string, spans []*paperdoc.Span, labels []string) {
	t.tags[display] = append(t.tags[display], printedTag{tag, spans})
	t.labels[display] = append(t.labels[display], labels...)
}

// Of is the display's tags in document order.
func (t *Tags) Of(display string) []string {
	var texts []string
	for _, tag := range t.tags[display] {
		texts = append(texts, tag.text)
	}
	return texts
}

// SpansOf is the spans that print the display's first tag, none for a display without one.
func (t *Tags) SpansOf(display string) []*paperdoc.Span {
	if tags := t.tags[display]; len(tags) > 0 {
		return tags[0].spans
	}
	return nil
}

// LabelsOf is the labels of the display's tag paragraphs.
func (t *Tags) LabelsOf(display string) []string { return t.labels[display] }

// TagText is the spans' text when they print an equation tag: "(…)", or a bare tag whose content is math
// (\tag*{$\dagger$}); false otherwise. A tag can hold a link, \tag{by \ref{a}} (books/0004).
func (c *Ctx) TagText(spans []*paperdoc.Span) (string, bool) {
	if len(spans) == 0 || slices.ContainsFunc(spans, func(span *paperdoc.Span) bool {
		return span.Type != "text" && span.Type != "math" && span.Type != "reference"
	}) {
		return "", false
	}
	printed := text.Strip(c.tagWords(spans))
	if markup.TagPattern.MatchString(printed) {
		return printed, true
	}
	// A bare tag with no parentheses (\tag*{$\dagger$}, printed as the dagger alone):
	// its math span is the tag's content, so the math stands only here.
	return printed, markup.BareTagText(printed) && slices.ContainsFunc(spans, func(span *paperdoc.Span) bool { return span.Type == "math" })
}

// tagWords is what the spans of a tag print, its links too.
func (c *Ctx) tagWords(spans []*paperdoc.Span) string {
	var words strings.Builder
	for _, span := range spans {
		if span.Type == "reference" {
			words.WriteString(text.PtrText(span.Text))
			continue
		}
		words.WriteString(c.TextWithMath([]*paperdoc.Span{span}))
	}
	return words.String()
}

// Lost rescues a formula Typst math cannot express when deferred around its conversion: a loss, and a
// placeholder for the body. Any other panic goes on. What a written formula leaves out is a loss too.
func (c *Ctx) Lost(nodeID string, body *string) {
	recovered := recover()
	if recovered == nil {
		c.LeftOut(nodeID)
		return
	}
	message, ok := markup.RecoverLoss(recovered)
	if !ok {
		panic(recovered)
	}
	c.Losses.Lose(nodeID, message)
	*body = `"[formula]"`
}

// LeftOut records what the formula of the node, just written, leaves out: a loss, once in a pass.
func (c *Ctx) LeftOut(nodeID string) {
	if reason := c.Math.TakeLost(); reason != "" {
		c.Losses.LoseOnce(nodeID, reason)
	}
}

// treePlace is where a node stands: its parent and the child behind it, "" for none.
type treePlace struct{ parent, next string }

// ParentIndex maps each node to its place in the document tree.
type ParentIndex struct {
	places map[string]treePlace
}

// Next is the child behind id in its parent's sequence, "" for none.
func (p *ParentIndex) Next(id string) string { return p.places[id].next }

// NewParents is an index of the parents given alone: it knows no sequence.
func NewParents(of map[string]string) *ParentIndex {
	places := make(map[string]treePlace, len(of))
	for id, parent := range of {
		places[id] = treePlace{parent: parent}
	}
	return &ParentIndex{places}
}

// IndexTree is the index of the children of the nodes with the ids. Of a node that several have the last one counts, and of one that a node
// has twice its first place.
func IndexTree(ids []string, children func(id string) []string) *ParentIndex {
	places := map[string]treePlace{}
	for _, parent := range ids {
		sequence := children(parent)
		for at, id := range sequence {
			place, known := places[id]
			if known && place.parent == parent {
				continue
			}
			place = treePlace{parent: parent}
			if at+1 < len(sequence) {
				place.next = sequence[at+1]
			}
			places[id] = place
		}
	}
	return &ParentIndex{places}
}

// ID is the node's parent and whether it has one.
func (p *ParentIndex) ID(id string) (string, bool) {
	place, ok := p.places[id]
	return place.parent, ok
}

// Of is the node's parent, "" for none.
func (p *ParentIndex) Of(id string) string { return p.places[id].parent }
