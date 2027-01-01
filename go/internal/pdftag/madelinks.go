package pdftag

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/fold"
)

// The links of a document typeset without hyperref (decision 105, "Links that the PDF has not"). TeX wrote none, but the document
// knows where each reference and each citation leads, and the web page links them. The tagged PDF gets a link annotation without a
// border over each, one for each line of its text, all of one Link element. A PDF with a link of its own to a place in it is
// left as its author made it.

// citationLink is where a printed citation leads: the id of the bibliography's entry.
type citationLink struct {
	ID    int `json:"id"`
	Entry int `json:"entry"`
}

// citedEntry is an entry of the bibliography. Its id is TeX's count of the \bibitems, which leaves gaps in the list: an entry
// that prints nothing (REVTeX's control entries) is not in it.
type citedEntry struct {
	ID     int      `json:"id"`
	Key    string   `json:"key"`
	Blocks []string `json:"blocks"`
}

// printFlag is the annotation flag that PDF/A asks for: printed with the page.
const printFlag = 4

// linkMade is how far (bp) the box of such a link reaches beyond its letters, as hyperref's does, on a side where it covers no
// other letter. glyphRise and glyphDrop are how far a letter of a neighbour may reach over and under its line, as shares of its size.
const (
	linkMade  = 1
	glyphRise = 0.95
	glyphDrop = 0.25
)

// madeLink is one annotation: the glyphs it lies over, on one line, and the node its reference leads to.
type madeLink struct {
	page   int
	glyphs []int
	target *selem
}

// citedText is a printed citation in a leaf's text, by its characters' places, and the link it is.
type citedText struct{ from, to, link int }

// cite adds a piece of a citation; a citation of several pieces, "[ABB" and "05]" around a raised plus, is one.
func (r *readingText) cite(from, link int) {
	if last := len(r.cited) - 1; last >= 0 && r.cited[last].link == link && r.cited[last].to == from {
		r.cited[last].to = len(r.runes)
		return
	}
	r.cited = append(r.cited, citedText{from, len(r.runes), link})
}

// printed is a part of the text with its spaces.
func (r *readingText) printed(from, to int) string {
	var text strings.Builder
	for at := from; at < to; at++ {
		if at > from && (r.before[at] || r.after[at-1]) {
			text.WriteByte(' ')
		}
		text.WriteRune(r.runes[at])
	}
	return text.String()
}

// entryNodes are the nodes of the bibliography's entries that the citations lead to, by link.
func (d *document) entryNodes() map[int]string {
	first := map[int]string{}
	for _, entry := range d.Citations.Entries {
		if len(entry.Blocks) > 0 {
			first[entry.ID] = entry.Blocks[0]
		}
	}
	nodes := map[int]string{}
	for _, link := range d.Citations.Links {
		if block, printed := first[link.Entry]; printed {
			nodes[link.ID] = block
		}
	}
	return nodes
}

// makeLinks makes the Links of the references and citations when the PDF has none of its own.
func (t *tagger) makeLinks() {
	t.made = map[string]madeLink{}
	if t.file.linksInside() {
		return
	}
	entries := t.doc.entryNodes()
	texts := readingTexts(t.builder.pieces())
	byLeaf := t.textGlyphs()
	pages := t.file.pages()
	for _, block := range slices.Sorted(maps.Keys(texts)) {
		host, text := t.builder.leaves[block], texts[block]
		if host == nil || !textRoles[host.role] || len(text.references)+len(text.cited) == 0 {
			continue
		}
		calls := slices.Clone(text.references)
		for _, cited := range text.cited {
			calls = append(calls, noteCall{from: cited.from, to: cited.to, target: entries[cited.link]})
		}
		slices.SortFunc(calls, func(a, b noteCall) int { return a.from - b.from })
		read := t.readRunes(byLeaf[block])
		places := besides(read, text.runes)
		for _, call := range calls {
			if target := t.builder.elementOf(call.target); target != nil {
				t.makeLink(pages, host, target, callGlyphs(read, places, call), text.printed(call.from, call.to))
			}
		}
	}
}

