package tables

// Paragraphs of a paragraph cell. TeX sets the text of a p, m or b column as paragraphs of the cell itself, and the reading
// holds each \par of such a cell in a block of its own; the collector marks only the paragraphs of a box set again inside
// another paragraph. The spans of the cell alone read as one line of text: "Matrices 4 × 4.16 parameters." for two printed
// lines (papers3/0640).

// paragraphsApart is the content of a cell with a space between two of its paragraphs, and the later one marked as a
// paragraph start (cellBlocks makes a block of it). A cell of another kind gets the break of blockBreaks alone: boxes set side
// by side in it are blocks too.
func (e *rich) paragraphsApart(content []*Span, blocks map[*Span]int) []*Span {
	if len(content) == 0 || !e.paragraphCell(e.origin(content[0]).Cell) {
		return blockBreaks(content, blocks)
	}
	result := make([]*Span, 0, len(content)+2)
	for index, sp := range content {
		if index > 0 && e.startsParagraph(blocks[content[index-1]], blocks[sp]) {
			result = append(result, &Span{Type: "text", Text: " ", HasText: true})
			e.markParagraph(sp)
		}
		result = append(result, sp)
	}
	return result
}

// paragraphKind is whether a column of the kind sets its cells as paragraphs.
func paragraphKind(kind string) bool { return kind == "p" || kind == "m" || kind == "b" }

// paragraphCell is whether a cell the stream declares is of such a column.
func (e *rich) paragraphCell(id any) bool {
	cell, declared := e.cells[key(id)]
	return declared && paragraphKind(cell.Kind)
}

// startsParagraph: the block after another one is a paragraph of its own. A displayed formula stands inside the paragraph
// around it, on lines of its own already.
func (e *rich) startsParagraph(previous, next int) bool {
	return previous != next && !e.blocks[previous].Display && !e.blocks[next].Display
}

// markParagraph marks the span as the first of a paragraph; the origin is shared with no other span.
func (e *rich) markParagraph(sp *Span) {
	origin := e.origin(sp)
	origin.ParagraphStart = true
	e.origins[sp] = &origin
}
