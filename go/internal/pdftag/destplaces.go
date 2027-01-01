package pdftag

import (
	"cmp"
	"math"
	"regexp"
	"slices"
)

// Where the elements stand on their pages, and which of them a destination shows first (dest.go).

// spot is one line of an element's text on a page, or its picture, in the layout's frame: the left end, the top of its
// letters, the right end and the baseline (a picture's bottom).
type spot struct {
	element *selem
	box     bounds
	later   bool // a line of text after the element's first
	picture bool
	// tail is whether it goes on to the right of the paragraph's text before it, after a glyph of another baseline.
	tail bool
}

const (
	// letterHeight is the height of a line's letters as a share of its font size. hyperref raises an anchor by the line
	// skip, so the line it stands before has its baseline at least 0.8 sizes below the anchor and the line above it at
	// most 0.5: the letters of the one are below the anchor, those of the other are not.
	letterHeight = 0.6
	// unknownSize (bp) stands for the font size of text painted in a form XObject.
	unknownSize = 9
	// pictureSlack is how far (bp) a picture's top may lie above the anchor of its float.
	pictureSlack = 3
	// sideways is what a distance beside the anchor counts, against one below it: a picture set in the middle of a
	// column is nearer than the text after it, a line of the next column at the same height is not.
	sideways = 0.3
	// centred (bp) is the most that a distance inside the anchor's own column counts: a heading or an equation in its
	// middle is what the anchor before it marks, though the text after it begins at the anchor's left end.
	centred = 12
	// columnReach is how far (bp) a column's line extends right of an anchor at least, and columnIndent how far right of the
	// anchor it may begin.
	columnReach, columnIndent = 60, 20
	// behind is what the distance counts from a line that ends before the anchor: anchors stand before what they mark, and
	// the one of an entry in the second column may be nearer to the first.
	behind = 3
	// within is what the distance from a line's beginning counts for an anchor inside it. Anchors stand before what they
	// mark; some bibliographies set theirs so far left of an entry in the second column that it lies in a line of the first.
	within = 0.02
	// lineEnd is how near (bp) to the end of a line an anchor is taken to belong to what stands beside the line.
	lineEnd = 12
	// inPicture (bp) is what the distance to a picture counts that a place lies in: the place of a numbered diagram may stand
	// at half its height. Text is nearer that begins on the line below the place, such as a caption's.
	inPicture = 15
	// behindText is how far (bp) behind the last word of a paragraph a place may stand that marks what follows the paragraph,
	// about a word space: the one of a group of equations that begins at the paragraph's end.
	behindText = 5
	// tailShift is how far (bp) the baseline of a line's glyphs may lie from that of the line: a large bracket hangs from its top.
	tailShift = 15
	// laterLine (bp) is what a line counts that does not begin its element, which is what an anchor stands before.
	laterLine = 2
	// noteReach is how far (bp) above a note a place may stand that marks the note, a line of small text.
	noteReach = 12
)

// elementPlaces are the lines and pictures of each page, by the block of the tree that holds them.
type elementPlaces struct {
	parents map[*selem]*selem
	spots   map[int][]spot
	begun   map[*selem]bool
	numbers map[*selem]bool // paragraphs that are the number of an equation alone
}

// places finds where the elements of the tree stand.
func (w *treeWriter) places(root *selem) *elementPlaces {
	p := &elementPlaces{parents: map[*selem]*selem{root: nil}, spots: map[int][]spot{}, begun: map[*selem]bool{}, numbers: map[*selem]bool{}}
	p.adopt(root)
	for _, page := range w.t.prepared {
		if page.mapper != nil && page.failure == "" {
			w.linesOf(page, p)
			w.picturesOf(page, p)
		}
	}
	return p
}

// adopt records the parent of every element below one.
func (p *elementPlaces) adopt(element *selem) {
	for _, kid := range element.kids {
		p.parents[kid] = element
		p.adopt(kid)
	}
}

// block is the element whose text an element is part of: the paragraph of a link or formula in it, else itself; nil for
// one that is not in the tree.
func (p *elementPlaces) block(element *selem) *selem {
	parent, held := p.parents[element]
	if !held {
		return nil
	}
	for ; parent != nil && parent.leaf != ""; parent = p.parents[parent] {
		element = parent
	}
	return element
}

