package pdftag

import (
	"cmp"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
)

// Links hold their text (decision 121 item 2): a link annotation's glyphs, the citation or URL the
// link marks, become the marked content of the Link element itself, so a reader announces them as
// the link. They are bound to a leaf of the host before the pages are rewritten, so the show
// operators are split there as for any other leaf.

// linkLeaf is the leaf of a host's link: the host's leaf and the link's number.
func linkLeaf(host string, number int) string { return host + "#a" + strconv.Itoa(number) }

// bindLinks binds each link annotation's glyphs to a Link element of the text leaf that holds them.
// It runs after the owners and the labels and before the pages are prepared: the rewritten text
// must hold the link leaves already. A link without glyphs of a text leaf (over a formula or a
// figure, or a Beamer navigation symbol) is left to linkAnnotations, which gives it its OBJR alone.
func (t *tagger) bindLinks() {
	t.linkElements, t.linkCount, t.linkHosts = map[string]*selem{}, map[string]int{}, map[string]*selem{}
	bound := map[string]pdfDict{} // the annotation of each Link's leaf
	var last *selem               // the Link bound last
	halves := linkHalves{}
	links := t.linkAnnots()
	for index, link := range links {
		leads := func(before *selem) bool { return before != nil && t.file.sameTarget(link.annot, bound[before.leaf]) }
		if first := halves.firstHalf(last, leads); first != nil && t.crossesOther(link.page, link.rects, first) && t.goesOn(links[index:], first) {
			halves.between(first, link.ref, t.linkElements)
			continue
		}
		if leads(last) && t.liesOver(link.page, link.rects, last) {
			t.linkElements[link.ref] = last
			continue
		}
		element := t.bindLink(link.page, link.rects, t.pastMargin(links[index:])...)
		if element == nil {
			element = t.bindInnerLink(link.page, link.rects, link.annot, bound)
		}
		if element != nil {
			if leads(halves.first) && linkHost(element.leaf) == linkHost(halves.first.leaf) {
				halves.join(element, t.linkElements)
			}
			t.linkElements[link.ref], bound[element.leaf], last = element, link.annot, element
			t.report.LinksWithText++
		}
	}
}

// linkHalves is a link broken at the end of a column: the Link of its first half and the annotations between the halves, over the notes at
// the column's foot. They belong to the second half, so that each Link ends over its own text (papers3/0548).
type linkHalves struct {
	first  *selem
	pieces []string
}

// firstHalf is the Link that an annotation may go on: the last one, or the broken one, when the notes' own links came after it.
func (b *linkHalves) firstHalf(last *selem, leads func(*selem) bool) *selem {
	for _, before := range []*selem{last, b.first} {
		if leads(before) {
			return before
		}
	}
	return nil
}

// between keeps an annotation between the halves, in the first one until the second is known.
func (b *linkHalves) between(first *selem, ref string, elements map[string]*selem) {
	if b.first != first {
		*b = linkHalves{first: first}
	}
	b.pieces, elements[ref] = append(b.pieces, ref), first
}

// join gives the annotations between the halves to the second one.
func (b *linkHalves) join(second *selem, elements map[string]*selem) {
	for _, ref := range b.pieces {
		elements[ref] = second
	}
	*b = linkHalves{}
}

// linkAnnot is a link annotation of the file.
type linkAnnot struct {
	ref   string
	page  int
	annot pdfDict
	rects []bounds
}

// linkAnnots are the link annotations in the order of the file.
func (t *tagger) linkAnnots() []linkAnnot {
	var links []linkAnnot
	for index, p := range t.file.pages() {
		frame := t.file.frameOf(p)
		for _, value := range t.file.array(p.dict["/Annots"]) {
			ref := textOf(value)
			annot := t.file.refDict(ref)
			if annot == nil || !isRef(ref) || annot.text("/Subtype") != "/Link" {
				continue
			}
			links = append(links, linkAnnot{ref: ref, page: index + 1, annot: annot, rects: rectangles(annot, frame)})
		}
	}
	return links
}

