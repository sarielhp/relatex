package pdftag

import "github.com/sarielhp/relatex/internal/frontpage"

// markAbstractWord finds the word the class prints over the abstract, which is a heading as on the page (decision 088,
// amendment 6), of the rank of a section's as nothing stands above it but the title. A word run in is taken as a run-in
// title of one span (runin.go).
func (d *document) markAbstractWord() {
	word := frontpage.AbstractWordOf(d.BlockOrder, d.Frontmatter.AbstractBlocks, d.abstractSpans, func(id string) bool { return d.Nodes[id].Type == "heading" })
	if !word.RunIn {
		d.abstractWord = word.Block
		return
	}
	paragraph := d.Nodes[word.Block]
	if !paragraph.Semantics.Runin {
		paragraph.Semantics.Runin, paragraph.Semantics.TitleSpans = true, 1
		d.Nodes[word.Block] = paragraph
	}
}

// abstractSpans are a paragraph's spans as the rule reads them.
func (d *document) abstractSpans(id string) []frontpage.AbstractSpan {
	paragraph := d.Nodes[id]
	if paragraph.Type != "paragraph" {
		return nil
	}
	spans := make([]frontpage.AbstractSpan, len(paragraph.Content))
	for index, item := range paragraph.Content {
		spans[index] = frontpage.AbstractSpan{Type: item.Type, Text: item.Text, Font: item.Style.Font}
	}
	return spans
}

// handLevel is the level of a line set by hand as a heading (decision 247), 0 for any other block.
func (d *document) handLevel(id string) int {
	for _, heading := range d.Metadata.InferredHeadings {
		if heading.Block == id {
			return heading.Level
		}
	}
	return 0
}
