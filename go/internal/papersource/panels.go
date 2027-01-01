package papersource

import (
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pdfpaint"
	"github.com/sarielhp/relatex/internal/reading"
)

// Blocks printed in a box: on a ground of its own (framed's shaded, a tcolorbox, papers5/1187, papers4/1086) or in a frame. TeX's record has
// the words of the box and at most a rule or two of it, so the page showed them as plain text. The paint of the ordinary PDF has the box
// (pdfpaint/pagepanels.go), and the glyph map tells which blocks have all their letters in it.

// panelShare is the least share of the text's column that a box around blocks is wide, where TeX's record has no ground of it.
const panelShare = 0.9

// panelBreak is the most room in bp that TeX leaves below the first part of a box it breaks, before the next words or the foot of the text.
const panelBreak = 100

// panelSeat is a box on its page.
type panelSeat struct {
	page, at int
	panel    pdfpaint.PagePanel
}

func (s panelSeat) same(other panelSeat) bool { return s.page == other.page && s.at == other.at }

// goesOn is whether the box other, on a later page or in the next column, is the rest of this one: TeX broke it.
func (s panelSeat) goesOn(other panelSeat) bool {
	later := other.page == s.page+1 || other.page == s.page && other.panel.Box[0] > s.panel.Box[2]
	width := func(panel pdfpaint.PagePanel) float64 { return panel.Box[2] - panel.Box[0] }
	return later && math.Abs(width(s.panel)-width(other.panel)) < 1 && other.panel.TitleFill == "" && other.panel.Fill == s.panel.Fill && other.panel.Line == s.panel.Line
}

// panelBlock is where the letters of a block are printed: the boxes of the first and the last one, and whether one is in none.
type panelBlock struct {
	first, last panelSeat
	seated, out bool
	// title counts the letters in the title of the box before body, the first letter after them.
	title int
	body  *reading.SlotKey
}

func (b *panelBlock) join(other panelBlock) {
	if !b.seated {
		b.first = other.first
	}
	if other.seated {
		b.last, b.seated = other.last, true
	}
	b.out = b.out || other.out
}

// panelMarker gives the blocks of a document their boxes.
type panelMarker struct {
	source *Source
	doc    *paperdoc.Document
	blocks map[string]*panelBlock
	// letters are the letters of the blocks with some in a box, starts those a paragraph begins at inside one.
	letters map[string][]printedLetter
	starts  map[reading.SlotKey]bool
	number  int64
	// taken are the numbers of the boxes that the document has already (drawSides).
	taken map[int64]bool
	// lines are the places of the letters of each page, foot is that of the text on a page.
	lines map[int][]letterPlace
	foot  float64
	// framed is whether the blocks at hand stand in a frame that TeX's own rules made: the paint has it again.
	framed bool
}

// letterPlace is where a letter is printed: its sides and its line.
type letterPlace struct{ left, right, base float64 }

// textFoot is how far down a page its text reaches, in bp.
func textFoot(geometry *paperdoc.PageGeometry) float64 {
	foot := 72.0
	for _, part := range []*int64{geometry.VOffsetSP, geometry.TopMarginSP, geometry.HeadHeightSP, geometry.HeadSepSP, geometry.TextHeightSP} {
		if part != nil {
			foot += bigPoints(*part)
		}
	}
	return foot
}

// broken is whether a box goes on in the other, for which its page has to be full: a box of one page and the same one on the next are two.
func (m *panelMarker) broken(first, other panelSeat) bool {
	box, end := first.panel.Box, m.foot
	for _, letter := range m.lines[first.page] {
		if letter.base > box[3] && letter.left < box[2] && letter.right > box[0] {
			end = min(end, letter.base)
		}
	}
	return first.goesOn(other) && end-box[3] < panelBreak
}

// markPanels records the boxes blocks are printed in.
func (s *Source) markPanels(records []map[string]any, document *paperdoc.Document, panels map[int64][]pdfpaint.PagePanel) error {
	geometry := document.PageGeometry
	if len(panels) == 0 || geometry == nil || geometry.Beamer != nil && *geometry.Beamer || s.slotBlocks == nil {
		return nil
	}
	index := s.documentOwners(document)
	marker := &panelMarker{source: s, doc: document, blocks: map[string]*panelBlock{}, lines: map[int][]letterPlace{}, foot: textFoot(geometry),
		taken: map[int64]bool{}}
	for _, node := range document.Nodes {
		if node != nil && node.Panel != nil {
			marker.taken[node.Panel.Number] = true
		}
	}
	hosts := formulaHosts(document)
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		marker.read(page, panels[int64(page.Page)], index, hosts)
		return true, nil
	})
	if err != nil {
		return err
	}
	marker.starts = paragraphStarts(records)
	if marker.letters, err = s.textLetters(document, func(id string) bool { return marker.blocks[id] != nil && marker.blocks[id].seated }); err != nil {
		return err
	}
	marker.children(document.Root)
	return nil
}