// goesOn reports whether a link broken at the end of a column goes on behind a piece of it that lies over other text: among the
// pieces from that one on, which lead to the same place, is one over text of the link's own paragraph, or one without any text. A link
// that ends before is another one, though it leads to the same address. The links of the text below the pieces stand between them in the
// file (the address in a note, papers3/0548; the reference in a caption, papers4/1149).
func (t *tagger) goesOn(pieces []linkAnnot, last *selem) bool {
	for _, piece := range pieces[1:] {
		held := t.linkGlyphs(piece.page, piece.rects)
		own := false
		for leaf := range held {
			own = own || linkHost(leaf) == linkHost(last.leaf)
		}
		switch ours := t.file.sameTarget(piece.annot, pieces[0].annot); {
		case ours && (own || len(held) == 0):
			return true
		case !ours && (own || len(held) == 0 || piece.page != pieces[0].page):
			return false
		}
	}
	return false
}

// bindLink makes the Link element of an annotation whose rectangles hold the glyphs of one text
// leaf, or returns nil when it holds none. past are glyphs of the link outside the rectangles.
func (t *tagger) bindLink(number int, rects []bounds, past ...int) *selem {
	held := t.linkGlyphs(number, rects)
	host := t.linkHost(held)
	if host == nil {
		held = t.textFilling(number, rects)
		host = t.linkHost(held)
	}
	if host == nil {
		return nil
	}
	ordinals := held[host.leaf]
	if len(past) > 0 && past[0] == ordinals[len(ordinals)-1]+1 {
		ordinals = append(ordinals, past...)
	}
	run := t.withRaised(number, rects, t.linkRun(number, host.leaf, ordinals))
	return t.newLink(host, number, t.withoutBrackets(number, host.leaf, run))
}

// bindInnerLink makes the Link element of an annotation over a part of another Link's text that leads elsewhere: the
// number of a theorem in the line that the contents have of a heading. It stands in that Link, around the text it lies over,
// and the line reads as it is printed. Nil for any other annotation. bound: the annotations of the Links, by leaf.
func (t *tagger) bindInnerLink(number int, rects []bounds, annot pdfDict, bound map[string]pdfDict) *selem {
	held := t.linkGlyphs(number, rects)
	if len(held) != 1 {
		return nil
	}
	leaf := slices.Collect(maps.Keys(held))[0]
	outer := bound[leaf]
	if outer == nil || t.file.sameTarget(annot, outer) {
		return nil
	}
	run := t.linkRun(number, leaf, held[leaf])
	rest := 0
	for _, other := range t.binding.leafOf {
		if other == leaf {
			rest++
		}
	}
	if len(run) == rest {
		return nil
	}
	return t.newLink(t.builder.leaves[leaf], number, run)
}

// sameTarget reports whether two link annotations lead to the same place.
func (f *pdfFile) sameTarget(a, b pdfDict) bool {
	return !slices.ContainsFunc([]string{"/A", "/Dest"}, func(key string) bool {
		return !reflect.DeepEqual(f.resolve(a[key]), f.resolve(b[key]))
	})
}

// noteLeaves are the leaves of the document's notes, with the note each is in.
func (b *builder) noteLeaves() map[string]*selem {
	leaves := map[string]*selem{}
	var adopt func(note, element *selem)
	adopt = func(note, element *selem) {
		if element.leaf != "" {
			leaves[element.leaf] = note
		}
		for _, kid := range element.kids {
			adopt(note, kid)
		}
	}
	for _, note := range b.notesByID {
		adopt(note, note)
	}
	return leaves
}

// crossesOther reports whether an annotation is a piece of the link before it, broken at the end of a column, that TeX set
// over text of another paragraph: it writes a piece for every line between the two halves of the link, and those of the
// notes at the column's foot are among them. Such a piece lies over whole lines, a note's mark and indentation too; a
// link of the paragraph's own is as wide as its text. A piece without any width is no more than the end of a line.
func (t *tagger) crossesOther(number int, rects []bounds, last *selem) bool {
	held := t.linkGlyphs(number, rects)
	if len(held) > 0 && !slices.ContainsFunc(rects, func(rect bounds) bool { return rect[2]-rect[0] > noWidth }) {
		return true
	}
	noted := len(held) > 0
	over := map[*selem]bool{}
	hosts := map[string]bool{}
	for leaf := range held {
		host := linkHost(leaf)
		if host == linkHost(last.leaf) {
			return false
		}
		hosts[host], over[t.noted[host]] = true, true
		noted = noted && t.noted[host] != nil && t.noted[linkHost(last.leaf)] == nil
	}
	if len(held) == 0 || !noted && !t.widerThan(number, rects, held) {
		return false
	}
	for ordinal, glyph := range t.painted[number] {
		host := linkHost(t.binding.leafOf[glyphRef{number, ordinal}])
		same := hosts[host] || t.noted[host] != nil && over[t.noted[host]]
		if same && slices.ContainsFunc(rects, glyph.besideBox) {
			return false
		}
	}
	return true
}