// linksInside reports whether the PDF has a link to a place in it.
func (f *pdfFile) linksInside() bool {
	return slices.ContainsFunc(f.pages(), func(p page) bool {
		return slices.ContainsFunc(f.array(p.dict["/Annots"]), func(value pdfValue) bool {
			annot := f.dict(value)
			_, direct := annot["/Dest"]
			return annot.text("/Subtype") == "/Link" && (direct || f.dict(annot["/A"]).text("/S") == "/GoTo")
		})
	})
}

// makeLink makes one Link over glyphs of a host's text, with an annotation for each line of them.
func (t *tagger) makeLink(pages []page, host, target *selem, refs []glyphRef, printed string) {
	own := func(ref glyphRef) bool { return t.binding.leafOf[ref] == host.leaf }
	if len(refs) == 0 || !allOf(refs, own) || printed == "" {
		return
	}
	var element *selem
	for _, line := range t.linesOfGlyphs(t.unbroken(refs, own)) {
		number := line[0].page
		run := make([]int, len(line))
		for index, ref := range line {
			run[index] = ref.index
		}
		if element == nil {
			element = t.newLink(host, number, run)
			element.name = printed // a reference gets its kind too (nameLinks)
		}
		for _, ref := range line {
			t.binding.leafOf[ref] = element.leaf
		}
		at := pages[number-1].ref
		dict := copyDict(t.file.refDict(at))
		annotation := t.file.add(pdfDict{"/Type": pdfStringValue("/Annot"), "/Subtype": pdfStringValue("/Link"), "/F": pdfInt(printFlag),
			"/Border": pdfArray{pdfInt(0), pdfInt(0), pdfInt(0)},
			"/P":      pdfStringValue(at), "/Rect": pdfArray{pdfInt(0), pdfInt(0), pdfInt(0), pdfInt(0)}})
		dict["/Annots"] = append(t.file.array(dict["/Annots"]), pdfStringValue(annotation))
		t.file.set(at, dict)
		t.linkElements[annotation] = element
		t.made[annotation] = madeLink{number, run, target}
	}
	t.report.LinksWithText++
	t.report.LinksMade++
}

// unbroken adds the host's glyphs between those of a link's text, as linkRun does: the hyphen at the end of a line, which the
// text has not. Left to the host it would be read beside the link.
func (t *tagger) unbroken(refs []glyphRef, own func(glyphRef) bool) []glyphRef {
	var whole []glyphRef
	for index, ref := range refs {
		whole = append(whole, ref)
		if index == len(refs)-1 {
			break
		}
		next := refs[index+1]
		for between := (glyphRef{ref.page, ref.index + 1}); next.page == ref.page && between.index < next.index; between.index++ {
			if own(between) && !slices.Contains(refs, between) {
				whole = append(whole, between)
			}
		}
		after := glyphRef{ref.page, ref.index + 1}
		if next.page != ref.page && own(after) && fold.IsLineBreakHyphen([]rune(t.glyphAt(after).text + " ")[0]) {
			whole = append(whole, after)
		}
	}
	return whole
}

// linesOfGlyphs cuts glyphs into the lines they are printed on.
func (t *tagger) linesOfGlyphs(refs []glyphRef) [][]glyphRef {
	var lines [][]glyphRef
	for index, ref := range refs {
		if index > 0 && refs[index-1].page == ref.page && followsOn(t.glyphAt(refs[index-1]), t.glyphAt(ref)) {
			lines[len(lines)-1] = append(lines[len(lines)-1], ref)
			continue
		}
		lines = append(lines, []glyphRef{ref})
	}
	return lines
}