// numberAlone is a text that is an equation's number: "(7.5)".
var numberAlone = regexp.MustCompile(`^\([\p{L}\d.]{1,9}\)$`)

// linesOf adds the lines of a page's text, without what is painted outside the page, which no link leads to.
func (w *treeWriter) linesOf(page *prepared, p *elementPlaces) {
	blocks := map[string]*selem{}
	for _, entry := range page.items {
		size := cmp.Or(entry.points, unknownSize)
		for ordinal := entry.first; ordinal < entry.first+entry.count; ordinal++ {
			index := page.mapper.mapping[ordinal]
			if index < 0 || w.t.painted[page.number][index].unknown {
				continue
			}
			ref := glyphRef{page.number, index}
			leaf := cmp.Or(w.t.pictured[ref], w.t.binding.leafOf[ref])
			block, known := blocks[leaf]
			if !known {
				block = w.textBlock(leaf, p)
				blocks[leaf] = block
			}
			if box := w.t.painted[page.number][index].body(size); block != nil && page.mapper.frame.shows(box) {
				p.add(page.number, block, box)
			}
		}
	}
}

// textBlock is the block of the tree that a leaf's text is part of; nil for a picture's.
func (w *treeWriter) textBlock(leaf string, p *elementPlaces) *selem {
	element := w.t.builder.leaves[leaf]
	if element == nil || element.role == "Figure" {
		return nil
	}
	block := p.block(element)
	if block != nil && block.leaf == leaf && numberAlone.MatchString(w.t.leafText[leaf].text) {
		p.numbers[block] = true
	}
	return block
}

// body is the box of a glyph's letters: a line's from its baseline up, turned text's along its advance.
func (g paintedGlyph) body(size float64) bounds {
	x, y := g.baseline[0], g.baseline[1]
	if turn, _ := quarterTurn(g.advance, g.fall); turn != nil {
		return bounds{min(x, x+g.advance), min(y, y+g.fall), max(x, x+g.advance), max(y, y+g.fall)}
	}
	return bounds{x, y - float64(letterHeight*size), x + g.advance, y}
}

// add puts a glyph's box on its element's line.
func (p *elementPlaces) add(number int, element *selem, box bounds) {
	list := p.spots[number]
	tail := false
	if len(list) > 0 {
		last := &list[len(list)-1]
		if last.element == element && math.Abs(last.box[3]-box[3]) <= positionTolerance {
			last.box = bounds{min(last.box[0], box[0]), min(last.box[1], box[1]), max(last.box[2], box[2]), last.box[3]}
			return
		}
		tail = last.element == element && last.goesOnAt(box)
	}
	goesOn := p.begun[element] && element.role != "Formula" // the rows of a formula each begin it
	p.spots[number] = append(list, spot{element: element, box: box, later: goesOn, tail: goesOn && tail})
	p.begun[element] = true
}

// goesOnAt reports whether a box stands right of a line's end, on the line.
func (s spot) goesOnAt(box bounds) bool {
	return box[0] >= s.box[2]-positionTolerance && math.Abs(box[3]-s.box[3]) < tailShift
}

// picturesOf adds a page's pictures.
func (w *treeWriter) picturesOf(page *prepared, p *elementPlaces) {
	w.eachPicture(page, func(element *selem, box bounds) {
		if block := p.block(element); block != nil {
			box[1] += min(pictureSlack, box[3]-box[1])
			p.spots[page.number] = append(p.spots[page.number], spot{element: block, box: box, picture: true})
		}
	})
}

// eachPicture visits a page's Figures with their boxes in the layout's frame: its image objects and what is drawn in the
// page's own content.
func (w *treeWriter) eachPicture(page *prepared, visit func(element *selem, box bounds)) {
	put := func(leaf string, box bounds) {
		if element := w.t.builder.leaves[leaf]; element != nil && element.role == "Figure" {
			laid := emptyBounds
			laid.add(page.mapper.frame.layout(box[0], box[1]))
			laid.add(page.mapper.frame.layout(box[2], box[3]))
			visit(element, laid)
		}
	}
	for index, entry := range page.items {
		if leaf := page.objects[index]; leaf != "" && entry.boxed {
			put(leaf, entry.box)
		}
	}
	for _, drawn := range w.t.pagePictures(page.number, page.mapper.frame) {
		put(drawn.leaf, drawn.box)
	}
}