// noWidth is the width (bp) up to which a link's box holds no letter.
const noWidth = 0.5

// emptyEnd is how much (bp) of a link's box may be empty at an end of its text.
const emptyEnd = 4

// widerThan reports whether a rectangle is empty at one end of the glyphs it holds.
func (t *tagger) widerThan(number int, rects []bounds, held map[string][]int) bool {
	return slices.ContainsFunc(rects, func(rect bounds) bool {
		left, right := math.Inf(1), math.Inf(-1)
		for _, ordinals := range held {
			for _, ordinal := range ordinals {
				if glyph := t.painted[number][ordinal]; glyph.inBox(rect) {
					left, right = min(left, glyph.baseline[0]), max(right, glyph.baseline[0]+glyph.advance)
				}
			}
		}
		return left <= right && (left-rect[0] > emptyEnd || rect[2]-right > emptyEnd)
	})
}

// besideBox reports whether a glyph stands on the line of a rectangle, outside it.
func (g paintedGlyph) besideBox(rect bounds) bool {
	return !g.unknown && g.baseline[1] >= rect[1] && g.baseline[1] <= rect[3] && !g.inBox(rect)
}

// newLink makes the Link element of a run of a host's glyphs on a page and binds them to it.
func (t *tagger) newLink(host *selem, number int, run []int) *selem {
	element := &selem{role: "Link", leaf: linkLeaf(host.leaf, t.linkCount[host.leaf]),
		first: glyphRef{number, run[0]}}
	t.linkCount[host.leaf]++
	t.builder.leaves[element.leaf] = element
	t.linkHosts[element.leaf] = host
	host.kids = append(host.kids, element)
	for _, ordinal := range run {
		t.binding.leafOf[glyphRef{number, ordinal}] = element.leaf
	}
	return element
}

// linkHost is the text leaf most of the glyphs are bound to; nil when the glyphs name none.
func (t *tagger) linkHost(held map[string][]int) *selem {
	var hosts []string
	for leaf := range held {
		if element := t.builder.leaves[leaf]; element != nil && textRoles[element.role] {
			hosts = append(hosts, leaf)
		}
	}
	slices.SortFunc(hosts, func(a, b string) int {
		if len(held[a]) != len(held[b]) {
			return cmp.Compare(len(held[b]), len(held[a]))
		}
		return cmp.Compare(a, b)
	})
	if len(hosts) == 0 {
		return nil
	}
	return t.builder.leaves[hosts[0]]
}

// linkGlyphs are the page's painted glyphs bound to a structure leaf whose baseline lies on a line
// one of the rectangles marks, by host, then by paint index. Glyphs bound to no leaf, or to one of
// another kind (a Formula, another paragraph), are left alone.
//
// A rectangle marks text on its own line: text of another cell can overlap it vertically, with the
// baseline of a line above it inside the box or of a line below it inside the +2 slack. A rectangle
// that holds a baseline within linkLineDepth of its bottom therefore marks the glyphs of that
// depth alone. When it holds none (a box drawn just above the baseline), it keeps every glyph it
// holds, so the slack still catches the line the box sits above.
func (t *tagger) linkGlyphs(number int, rects []bounds) map[string][]int {
	marks := make([]bool, len(rects))
	for ordinal, glyph := range t.painted[number] {
		if t.binding.leafOf[glyphRef{number, ordinal}] == "" {
			continue
		}
		for index, rect := range rects {
			if glyph.onLine(rect) {
				marks[index] = true
			}
		}
	}
	held := map[string][]int{}
	for ordinal, glyph := range t.painted[number] {
		leaf := t.binding.leafOf[glyphRef{number, ordinal}]
		if leaf == "" {
			continue
		}
		for index, rect := range rects {
			if !glyph.inBox(rect) || (marks[index] && !glyph.onLine(rect)) {
				continue
			}
			held[leaf] = append(held[leaf], ordinal)
			break
		}
	}
	for _, rect := range rects {
		for _, ordinal := range t.overhang(number, rect) {
			leaf := t.binding.leafOf[glyphRef{number, ordinal}]
			held[leaf] = append(held[leaf], ordinal)
		}
	}
	for _, ordinals := range held {
		slices.Sort(ordinals)
	}
	return held
}

