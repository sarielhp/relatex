package html

import (
	"strconv"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The word a class prints over the abstract is announced as a heading and looks as before (decision 088, amendment 6): a
// paragraph of its own keeps its element and takes the heading's role and level, and a word run in is a run-in title of
// one span (runin.go). It is no node of type heading, so the contents and the EPUB's navigation, which list those, do
// not name it.

// abstractWord is where the document prints the word over its abstract, typed or set by hand.
func (p *Paper) abstractWord() frontpage.AbstractWord {
	if p.abstractHead == nil {
		front, _ := p.doc.FrontmatterRecord()
		blocks, _ := front["abstract_blocks"].([]any)
		abstract := make([]string, 0, len(blocks))
		for _, block := range blocks {
			if id, ok := block.(string); ok {
				abstract = append(abstract, id)
			}
		}
		word := frontpage.AbstractWordOf(p.doc.MainBlockOrder, abstract, p.abstractSpans, func(id string) bool {
			node := p.doc.Nodes[id]
			return node != nil && node.Type == "heading"
		})
		p.abstractHead = &word
	}
	return *p.abstractHead
}

// abstractSpans are a paragraph's spans as the rule reads them.
func (p *Paper) abstractSpans(identifier string) []frontpage.AbstractSpan {
	node := p.doc.Nodes[identifier]
	if node == nil || node.Type != "paragraph" {
		return nil
	}
	spans := make([]frontpage.AbstractSpan, len(node.Content))
	for index, span := range node.Content {
		spans[index].Type = span.Type
		if span.Text != nil {
			spans[index].Text = *span.Text
		}
		if span.Style != nil && span.Style.FontID != nil {
			spans[index].Font = *span.Style.FontID
		}
	}
	return spans
}

// handRole is the heading's role and level on a paragraph that is one for the eye: the word over the abstract, or a line set by hand
// (decision 247); "" for any other.
func (p *Paper) handRole(identifier string) string {
	if p.handLevels == nil {
		p.handLevels = p.doc.InferredHeadingLevels()
	}
	if level := p.handLevels[identifier]; level > 0 {
		return ` role="heading" aria-level="` + strconv.Itoa(min(level+1, 6)) + `"`
	}
	if word := p.abstractWord(); word.RunIn || word.Block != identifier {
		return ""
	}
	return ` role="heading" aria-level="` + strconv.Itoa(p.runinLevel(identifier)) + `"`
}

// titleSpans is how many of a paragraph's first spans are a title run in: a run-in heading's, or the word over the
// abstract.
func (p *Paper) titleSpans(identifier string, node *paperdoc.Node) int {
	if spans := RuninSpansNode(node); spans > 0 {
		return spans
	}
	if word := p.abstractWord(); word.RunIn && word.Block == identifier {
		return 1
	}
	return 0
}