// place is what a destination shows at the top of the window; x NaN where it leaves it open.
type place struct {
	page   int
	x, top float64
}

// at is the element a place shows first: the nearest one with a line or picture that begins below it. A place with nothing
// below stands before a page break, and what it marks is the next page's first text; at the document's end it is the last
// element. The notes at the foot of the page are nothing below it: the place of a section that opens the next page may stand
// above them (books/0007). Nil on a page without any.
func (p *elementPlaces) at(where place) *selem {
	var found *selem
	least := math.Inf(1)
	list := p.spots[where.page]
	if next := p.afterText(list, where); next != nil {
		return p.whole(next, where)
	}
	right := columnEnd(list, where.x)
	for _, s := range list {
		distance := s.distance(where, right)
		if s.box[1] > where.top+noteReach && p.noted(s.element) {
			continue
		}
		if s.box[1] < where.top {
			if !s.holds(where) {
				continue
			}
			distance = inPicture
		}
		if distance < least {
			found, least = s.element, distance
		}
	}
	if found != nil {
		return p.whole(p.numberOf(found), where)
	}
	if len(list) > 0 {
		if next := p.firstText(p.spots[where.page+1]); next != nil {
			return next
		}
	}
	return p.last(list)
}

// holds reports whether a place lies in a picture with more of it below than a line of text, or a little left of it.
func (s spot) holds(where place) bool {
	return s.picture && s.box[1] < where.top && s.box[3]-where.top > inPicture+pictureSlack &&
		where.x >= s.box[0]-columnIndent && where.x <= s.box[2]
}

// numberOf is the number that stands before a diagram of its own in the tree, which a reference to it names; else the
// element itself.
func (p *elementPlaces) numberOf(element *selem) *selem {
	parent := p.parents[element]
	if parent == nil {
		return element
	}
	if at := slices.Index(parent.kids, element); at > 0 && p.numbers[parent.kids[at-1]] {
		return parent.kids[at-1]
	}
	return element
}

// afterText is the element after the paragraph whose last word a place stands right behind; nil for any other place. A
// place in the gap between two columns stands before the line that begins there.
func (p *elementPlaces) afterText(list []spot, where place) *selem {
	for index, s := range list {
		behind := where.x - s.box[2]
		if s.element.role != "P" || !(behind > 0 && behind <= behindText) || s.box[1] < where.top || s.box[1]-where.top > 2*(s.box[3]-s.box[1]) {
			continue
		}
		ends := !slices.ContainsFunc(list[index+1:], func(other spot) bool { return other.element == s.element }) &&
			!slices.ContainsFunc(p.spots[where.page+1], func(other spot) bool { return other.element == s.element })
		beside := slices.ContainsFunc(list, func(other spot) bool {
			return other.box[0] > where.x && other.box[0] < where.x+columnIndent && math.Abs(other.box[3]-s.box[3]) < lineShift
		})
		if next := p.nextItem(s.element); ends && !beside && next != nil {
			return next
		}
	}
	return nil
}

// next is the element that follows another one among those of its parent.
func (p *elementPlaces) next(element *selem) *selem {
	parent := p.parents[element]
	if parent == nil {
		return nil
	}
	if at := slices.Index(parent.kids, element) + 1; at > 0 && at < len(parent.kids) {
		return parent.kids[at]
	}
	return nil
}

// nextItem is the element that follows a paragraph, or the next item of a list when the paragraph ends one.
func (p *elementPlaces) nextItem(element *selem) *selem {
	next := p.next(element)
	for at := p.parents[element]; next == nil && at != nil && (at.role == "LBody" || at.role == "LI"); at = p.parents[at] {
		next = p.next(at)
	}
	return next
}