// paragraphStarts are the letters at which TeX began a paragraph inside a box that its record reads as one.
func paragraphStarts(records []map[string]any) map[reading.SlotKey]bool {
	starts := map[reading.SlotKey]bool{}
	for _, record := range records {
		if record["kind"] == "slot_fact" && record["type"] == "paragraph_boundary" {
			owner, _ := record["owner"].(int64)
			slot, _ := record["slot"].(int64)
			starts[reading.SlotKey{Owner: owner, Slot: slot}] = true
		}
	}
	return starts
}

// panelColumn is the width of the text's column on a page in bp. A class that starts two columns behind the start of the document has the
// width of one only in what changed on a page (acmart, papers4/1086).
func panelColumn(geometry *paperdoc.PageGeometry, page int) float64 {
	value := func(width *int64) float64 {
		if width == nil {
			return 0
		}
		return bigPoints(*width)
	}
	column, text := value(geometry.ColumnWidthSP), value(geometry.TextWidthSP)
	if column == 0 {
		column = text
	}
	two := geometry.TwoColumn != nil && *geometry.TwoColumn
	for _, change := range geometry.Deltas {
		if change.Page == nil || *change.Page > int64(page) {
			continue
		}
		if change.TextWidthSP != nil {
			text = value(change.TextWidthSP)
		}
		if change.TwoColumn != nil && *change.TwoColumn != two {
			if two = *change.TwoColumn; two {
				column = (text - value(geometry.ColumnSepSP)) / 2
			} else {
				column = text
			}
		}
	}
	return column
}

// formulaHosts are the blocks that hold each formula of the text.
func formulaHosts(document *paperdoc.Document) map[string]string {
	hosts := map[string]string{}
	for id, node := range document.Nodes {
		if node == nil {
			continue
		}
		for _, child := range node.Children {
			if own := document.Nodes[child]; own != nil && own.Type == "math" {
				hosts[child] = id
			}
		}
	}
	return hosts
}

// read places the letters of a page in its boxes. Those of a tcolorbox stand between literal PDF code, which the glyph map flags as a place
// TeX does not vouch for (unknownPosition); here the paint vouches for it: only a block with every letter inside one painted box counts.
func (m *panelMarker) read(page glyphMapPage, panels []pdfpaint.PagePanel, index *ownerIndex, hosts map[string]string) {
	g := page.Glyphs
	if !wholeGlyphs(page) || len(g.Formula) != len(g.Text) {
		return
	}
	var x, y int64
	for at := range g.Text {
		x, y = x+g.DX[at], y+g.DY[at]
		id, _ := strings.CutSuffix(index.owner(page.Page, g.Formula[at], g.Owner[at], g.Slot[at], g.Text[at]), reading.TitleSuffix)
		if host, inside := hosts[id]; inside {
			id = host
		}
		if id == "" {
			continue
		}
		box := glyphBox(page, at, x, y)
		m.lines[page.Page] = append(m.lines[page.Page], letterPlace{box[0], box[2], bigPoints(y)})
		block := m.blocks[id]
		if block == nil {
			block = &panelBlock{}
			m.blocks[id] = block
		}
		block.add(page.Page, [2]float64{(box[0] + box[2]) / 2, (box[1] + box[3]) / 2}, panels, reading.SlotKey{Owner: g.Owner[at], Slot: g.Slot[at]}, printedLetters(g.Text[at]))
	}
}

// add places one letter, whose middle is at point.
func (b *panelBlock) add(page int, point [2]float64, panels []pdfpaint.PagePanel, slot reading.SlotKey, letters int) {
	within := func(box [4]float64) bool {
		return box[0] <= point[0] && point[0] <= box[2] && box[1] <= point[1] && point[1] <= box[3]
	}
	for at, panel := range panels {
		titled := panel.TitleFill != "" && within(panel.Title)
		if !titled && !within(panel.Box) {
			continue
		}
		seat := panelSeat{page: page, at: at, panel: panel}
		b.join(panelBlock{first: seat, last: seat, seated: true})
		if titled && b.body == nil {
			b.title += letters
		} else if b.body == nil {
			b.body = &slot
		}
		return
	}
	b.out = true
}

