package core

import (
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// Tags is the tag index (decision 204): the printed tags each display carries from tag paragraphs beside it (same
// equation entity), and those paragraphs' labels, built once when the writer indexes the document.
type Tags struct {
	tags, labels map[string][]string
}

// Reset empties the index.
func (t *Tags) Reset() {
	t.tags = map[string][]string{}
	t.labels = map[string][]string{}
}

// Add records a tag paragraph of the display: its tag and its labels.
func (t *Tags) Add(display, tag string, labels []string) {
	t.tags[display] = append(t.tags[display], tag)
	t.labels[display] = append(t.labels[display], labels...)
}

// Of is the display's tags in document order.
func (t *Tags) Of(display string) []string { return t.tags[display] }

// LabelsOf is the labels of the display's tag paragraphs.
func (t *Tags) LabelsOf(display string) []string { return t.labels[display] }

// TagText is the spans' text when they print an equation tag: "(…)", or a bare tag whose content is math
// (\tag*{$\dagger$}); false otherwise.
func (c *Ctx) TagText(spans []*paperdoc.Span) (string, bool) {
	if len(spans) == 0 || slices.ContainsFunc(spans, func(span *paperdoc.Span) bool { return span.Type != "text" && span.Type != "math" }) {
		return "", false
	}
	printed := text.Strip(c.TextWithMath(spans))
	if markup.TagPattern.MatchString(printed) {
		return printed, true
	}
	// A bare tag with no parentheses (\tag*{$\dagger$}, printed as the dagger alone):
	// its math span is the tag's content, so the math stands only here.
	return printed, markup.BareTagText(printed) && slices.ContainsFunc(spans, func(span *paperdoc.Span) bool { return span.Type == "math" })
}

// Lost rescues a formula Typst math cannot express when deferred around its conversion: a loss, and a
// placeholder for the body. Any other panic goes on.
func (c *Ctx) Lost(nodeID string, body *string) {
	recovered := recover()
	if recovered == nil {
		return
	}
	message, ok := markup.RecoverLoss(recovered)
	if !ok {
		panic(recovered)
	}
	c.Losses.Lose(nodeID, message)
	*body = `"[formula]"`
}

// ParentIndex maps each node to its parent in the document tree.
type ParentIndex struct {
	of map[string]string
}

// NewParents is an index holding the map given (the writer builds it from the document when it indexes).
func NewParents(of map[string]string) *ParentIndex { return &ParentIndex{of: of} }

// ID is the node's parent and whether it has one.
func (p *ParentIndex) ID(id string) (string, bool) {
	parent, ok := p.of[id]
	return parent, ok
}

// Of is the node's parent, "" for none.
func (p *ParentIndex) Of(id string) string { return p.of[id] }

// Set records the node's parent.
func (p *ParentIndex) Set(id, parent string) { p.of[id] = parent }