// firstText is the first element of a page's text that is not in a float or a note.
func (p *elementPlaces) firstText(list []spot) *selem {
	for _, s := range list {
		if !p.within(s.element, func(role string) bool { return floatRoles[role] || role == "FENote" || role == "Figure" }) {
			return s.element
		}
	}
	return nil
}

// noted reports an element of a note.
func (p *elementPlaces) noted(element *selem) bool {
	return p.within(element, func(role string) bool { return role == "FENote" })
}

// within reports whether an element or one around it has such a role.
func (p *elementPlaces) within(element *selem, such func(role string) bool) bool {
	for ; element != nil; element = p.parents[element] {
		if such(element.role) {
			return true
		}
	}
	return false
}

// columnEnd is the right end of the column a place stands in: the one that most lines beginning there have; without such
// lines the place itself. A piece of a line that more of it follows, on another baseline, does not end one.
func columnEnd(list []spot, x float64) float64 {
	const grain = 3
	counts := map[int]int{}
	most, end := 0, x
	for _, s := range list {
		if s.box[0] > x+columnIndent || s.box[2] < x+columnReach || slices.ContainsFunc(list, func(other spot) bool {
			return s.goesOnAt(other.box) && other.box[0] <= s.box[2]+behindText
		}) {
			continue
		}
		at := int(math.Round(s.box[2] / grain))
		counts[at]++
		if counts[at] > most || counts[at] == most && s.box[2] > end {
			most, end = counts[at], s.box[2]
		}
	}
	return end
}

// distance is how far below and beside a place a line or picture begins, in a column that ends at right.
func (s spot) distance(where place, right float64) float64 {
	distance := s.box[1] - where.top
	if s.later {
		distance += laterLine
	}
	if math.IsNaN(where.x) || where.top <= 0 { // a slide's place, at the page's upper edge, shows all of it
		return distance
	}
	beside := float64(sideways * max(s.box[0]-where.x, 0))
	if s.box[2] <= right+pictureSlack && !s.tail {
		beside = min(beside, centred)
	}
	if !s.numbered(where) && where.x-s.box[0] > columnReach && s.box[2]-where.x < lineEnd {
		beside = centred
	}
	return distance + beside + float64(behind*max(where.x-s.box[2], 0)) + float64(within*max(where.x-s.box[0], 0))
}

// numbered reports whether a place lies in the end of a formula, where the anchor of its number stands.
func (s spot) numbered(where place) bool {
	return s.element.role == "Formula" && where.x >= s.box[0] && where.x < s.box[2]
}

func (p *elementPlaces) last(list []spot) *selem {
	var found *selem
	lowest := math.Inf(-1)
	for _, s := range list {
		if s.box[3] > lowest {
			found, lowest = s.element, s.box[3]
		}
	}
	return found
}

// tableParts are what stands between a table and the text in its cells.
var tableParts = map[string]bool{"TR": true, "TH": true, "TD": true}

// whole is the table or float a place stands before, when the element found is what it begins with: a reference to a
// table leads to the table, not into its first cell. One with something above the place holds it, and the element stays.
func (p *elementPlaces) whole(element *selem, where place) *selem {
	row := element
	for at := p.parents[element]; at != nil; at = p.parents[at] {
		if tableParts[at.role] {
			row = at
			continue
		}
		captioned := at.role == groupRole && p.parents[at] != nil && floatRoles[p.parents[at].role]
		switch {
		case at.role == "Table" && at.kids[0] == row:
		case (captioned || floatRoles[at.role]) && !p.above(at, element, where):
		default:
			return element
		}
		if captioned {
			return at
		}
		element = at
	}
	return element
}

// above reports whether something of a float, besides the element found in it, ends above a place.
func (p *elementPlaces) above(float, found *selem, where place) bool {
	return slices.ContainsFunc(p.spots[where.page], func(s spot) bool {
		return s.box[3] < where.top && p.inside(s.element, float) && !p.inside(s.element, found)
	})
}

func (p *elementPlaces) inside(element, outer *selem) bool {
	for ; element != nil; element = p.parents[element] {
		if element == outer {
			return true
		}
	}
	return false
}
