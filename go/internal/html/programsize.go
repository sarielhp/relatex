package html

import (
	"cmp"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A line of an algorithm that is one formula has no words that tell its size, and its number may have a size of its own. In an algorithm in
// small type such a line stood at the size of the page's text among small ones (papers4/1024). It has the size of the algorithm's words.

// programSize is the size in sp of the words of the algorithm a paragraph belongs to, 0 where it prints none.
func (p *Paper) programSize(node *paperdoc.Node) int64 {
	if p.programSizes == nil {
		p.programSizes = p.readProgramSizes()
	}
	return p.programSizes[node.ID]
}

// readProgramSizes are the sizes of the words of the document's algorithms, by paragraph.
func (p *Paper) readProgramSizes() map[string]int64 {
	sizes := map[string]int64{}
	if p.doc == nil {
		return sizes
	}
	for _, lines := range p.programs() {
		letters := map[int64]int{}
		for _, line := range lines {
			countWords(letters, paperdoc.ForcedLines(line.node.Content)[line.at], line.node.ProgramLines[line.at])
		}
		most := int64(0)
		for size, count := range letters {
			if order := cmp.Compare(count, letters[most]); order > 0 || order == 0 && size > most {
				most = size
			}
		}
		for _, line := range lines {
			sizes[line.node.ID] = most
		}
	}
	return sizes
}

// countWords adds the letters of a line's words behind its number to letters, by their size.
func countWords(letters map[int64]int, content []*paperdoc.Span, line paperdoc.ProgramLine) {
	number := int64(0)
	if line.NumberSP != nil {
		number = line.NumberLength
	}
	for _, span := range content {
		if paperdoc.BlankSpan(span) {
			continue
		}
		size := paperdoc.TextSize(span)
		if number > 0 && size > 0 && numberFits(span, number) {
			_, span = cutNumber(span, number)
		}
		number = 0
		if size > 0 && span != nil {
			letters[size] += utf8.RuneCountInString(*span.Text)
		}
	}
}