// textFilling are the glyphs of the line of text that fills a link's box from side to side, by leaf, when linkGlyphs took a formula's for
// the link's. The box is as high as its line, and a tall bracket of the formula in the next line begins in it, nearer to its bottom than
// the link's own text (books/0007). A formula that fills the box is what the link is over; one that ends the link's text, a page number set
// low behind "Lemma 13.1.2" (books/0004), fills it with the text before it.
func (t *tagger) textFilling(number int, rects []bounds) map[string][]int {
	held := map[string][]int{}
	for _, rect := range rects {
		lines := map[float64][]int{} // by baseline
		formula := []int{}
		for ordinal, glyph := range t.painted[number] {
			element := t.builder.leaves[t.binding.leafOf[glyphRef{number, ordinal}]]
			switch {
			case element == nil || glyph.fall != 0 || !glyph.inBox(rect) || glyph.baseline[1] > rect[3]:
			case textRoles[element.role]:
				lines[glyph.baseline[1]] = append(lines[glyph.baseline[1]], ordinal)
			default:
				formula = append(formula, ordinal)
			}
		}
		if t.fills(number, formula, rect) {
			continue
		}
		for _, ordinals := range lines {
			if !t.fills(number, t.withFormula(number, ordinals, formula), rect) {
				continue
			}
			for _, ordinal := range ordinals {
				leaf := t.binding.leafOf[glyphRef{number, ordinal}]
				held[leaf] = append(held[leaf], ordinal)
			}
		}
	}
	for _, ordinals := range held {
		slices.Sort(ordinals)
	}
	return held
}

// withFormula are the glyphs of a line of text and those of the formula it goes on with: painted next and further on.
func (t *tagger) withFormula(number int, line, formula []int) []int {
	last := line[len(line)-1]
	if len(formula) == 0 || formula[0] != last+1 {
		return line
	}
	end := t.painted[number][last].baseline[0] + float64(t.painted[number][last].advance)
	if t.painted[number][formula[0]].baseline[0] < end-linkMargin {
		return line
	}
	return append(slices.Clone(line), formula...)
}

// scriptRoom is the most room (bp) that TeX leaves behind a script at the end of a link's formula, its \scriptspace: 0.5 pt, or what the
// math font says, 0.56 bp in New Computer Modern at 17 pt.
const scriptRoom = 0.6

// fills is whether glyphs reach from one side of a link's box to the other, its margins aside and the room behind a script.
func (t *tagger) fills(number int, ordinals []int, rect bounds) bool {
	from, to := math.Inf(1), math.Inf(-1)
	for _, ordinal := range ordinals {
		glyph := t.painted[number][ordinal]
		from, to = min(from, glyph.baseline[0]), max(to, glyph.baseline[0]+float64(glyph.advance))
	}
	return to-from >= rect[2]-rect[0]-2*linkMargin-scriptRoom
}

// overhang are the glyphs of a link whose text TeX gives no width, the mark of a \thanks in a title: the box is its two
// margins alone, and the first glyph painted from their middle on is the link's, with those that go on from it.
func (t *tagger) overhang(number int, rect bounds) []int {
	if min(rect[2]-rect[0], rect[3]-rect[1]) > 2*linkMargin {
		return nil
	}
	painted := t.painted[number]
	first := slices.IndexFunc(painted, func(glyph paintedGlyph) bool {
		glyph, box := glyph.upright(rect)
		middle := float64((box[0] + box[2]) / 2)
		return !glyph.unknown && box[2]-box[0] <= 2*linkMargin && math.Abs(glyph.baseline[0]-middle) <= overhangSlack && insideRect(glyph.baseline, box)
	})
	if first < 0 || t.binding.leafOf[glyphRef{number, first}] == "" {
		return nil
	}
	run := []int{first}
	for next := first + 1; next < len(painted); next++ {
		last, glyph := painted[next-1].beside(painted[next])
		gap := glyph.baseline[0] - last.baseline[0] - float64(last.advance)
		if glyph.unknown || math.Abs(gap) > overhangSlack || math.Abs(glyph.baseline[1]-last.baseline[1]) > overhangSlack ||
			t.binding.leafOf[glyphRef{number, next}] != t.binding.leafOf[glyphRef{number, first}] {
			break
		}
		run = append(run, next)
	}
	return run
}

// overhangSlack is how far (bp) a glyph may stand from where such a link's text puts it.
const overhangSlack = 0.7