// noPanelInside are the nodes whose parts keep the places they have.
var noPanelInside = []string{"figure_float", "table_float", "note", "code", "paragraph", "heading", "display_math"}

// children finds the boxes among the children of a node, and in those children that are in none.
func (m *panelMarker) children(id string) {
	node := m.doc.Nodes[id]
	if node == nil || slices.Contains(noPanelInside, node.Type) {
		return
	}
	if ruleFrame(node) {
		defer func(outer bool) { m.framed = outer }(m.framed)
		m.framed = true
	}
	for at := 0; at < len(node.Children); at++ {
		place := m.placeOf(node.Children[at], 0)
		if !m.wide(place) && !(place.seated && !place.out && m.ofFrame(node.Children, at-1, place.first.panel, true)) {
			m.children(node.Children[at])
			continue
		}
		end := m.run(node.Children, at, &place)
		if !m.boxed(node.Children[at:end], place.first.panel) || m.framed && place.first.panel.Fill == "" {
			for ; at < end; at++ {
				m.children(node.Children[at])
			}
			at--
			continue
		}
		at, end = m.withRules(node.Children, at, end, place.first.panel)
		for next := at; next < end; next++ {
			if m.split(node, next) {
				end++
			}
		}
		m.mark(node.Children[at:end], place.first.panel)
		at = end - 1
	}
}

func (m *panelMarker) wide(place panelBlock) bool {
	return place.seated && !place.out && place.first.panel.Box[2]-place.first.panel.Box[0] >= panelShare*panelColumn(m.doc.PageGeometry, place.first.page)
}

// run is the end of the children from at on that are printed in the box of the first, or in the rest of it on the next page. What prints no
// letters between two of them is inside too.
func (m *panelMarker) run(children []string, at int, place *panelBlock) int {
	end := at + 1
	for next := end; next < len(children); next++ {
		other := m.placeOf(children[next], 0)
		if !other.seated && !other.out {
			continue
		}
		if other.out || !place.last.same(other.first) && !m.broken(place.last, other.first) {
			break
		}
		place.last, end = other.last, next+1
	}
	return end
}

// placeOf is where a node and all it holds are printed.
func (m *panelMarker) placeOf(id string, depth int) panelBlock {
	place := panelBlock{}
	node := m.doc.Nodes[id]
	if node == nil || depth > 64 || node.Type == "note" {
		return place
	}
	if own := m.blocks[id]; own != nil {
		place.join(*own)
	}
	for _, child := range node.Children {
		place.join(m.placeOf(child, depth+1))
	}
	return place
}

// ownBox are the nodes that the page sets in a box or on a ground of their own, or that are none of the words of one.
var ownBox = []string{"theorem", "proof", "code", "heading", "figure_float", "table_float"}

// boxed is whether the page is to draw a box around the nodes: one of them is of the text, and the box is none that the page draws anyway,
// around a statement, a listing, a table or a paragraph that has the four rules of its frame.
func (m *panelMarker) boxed(ids []string, panel pdfpaint.PagePanel) bool {
	words := slices.ContainsFunc(ids, func(id string) bool {
		node := m.doc.Nodes[id]
		return node != nil && !slices.Contains(ownBox, node.Type) && !holdsTable(node) && len(node.ProgramLines) == 0 && m.holdsWords(id)
	})
	if !words || len(ids) > 1 || panel.Fill != "" {
		return words
	}
	if ruleFrame(m.doc.Nodes[ids[0]]) {
		return false
	}
	rules := 0
	for _, span := range m.doc.Nodes[ids[0]].Content {
		if isRule(span) {
			rules++
		}
	}
	return rules < 4
}

// holdsWords is whether a node has words of its own: a drawing has labels at most.
func (m *panelMarker) holdsWords(id string) bool {
	node := m.doc.Nodes[id]
	return node != nil && (slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool {
		return span.Type == "text" && span.Text != nil && printedLetters(*span.Text) > 0
	}) || slices.ContainsFunc(node.Children, m.holdsWords))
}

// withRules takes the paragraphs of nothing but a rule of the frame, before and behind the words, into the box.
func (m *panelMarker) withRules(children []string, from, end int, panel pdfpaint.PagePanel) (int, int) {
	if m.ofFrame(children, from-1, panel, false) {
		from--
	}
	if m.ofFrame(children, end, panel, false) {
		end++
	}
	return from, end
}

