package papersource

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// Paragraph alignment (decision 116): the typeset lines of each paragraph, read from the glyph map,
// against the document's text columns (reading.Alignment). The result is the node's `align`.

// lineEnd is the glyph map's flag for the last glyph of a typeset line.
const lineEnd = 4

// lineReader gathers the typeset lines of a glyph map by the paragraph they belong to.
type lineReader struct {
	index *ownerIndex
	lines map[string][]reading.Extent
	tops  map[string]linePlace
	// places are where the lines stand.
	places map[string][]linePlace
	skips  map[string][]int
	// nested are the paragraphs whose last line ends a box in a centred line too.
	nested map[string]bool
	order  []string
	// alone are the paragraphs without text, by their formulas.
	alone map[string]string
	// texts are what the lines say, for the breaks of centred ones.
	texts map[string][]*wordsOfLine
	words *wordsOfLine
	// tables are the ink of the tables.
	tables *tableInks
	// the line being read
	left, right float64
	place       linePlace
	node        string
	formula     string
	skip        int
	twice       bool
	started     bool
}

// wholeGlyphs reports a glyph map page whose places, owners, flags and letters are all as many as its texts.
func wholeGlyphs(page glyphMapPage) bool {
	g := page.Glyphs
	size := len(g.Text)
	return len(g.DX) == size && len(g.DY) == size && len(g.Slot) == size &&
		len(g.Flags) == size && len(g.Owner) == size && len(g.Font) == size && len(g.Char) == size
}

// page adds one glyph map page: each typeset line (up to its line-end flag) with the paragraph
// of its first text glyph; the formulas and hyphens in the line widen it.
func (r *lineReader) page(page glyphMapPage) {
	g := page.Glyphs
	size := len(g.Text)
	if !wholeGlyphs(page) || len(g.Formula) != size {
		return
	}
	x, y := int64(0), int64(0)
	for at := range size {
		x, y = x+g.DX[at], y+g.DY[at]
		if !r.started {
			r.place = linePlace{page.Page, bigPoints(y)}
		}
		if scale := page.levelScale(at); scale > 0 && g.Flags[at]&unknownPosition == 0 {
			r.glyph(page, at, x, scale)
		}
		if g.Flags[at]&lineEnd != 0 && !insideFormula(page, at) {
			r.skip, r.twice = lineSkip(g.Flags[at]), g.Flags[at]&centreSkip != 0 && g.Flags[at]&plainSkip != 0
			r.flush()
		}
	}
	r.flush()
}

// levelScale is how much wider a glyph is drawn than its font has it, by \resizebox or \scalebox: 1 for one without a transform, 0 for one
// that is turned, slanted or mirrored. The place of a glyph is that on the page.
func (p *glyphMapPage) levelScale(at int) float64 {
	matrix, moved := p.Matrices[strconv.Itoa(at+1)].([]any)
	if !moved {
		return 1
	}
	if len(matrix) != 4 || numberOf(matrix[1]) != 0 || numberOf(matrix[2]) != 0 || numberOf(matrix[3]) <= 0 {
		return 0
	}
	return max(numberOf(matrix[0]), 0)
}

func (r *lineReader) glyph(page glyphMapPage, at int, x int64, scale float64) {
	g := page.Glyphs
	metric := page.Metrics[fmt.Sprintf("%d:%d", g.Font[at], g.Char[at])]
	if len(metric) == 0 {
		return
	}
	left, right := bigPoints(x), bigPoints(x+int64(float64(metric[0])*scale))
	if !r.started || left < r.left {
		r.left = left
	}
	if !r.started || right > r.right {
		r.right = right
	}
	if !r.started {
		r.words = &wordsOfLine{}
	}
	r.words.glyph(page, at, left, right)
	r.tables.add(g.Owner[at], reading.Extent{Left: left, Right: right})
	r.started = true
	if r.node == "" && g.Formula[at] == 0 {
		r.node = r.index.owner(page.Page, 0, g.Owner[at], g.Slot[at], g.Text[at])
	}
	if r.formula == "" && g.Formula[at] > 0 {
		r.formula = r.alone[r.index.owner(page.Page, g.Formula[at], g.Owner[at], g.Slot[at], g.Text[at])]
	}
}

func (r *lineReader) flush() {
	if r.node == "" {
		r.node = r.formula
	}
	if r.started && r.node != "" {
		r.keepLine()
	}
	r.started, r.node, r.formula, r.skip, r.twice = false, "", "", reading.SkipUnknown, false
}

// keepLine adds the line that was read to those of its paragraph.
func (r *lineReader) keepLine() {
	node, _ := strings.CutSuffix(r.node, reading.TitleSuffix)
	if _, seen := r.lines[node]; !seen {
		r.order = append(r.order, node)
		if r.tops == nil {
			r.tops, r.places = map[string]linePlace{}, map[string][]linePlace{}
		}
		r.tops[node] = r.place
	}
	r.places[node] = append(r.places[node], r.place)
	r.lines[node] = append(r.lines[node], reading.Extent{Left: r.left, Right: r.right})
	if r.skips == nil {
		r.skips = map[string][]int{}
	}
	r.skips[node] = append(r.skips[node], r.skip)
	if r.twice {
		r.nested = marked(r.nested, node)
	}
	r.texts = appended(r.texts, node, r.words)
}

