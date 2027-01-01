package papersource

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// Some authors set each line of an address as a paragraph of its own (\noindent lines behind the references, papers5/1389): short lines
// right under each other, which are one block for the reader. Such a paragraph is marked as close to the one before it. The paragraphs of
// a text in a class without \parskip stand as near to each other in print, and stay unmarked: there the indent tells where a new one
// begins, and the page, which has no indents, needs its room between them. So the mark is for paragraphs of one line without an indent,
// behind one that ended before its line was full. And for the lines of a title: centred ones in letters larger than those of the text, which
// TeX sets as paragraphs of their own when the author ends them with \ (papers3/0563, papers6/0038).

const (
	// usualLineRatio is the distance of two lines in sizes of their font where no paragraph of the text has two lines to tell.
	usualLineRatio = 1.25
	// lineRatioRoom is how much more than the usual distance still is that of two lines.
	lineRatioRoom = 1.08
	// titleSize is from how many times the size of the text on centred lines are those of a title.
	titleSize = 1.15
	// sameLeftBP is how far, in bp, the left edges of two lines of one block may differ, by the side bearings of their letters.
	sameLeftBP = 1.5
)

// markCloseLines marks each paragraph TeX printed on the line right behind the paragraph before it, in one block of short lines.
func (r *lineReader) markCloseLines(document *paperdoc.Document, columns []reading.Extent) {
	inFloat, limit := floatDescendants(document), r.lineRatio(document)*lineRatioRoom
	edges := r.leftEdges(document)
	for _, parent := range document.Nodes {
		if parent == nil || parent.Type == "code" { // the page sets the lines of a listing itself
			continue
		}
		for index := 1; index < len(parent.Children); index++ {
			before, node := document.Nodes[parent.Children[index-1]], document.Nodes[parent.Children[index]]
			switch {
			case inFloat[parent.Children[index]] || before == nil || node == nil || before.RuleAfter != nil:
			case r.titleLine(document, before) && r.titleLine(document, node):
				node.Close = r.nextTitleLine(before.ID, node.ID, limit)
			case r.lineOfBlock(before, columns, edges) && r.lineOfBlock(node, columns, edges):
				node.Close = r.nextLine(before.ID, node.ID, limit, columns)
			}
		}
	}
}

// titleLine is whether a node is a centred paragraph in letters larger than those of the text.
func (r *lineReader) titleLine(document *paperdoc.Document, node *paperdoc.Node) bool {
	layout, texts := document.PageGeometry, r.texts[node.ID]
	return node.Type == "paragraph" && node.Align != nil && *node.Align == reading.Centred && !holdsTable(node) &&
		layout != nil && layout.NormalSizeSP != nil && len(texts) > 0 && len(texts) == len(r.places[node.ID]) &&
		!slices.ContainsFunc(texts, func(line *wordsOfLine) bool { return float64(line.size) < titleSize*float64(*layout.NormalSizeSP) })
}

// nextTitleLine is whether a paragraph begins on the next line behind another in letters of the same size.
func (r *lineReader) nextTitleLine(before, id string, limit float64) bool {
	from, to := r.places[before][len(r.places[before])-1], r.places[id][0]
	size, next := r.texts[before][len(r.texts[before])-1].size, r.texts[id][0].size
	distance := to.base - from.base
	return size == next && from.page == to.page && distance > 0 && distance <= limit*geometry.SPToBP(float64(size))
}

// lineOfBlock is whether a node is a paragraph of plain words printed on one line, without an indent.
func (r *lineReader) lineOfBlock(node *paperdoc.Node, columns []reading.Extent, edges map[int][]float64) bool {
	if node == nil || node.Semantics != nil || node.RoleMark || !proseParagraph(node) || node.Content[0].BibliographyEntry != nil {
		return false
	}
	lines := r.lines[node.ID]
	if len(lines) != 1 || len(r.texts[node.ID]) != 1 || len(r.places[node.ID]) != 1 {
		return false
	}
	column := reading.Tightest(lines, columns)
	indented := slices.ContainsFunc(edges[r.places[node.ID][0].page], func(edge float64) bool {
		return edge < lines[0].Left-unindentedMaxBP && edge > lines[0].Left-maxInferredIndentBP
	})
	return column != (reading.Extent{}) && math.Abs(lines[0].Left-column.Left) <= unindentedMaxBP && !indented
}

// leftEdges are the left ends of the lines behind the first of the paragraphs, by page. The columns read from the lines can begin at the
// indent, where many paragraphs are of one line.
func (r *lineReader) leftEdges(document *paperdoc.Document) map[int][]float64 {
	edges := map[int][]float64{}
	for id, places := range r.places {
		node, lines := document.Nodes[id], r.lines[id]
		if node == nil || node.Type != "paragraph" || node.Align != nil || len(lines) != len(places) {
			continue
		}
		for at := 1; at < len(places); at++ {
			edges[places[at].page] = append(edges[places[at].page], lines[at].Left)
		}
	}
	return edges
}

// nextLine is whether the one line of a paragraph is the next line behind that of another, which had room for its first word.
func (r *lineReader) nextLine(before, id string, limit float64, columns []reading.Extent) bool {
	first, second := r.lines[before][0], r.lines[id][0]
	from, to, words := r.places[before][0], r.places[id][0], r.texts[id][0]
	distance, size := to.base-from.base, geometry.SPToBP(float64(min(words.size, r.texts[before][0].size)))
	if from.page != to.page || distance <= 0 || distance > limit*size || math.Abs(first.Left-second.Left) > sameLeftBP {
		return false
	}
	word := second.Right
	if words.firstWord > 0 {
		word = words.firstWord
	}
	return first.Right+word-second.Left+wordRoom < reading.Tightest(r.lines[before], columns).Right
}

// lineRatio is the distance of the lines of the text's paragraphs in sizes of their font, which \linespread changes.
func (r *lineReader) lineRatio(document *paperdoc.Document) float64 {
	ratios := []float64{}
	for id, places := range r.places {
		texts := r.texts[id]
		if node := document.Nodes[id]; node == nil || node.Type != "paragraph" || len(texts) != len(places) {
			continue
		}
		for at := 1; at < len(places); at++ {
			if distance := places[at].base - places[at-1].base; places[at].page == places[at-1].page && distance > 0 && texts[at].size > 0 {
				ratios = append(ratios, distance/geometry.SPToBP(float64(texts[at].size)))
			}
		}
	}
	if len(ratios) == 0 {
		return usualLineRatio
	}
	slices.Sort(ratios)
	return ratios[len(ratios)/2]
}