// finishMadeLinks gives the made annotations their boxes and their places, which are known once the pages are read: a link leads to
// the top of the element that a link of the document's own would name.
func (w *treeWriter) finishMadeLinks(places *elementPlaces) {
	sizes := map[int]map[int]float64{}
	for _, ref := range slices.Sorted(maps.Keys(w.t.made)) {
		made := w.t.made[ref]
		if sizes[made.page] == nil {
			sizes[made.page] = w.t.glyphSizes(made.page)
		}
		box := emptyBounds
		for _, ordinal := range made.glyphs {
			size := cmp.Or(sizes[made.page][ordinal], unknownSize)
			body := w.t.painted[made.page][ordinal].body(size)
			box.add(body[0], body[1])
			box.add(body[2], body[3]+float64((1-letterHeight)*size/2))
		}
		box = box.widened(w.t.neighbours(made, sizes[made.page]))
		frame := w.file.frameOf(w.pages[made.page-1])
		x0, y0 := frame.user(box[0], box[1])
		x1, y1 := frame.user(box[2], box[3])
		dict := copyDict(w.file.refDict(ref))
		dict["/Rect"] = pdfArray{pdfNumber(decimal(min(x0, x1))), pdfNumber(decimal(min(y0, y1))), pdfNumber(decimal(max(x0, x1))), pdfNumber(decimal(max(y0, y1)))}
		marked, _ := places.marked(knownTarget{element: made.target, certain: true}, place{})
		if top, stands := places.top(marked); stands {
			left, up := w.file.frameOf(w.pages[top.page-1]).user(top.x, top.top)
			view := pdfArray{pdfStringValue("/XYZ"), pdfNumber(decimal(left)), pdfNumber(decimal(up)), nil}
			dict["/A"] = pdfDict{"/S": pdfStringValue("/GoTo"), "/D": append(pdfArray{pdfStringValue(w.pages[top.page-1].ref)}, view...),
				"/SD": append(pdfArray{pdfStringValue(w.refs[marked])}, view...)}
		}
		w.file.set(ref, dict)
	}
}

// neighbours are the boxes of the page's other printed glyphs, each as far as its font may reach.
func (t *tagger) neighbours(made madeLink, sizes map[int]float64) []bounds {
	var boxes []bounds
	for ordinal, glyph := range t.painted[made.page] {
		if glyph.unknown || strings.TrimSpace(glyph.text) == "" || slices.Contains(made.glyphs, ordinal) {
			continue
		}
		size := cmp.Or(sizes[ordinal], unknownSize)
		box := glyph.body(size)
		if turn, _ := quarterTurn(glyph.advance, glyph.fall); turn == nil {
			box[1], box[3] = box[3]-float64(glyphRise*size), box[3]+float64(glyphDrop*size)
		}
		boxes = append(boxes, box)
	}
	return boxes
}

// widened is a link's box with its margin on each side where the margin lies over no neighbour: a small raised "6" must not
// cover the comma beside it, nor a number the letters of the next line.
func (b *bounds) widened(neighbours []bounds) bounds {
	wide := *b
	for _, side := range []struct {
		edge int
		by   float64
	}{{0, -linkMade}, {2, linkMade}, {1, -linkMade}, {3, linkMade}} {
		margin := wide
		margin[(side.edge+2)%4] = wide[side.edge]
		margin[side.edge] += side.by
		if !slices.ContainsFunc(neighbours, margin.covers) {
			wide[side.edge] = margin[side.edge]
		}
	}
	return wide
}

// covers reports whether the two boxes share a part of the page.
func (b *bounds) covers(other bounds) bool {
	return b[0] < other[2] && other[0] < b[2] && b[1] < other[3] && other[1] < b[3]
}

// glyphSizes are the font sizes of a page's painted glyphs.
func (t *tagger) glyphSizes(number int) map[int]float64 {
	sizes := map[int]float64{}
	for _, page := range t.prepared {
		if page.number != number || page.mapper == nil || page.failure != "" {
			continue
		}
		for _, entry := range page.items {
			for ordinal := entry.first; ordinal < entry.first+entry.count; ordinal++ {
				if index := page.mapper.mapping[ordinal]; index >= 0 {
					sizes[index] = entry.points
				}
			}
		}
	}
	return sizes
}