// alignParagraphs sets `align` on the document's paragraphs that are centred or right-aligned on
// the PDF page, and the places of the lines of algorithms (programlines.go). A build without a glyph map records nothing.
func (s *Source) alignParagraphs(document *paperdoc.Document) error {
	s.recordQEDMarks(document)
	if _, inventoried := s.manifest[s.streamPath+".glyphs.jsonl"]; !inventoried || s.slotBlocks == nil {
		reorderFloats(document, nil, nil)
		return nil
	}
	index := newOwnerIndex(document, s.retention, s.slotBlocks, s.leads)
	reader := &lineReader{index: index, lines: map[string][]reading.Extent{}, skips: map[string][]int{}, alone: formulaLines(document), tables: newTableInks(document)}
	breaks := newHeadingBreakReader(document, index)
	var pictures []picturePage
	var pageNumbers []int
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		reader.page(page)
		breaks.page(page)
		pictures = append(pictures, withDrawings(page.Images, page.Drawings))
		pageNumbers = append(pageNumbers, page.Page)
		return true, nil
	})
	if err != nil {
		return err
	}
	paragraphs := [][]reading.Extent{}
	for _, id := range reader.order {
		if node := document.Nodes[id]; node != nil && node.Type == "paragraph" {
			paragraphs = append(paragraphs, reader.lines[id])
		}
	}
	columns := reading.TextColumns(paragraphs)
	if len(columns) == 0 {
		// Too few full lines show the column of a short document: the class's page layout names it.
		columns = geometryColumns(document)
	}
	inFloat := floatDescendants(document)
	for at, id := range reader.order {
		if node := document.Nodes[id]; node != nil && node.Type == "paragraph" {
			reader.alignParagraph(node, at, columns, inFloat[id])
		}
	}
	reader.tables.centre(columns)
	centreSisters(document, reader.lines, columns)
	reader.markCloseLines(document, columns)
	reader.centreUnderTitle(document)
	markBesideBoxes(document, reader.lines, reader.tops)
	reader.authorBoxes(document)
	breaks.apply(columns)
	besideNumbers(document, s.alignPictures(document, pictures, pageNumbers, columns), reader.texts, reader.tops)
	if err := s.recordProgramLines(document, reader.index); err != nil {
		return err
	}
	reorderFloats(document, reader.lines, columns)
	liftFloats(document, reader.tops, s.ownerHints.parents)
	closeGaps(document, reader.tops, reader.lines)
	noticesToFront(document)
	if err := s.markFlushRight(document, reader, columns, s.frameText(document, reader)); err != nil {
		return err
	}
	if err := s.recoverBibDashes(document, reader.index); err != nil {
		return err
	}
	if err := s.frameWords(document); err != nil {
		return err
	}
	return s.markReferenceHang(document, reader.index, columns)
}

// alignParagraph sets the alignment of the paragraph at a place of the reader's order, and ends its lines where TeX was told to end them.
// A block holding a table (authors set in \tabular) is placed as one box: its cells align inside it.
func (r *lineReader) alignParagraph(node *paperdoc.Node, at int, columns []reading.Extent, inFloat bool) {
	id := r.order[at]
	lines, room, skips := r.lines[id], reading.ParagraphRoom, r.ownSkips(at)
	if holdsTable(node) {
		lines, room = []reading.Extent{reading.Hull(lines)}, reading.TableRoom
	}
	align := placeOf(lines, columns, room, skips, inFloat)
	if align == "" && (centredByWidth(node, reading.Hull(lines), columns, skips) || centredInRow(node)) {
		align = reading.Centred
	}
	if align != "" {
		node.Align = &align
	}
	switch {
	case align == reading.Centred && room == reading.ParagraphRoom:
		if !labelsUnderPictures(node, r.texts[id], lines, columns) {
			breakCentred(node, r.texts[id], lines, columns)
		}
	case align == "" && room == reading.ParagraphRoom:
		breakListed(node, r.texts[id], lines, columns)
		breakResized(node, r.texts[id], lines, columns)
	}
}

// placeOf is the alignment of a paragraph, or of a table as one box, from where its lines stand in their column.
func placeOf(lines, columns []reading.Extent, room float64, skips []int, inFloat bool) string {
	align := reading.Confirm(reading.Alignment(lines, columns, room), skips)
	switch {
	case align != "":
		return align
	case room == reading.TableRoom && inFloat && fillsColumn(lines[0], columns), (room == reading.ParagraphRoom || !inFloat) && reading.SetCentred(lines, columns, skips):
		return reading.Centred
	case inFloat && len(lines) == 1 && reading.Confirm(reading.Alignment(lines, columns, reading.CaptionRoom), skips) == reading.Centred:
		return reading.Centred
	}
	return ""
}

// The glyph map's flags for the skips of a broken line (tex/relatex-glyph-map.lua), on its last glyph.
const (
	centreSkip = 16
	rightSkip  = 32
	plainSkip  = 64
)

// lineSkip is the reading's skip class of a line whose last glyph has the flags.
func lineSkip(flags int64) int {
	switch {
	case flags&centreSkip != 0:
		return reading.SkipCentre
	case flags&rightSkip != 0:
		return reading.SkipRight
	case flags&plainSkip != 0:
		return reading.SkipPlain
	}
	return reading.SkipUnknown
}

// holdsTable: whether the paragraph's content has a table grid.
func holdsTable(node *paperdoc.Node) bool {
	return slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool { return span.Type == "table_grid" })
}