// withRaised adds the raised glyphs of the box at either end of a link's run, whose baseline is not on the line the
// box marks: a note's mark before or after the text.
func (t *tagger) withRaised(number int, rects []bounds, run []int) []int {
	painted := t.painted[number]
	leaf := t.binding.leafOf[glyphRef{number, run[0]}]
	raised := func(ordinal int) bool {
		return ordinal >= 0 && ordinal < len(painted) && t.binding.leafOf[glyphRef{number, ordinal}] == leaf &&
			slices.ContainsFunc(rects, func(rect bounds) bool { return painted[ordinal].inBox(rect) })
	}
	for at := run[0] - 1; raised(at) && followsOn(painted[at], painted[at+1]); at-- {
		run = slices.Insert(run, 0, at)
	}
	for at := run[len(run)-1] + 1; raised(at) && followsOn(painted[at-1], painted[at]); at++ {
		run = append(run, at)
	}
	return run
}

// followsOn reports whether a glyph stands on the line of the one before it, further on in that one's direction.
func followsOn(a, b paintedGlyph) bool { return sameBaseline(a.beside(b)) }

// beside are two glyphs turned so that the first reads from left to right.
func (g paintedGlyph) beside(next paintedGlyph) (paintedGlyph, paintedGlyph) {
	g, at := g.upright(bounds{next.baseline[0], next.baseline[1], next.baseline[0], next.baseline[1]})
	next.baseline = [2]float64{at[0], at[1]}
	return g, next
}

// linkRun is the run of the host's glyphs a Link holds: every glyph bound to the host from the
// first held glyph to the last, in the host's content order — the order its glyphs are read, which
// on a page is their paint order. A Link element holds one run of its host's text, so a glyph of
// the host between two the annotation's rectangles hold is the Link's even when it lies outside
// them (a caption's lines run wider than the single box drawn over the block); were it left to the
// host, its text would be read before or after the Link as a whole.
func (t *tagger) linkRun(number int, leaf string, held []int) []int {
	run := make([]int, 0, held[len(held)-1]-held[0]+1)
	for ordinal := held[0]; ordinal <= held[len(held)-1]; ordinal++ {
		if t.binding.leafOf[glyphRef{number, ordinal}] == leaf {
			run = append(run, ordinal)
		}
	}
	return run
}

// rectangles are an annotation's rectangles in the layout's frame: its quads' boxes when it has
// /QuadPoints (8 numbers each), else its rectangle.
func rectangles(annot pdfDict, frame pageFrame) []bounds {
	var rects []bounds
	quads, _ := annot["/QuadPoints"].(pdfArray)
	for at := 0; at+7 < len(quads); at += 8 {
		box := emptyBounds
		for corner := range 4 {
			box.add(frame.layout(numberOf(quads[at+2*corner]), numberOf(quads[at+2*corner+1])))
		}
		rects = append(rects, box)
	}
	if len(rects) > 0 {
		return rects
	}
	return []bounds{rectBounds(annot["/Rect"], frame)}
}

// rectBounds is a rectangle in the layout's frame, its corners in any order; emptyBounds when it
// is no rectangle.
func rectBounds(value pdfValue, frame pageFrame) bounds {
	rect, _ := value.(pdfArray)
	if len(rect) != 4 {
		return emptyBounds
	}
	left, top := frame.layout(numberOf(rect[0]), numberOf(rect[1]))
	right, bottom := frame.layout(numberOf(rect[2]), numberOf(rect[3]))
	return bounds{min(left, right), min(top, bottom), max(left, right), max(top, bottom)}
}

// linkLineDepth is a one-line link rectangle's depth below its text's baseline, as a share of its
// height: the baseline sits near the rectangle's bottom, not at its middle or above it.
const linkLineDepth = 0.35

// onLinkLine reports whether a glyph's baseline lies on the line a rectangle marks: inside it and
// within linkLineDepth of its bottom. A baseline in the +2 slack below the rectangle is not on it.
func onLinkLine(at [2]float64, rect bounds) bool {
	return at[0] >= rect[0] && at[0] <= rect[2] && at[1] >= rect[1] && at[1] <= rect[3] &&
		rect[3]-at[1] <= linkLineDepth*(rect[3]-rect[1])
}

// insideRect reports whether a glyph's baseline lies in one rectangle, within the slack of a link
// whose box stops just above the text's baseline.
func insideRect(at [2]float64, rect bounds) bool {
	return at[0] >= rect[0] && at[0] <= rect[2] && at[1] >= rect[1] && at[1] <= rect[3]+2
}