// ofFrame is whether a child is a paragraph of nothing but a rule of the box, or, with ground, but its ground. A box narrower than the column
// is told by its ground (\colorbox and \fcolorbox around a minipage), which TeX's record has before the words.
func (m *panelMarker) ofFrame(children []string, at int, panel pdfpaint.PagePanel, ground bool) bool {
	if at < 0 || at >= len(children) || panel.Line == "" && panel.Fill == "" {
		return false
	}
	node := m.doc.Nodes[children[at]]
	spans := marks(node)
	if len(spans) == 0 || slices.ContainsFunc(spans, func(span int) bool { return !isRule(node.Content[span]) }) || node.Content[spans[0]].WidthSP == nil {
		return false
	}
	narrower := panel.Box[2] - panel.Box[0] - bigPoints(*node.Content[spans[0]].WidthSP)
	if panel.Fill != "" && contrast.FillOfSpan(node.Content[spans[0]]) == panel.Fill { // the ground, inside the lines
		return narrower > -framePlace && narrower <= 2*panel.LineWidth+framePlace
	}
	return !ground && panel.Line != "" && math.Abs(narrower) <= framePlace
}

// split makes the title of a box, or the first paragraph in it, a paragraph of its own where TeX's record has it and the next ones as one: the
// box was read again as a part of the line that holds it. The rest is the next child then.
func (m *panelMarker) split(parent *paperdoc.Node, at int) bool {
	id := parent.Children[at]
	node, place, letters := m.doc.Nodes[id], m.blocks[id], m.letters[id]
	if place == nil || node.Type != "paragraph" || holdsTable(node) || m.doc.Nodes[nodeID("part", id, 0)] != nil || node.Semantics != nil && node.Semantics.KindIs("heading") {
		return false
	}
	spans, glyphs, ok := letterEnds(node.Content, letters)
	if !ok {
		return false
	}
	for next := 1; next < len(letters); next++ {
		titled := place.title > 0 && place.body != nil && letters[next].slot == *place.body
		if !titled && !m.starts[letters[next].slot] {
			continue
		}
		cut := cutAt(node.Content, spans, glyphs[next-1], titled)
		if cut < 0 {
			continue
		}
		own := *place
		own.title, own.body = 0, nil
		place.body = nil
		if !titled {
			place.title = 0
		}
		words := withoutBreaks(node.Content[cut:])
		split := m.source.splitParagraph(m.doc, node, words, letters[next].slot)
		split.Content, node.Content = words, withoutBreaks(node.Content[:cut])
		m.blocks[split.ID], m.letters[split.ID] = &own, letters[next:]
		parent.Children = slices.Insert(parent.Children, at+1, split.ID)
		return true
	}
	return false
}

// cutAt is the span that opens a paragraph behind so many letters, -1 when none does: behind a line's end, or, behind a title, anywhere.
func cutAt(content []*paperdoc.Span, ends []int, letters int, titled bool) int {
	for at := 1; at < len(content); at++ {
		if ends[at-1] == letters && (titled || content[at].LineBreak) {
			return at
		}
	}
	return -1
}

// withoutBreaks is a paragraph's content without the ends of lines and the spaces around it.
func withoutBreaks(content []*paperdoc.Span) []*paperdoc.Span {
	blank := func(span *paperdoc.Span) bool {
		return span.Type == "text" && (span.LineBreak || span.Text != nil && strings.TrimSpace(*span.Text) == "")
	}
	for len(content) > 0 && blank(content[0]) {
		content = content[1:]
	}
	for len(content) > 0 && blank(content[len(content)-1]) {
		content = content[:len(content)-1]
	}
	content = slices.Clone(content)
	if len(content) > 0 && content[0].Type == "text" && content[0].Text != nil {
		first := *content[0]
		text := strings.TrimLeftFunc(*first.Text, unicode.IsSpace)
		first.Text, content[0] = &text, &first
	}
	return content
}

// mark records the box on its blocks.
func (m *panelMarker) mark(ids []string, panel pdfpaint.PagePanel) {
	for m.number++; m.taken[m.number]; m.number++ {
		continue
	}
	titled := panel.TitleFill != ""
	for _, id := range ids {
		own := &paperdoc.Panel{Number: m.number, Fill: panel.Fill, Line: panel.Line, LinePt: math.Round(panel.LineWidth*bpToPt*100) / 100}
		if place := m.blocks[id]; titled && place != nil && place.title > 0 && place.body == nil {
			own.Title = true
			if panel.TitleFill != "#ffffff" {
				own.Fill = panel.TitleFill
			}
		} else {
			titled = false
		}
		m.doc.Nodes[id].Panel = own
	}
}
