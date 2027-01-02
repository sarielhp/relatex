package pdftag

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Where the document's references lead (decision 105, "Where a link leads"). An anchor may stand far from what it marks:
// that of a float whose label is typed after its caption, that of a bibliography's entry left of its column. The document
// knows the element itself: the node a reference leads to, and the entry with the key that a citation's place is named after.

// destKey names a destination of the PDF, "" for none.
func (f *pdfFile) destKey(dict pdfDict) string {
	dest := dict["/Dest"]
	if action := f.dict(dict["/A"]); action != nil {
		if action.text("/S") != "/GoTo" {
			return ""
		}
		dest = action["/D"]
	}
	if dest == nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimPrefix(fmt.Sprint(f.resolve(dest)), "u:"), "/") // a string, or a name
}

// knownTarget is the element that the document knows a link to mark, nil for none. It is certain when the text says so
// too: it has the number that the link prints, or it is the only entry with the key.
type knownTarget struct {
	element *selem
	certain bool
	numbers func(*selem) bool // whether another element has the number too, nil for an entry
	page    bool              // whether the link prints the page, not the element's number
	same    []*selem          // the entries with the key where a document has several lists of references
}

// knownTargets finds the element that a link annotation marks, by its reference or by the key of its destination.
func (t *tagger) knownTargets() func(annot, key string) knownTarget {
	references := t.linkTargets()
	shown := map[string]func(*selem) bool{}
	return func(annot, key string) knownTarget {
		if link := t.linkElements[annot]; link != nil && references[link.leaf].node != "" {
			reference := references[link.leaf]
			if note := t.builder.notesByID[reference.node]; note != nil {
				return knownTarget{element: noteText(note), certain: true}
			}
			element := t.builder.elementOf(reference.node)
			numbers, known := shown[reference.number]
			if !known {
				numbers = t.shows(reference.number)
				shown[reference.number] = numbers
			}
			return knownTarget{element: element, certain: element != nil && numbers(element), numbers: numbers, page: reference.page}
		}
		return t.builder.knownEntry(t.builder.entriesOf(key))
	}
}

// noteText is the first paragraph of a note, else the note: its place is nearer to the text above it where the lines are far apart
// (papers6/1469).
func noteText(note *selem) *selem {
	if at := slices.IndexFunc(note.kids, func(kid *selem) bool { return kid.role == "P" }); at >= 0 {
		return note.kids[at]
	}
	return note
}

// shows is the test whether an element's text begins with a number, "S.1" in "Theorem S.1." and "[7]", or is a formula with it, "(B1)";
// a float's caption or an item's label counts for it, the cells of a table do not.
func (t *tagger) shows(number string) func(*selem) bool {
	number = strings.Trim(strings.TrimSpace(number), "()[]")
	if number == "" {
		return func(*selem) bool { return false }
	}
	begins := regexp.MustCompile(`^(?:(?:\p{L}+-)?\p{L}{3,}\.?\s+)?[(\[]?` + regexp.QuoteMeta(number) + `(?:$|[^\d.]|\.(?:$|\D))`)
	printed := "(" + number + ")"
	var shows func(element *selem) bool
	shows = func(element *selem) bool {
		if element.role == "Formula" {
			formula := strings.TrimSpace(element.alt)
			return strings.HasPrefix(formula, printed) || strings.HasSuffix(formula, printed)
		}
		if element.leaf == "" {
			return element.role != "TR" && slices.ContainsFunc(element.kids, shows)
		}
		return begins.MatchString(strings.TrimSpace(t.builder.leafText(element.leaf)))
	}
	return shows
}

// leads is the node a reference leads to, "" for any other item.
func (item contentItem) leads() string {
	if item.Type != "reference" {
		return ""
	}
	return item.Target
}

// linkReference is where the reference in a link's text leads, the number it prints, and whether that is a page.
type linkReference struct {
	node, number string
	page         bool
}

// linkTargets are the references in the links' text, by the leaf of the Link; a link with references to several nodes has none.
// A reference is that link's own: two figures in one float may have one place, and a theorem without a place of its own has
// that of the heading before it, which other links mean.
func (t *tagger) linkTargets() map[string]linkReference {
	references := map[string]linkReference{}
	t.eachReference(func(link string, call noteCall) {
		reference := linkReference{call.target, string(normalized(call.text)), call.page}
		if known, ok := references[link]; ok && known.node != reference.node {
			reference = linkReference{}
		}
		references[link] = reference
	})
	return references
}

// eachReference visits the document's references and calls of notes with the leaves of the Links that hold their glyphs.
func (t *tagger) eachReference(visit func(link string, reference noteCall)) {
	texts := readingTexts(t.builder.pieces())
	maps.DeleteFunc(texts, func(_ string, text *readingText) bool { return len(text.references)+len(text.calls) == 0 })
	if len(texts) == 0 {
		return
	}
	byLeaf := t.textGlyphs()
	for _, leaf := range slices.Sorted(maps.Keys(texts)) {
		read := t.readRunes(byLeaf[leaf])
		places := besides(read, texts[leaf].runes)
		for _, reference := range slices.Concat(texts[leaf].references, texts[leaf].calls) {
			for _, link := range t.linksOf(callGlyphs(read, places, reference)) {
				visit(link, reference)
			}
		}
	}
}

// linksOf are the leaves of the Links that glyphs are in.
func (t *tagger) linksOf(refs []glyphRef) []string {
	var links []string
	for _, ref := range refs {
		if leaf := t.binding.leafOf[ref]; t.linkHosts[leaf] != nil && !slices.Contains(links, leaf) {
			links = append(links, leaf)
		}
	}
	return links
}

// knownEntry is the target of a citation by the entries that have its key: certain where there is one.
func (b *builder) knownEntry(entries []string) knownTarget {
	known := knownTarget{certain: len(entries) == 1}
	for _, entry := range entries {
		if element := b.elementOf(entry); element != nil {
			known.element = cmp.Or(known.element, element)
			known.same = append(known.same, element)
		}
	}
	return known
}

// entriesOf are the nodes of the bibliography's entries that a destination is named after ("cite.KEY", biblatex's "cite.0@KEY").
func (b *builder) entriesOf(key string) []string {
	name, cited := strings.CutPrefix(key, "cite.")
	if !cited {
		return nil
	}
	if section, after, sectioned := strings.Cut(name, "@"); sectioned && strings.Trim(section, "0123456789") == "" {
		name = after // a key may have an @ of its own, team@x
	}
	var found []string
	for _, entry := range b.doc.Citations.Entries {
		if entry.Key == name && len(entry.Blocks) > 0 {
			found = append(found, entry.Blocks[0])
		}
	}
	return found
}

// elementOf is the first element of a node, a formula's for a row of it; nil for one without any.
func (b *builder) elementOf(node string) *selem {
	for ; node != ""; node = b.parents[node] {
		if element := cmp.Or(b.built[node], b.leaves[node]); element != nil {
			return element
		}
		if b.doc.Nodes[node].Type != "math_row" {
			return nil
		}
	}
	return nil
}

// marked is the element a destination marks: the one the document knows, where it stands on the page the place is on or is
// certain, else the one the place shows. A certain one on another page yields to one with the number at the place itself.
// What the place shows in the document's element is nearer (an item's number, a row of an equation), and so is the row that
// an equation begins with, whose last row has the number; but a float or a table is named whole. away: the
// element does not stand on the place's page. The number of a label in a display without one is another element's, a proof's, and the
// place shows that one.
func (p *elementPlaces) marked(known knownTarget, where place) (marked *selem, away bool) {
	shown := p.at(where)
	if known.element == nil {
		return shown, false
	}
	// The entry of one of several lists that the place stands at (a bibliography per section, decision 267).
	if at := slices.IndexFunc(known.same, func(entry *selem) bool { return p.inside(shown, p.holder(entry)) }); at >= 0 {
		known.element = known.same[at]
	}
	element := p.holder(p.numberOf(known.element))
	switch here := p.stands(known.element, where.page); {
	case !here && (!known.certain || known.numbers != nil && shown != nil && known.numbers(p.numbered(shown))):
		return shown, false
	case floatRoles[element.role] || element.role == groupRole || element.role == "Table":
		return element, !here
	case p.inside(shown, element) || p.begins(shown, element):
		return shown, false
	case here && known.page && shown != nil && p.leftBehind(element, where):
		return shown, false // \pageref to a label behind a list: it has the number of its section and the place of the last item (books/0014)
	case here && !known.certain && known.numbers != nil && p.unnumbered(element) && shown != nil && shown.role != "Formula":
		return shown, false
	case here && !known.certain && known.numbers != nil && shown != nil && p.openedBy(p.next(element), shown):
		return shown, false // a label that ends a paragraph, right before the display, list or item it is meant for (books/0007, \symlabel)
	case here:
		return element, false
	}
	return p.opening(element), true
}

// leftBehind is whether an element is a heading that ends above a place on its page.
func (p *elementPlaces) leftBehind(element *selem, where place) bool {
	return headingLevel.MatchString(element.role) && !slices.ContainsFunc(p.spots[where.page], func(s spot) bool {
		return p.inside(s.element, element) && s.box[3] >= where.top
	})
}

// openedBy is whether an element is a display, a list or an item of one, and what is shown.
func (p *elementPlaces) openedBy(element, shown *selem) bool {
	return element != nil && element == shown && (element.role == "Formula" || element.role == "L" || element.role == "LI")
}

// unnumbered is whether an element is a formula, or a row of an equation, without a number.
func (p *elementPlaces) unnumbered(element *selem) bool {
	return element.role == "Formula" && !equationNumber.MatchString(strings.TrimSpace(p.numbered(element).alt))
}

// numbered is the row with the number of the equation that a row begins, else the element itself.
func (p *elementPlaces) numbered(element *selem) *selem {
	if parent := p.parents[element]; parent != nil {
		for _, row := range parent.kids {
			if p.begins(element, row) && equationNumber.MatchString(strings.TrimSpace(row.alt)) {
				return row
			}
		}
	}
	return element
}

// opening is the first row of the equation that a numbered one ends, else the element itself.
func (p *elementPlaces) opening(element *selem) *selem {
	if parent := p.parents[element]; parent != nil {
		for _, row := range parent.kids {
			if p.begins(row, element) {
				return row
			}
		}
	}
	return element
}

// aboveLetters is how far (bp) a link leads above the letters of a line, so that the whole line is below its place.
const aboveLetters = 3

// top is the place where an element begins, on the first page with something of it; false for one that stands nowhere. What of it
// goes on at the head of the next column is not its beginning.
func (p *elementPlaces) top(element *selem) (place, bool) {
	for _, page := range slices.Sorted(maps.Keys(p.spots)) {
		box, found := emptyBounds, false
		for _, s := range p.spots[page] {
			if !p.inside(s.element, element) || found && s.box[0] > box[2] && s.box[3] < box[1] {
				continue
			}
			box.add(s.box[0], s.box[1])
			box.add(s.box[2], s.box[3])
			found = true
		}
		if found {
			return place{page, box[0], box[1] - aboveLetters}, true
		}
	}
	return place{}, false
}

// headingLevel is the role of a heading.
var headingLevel = regexp.MustCompile(`^H\d$`)

// equationNumber is a number at the beginning or the end of a formula's text.
var equationNumber = regexp.MustCompile(`^\([\p{L}\d.]{1,9}\)(?:\s|$)|\([\p{L}\d.]{1,9}\)$`)

// begins reports whether a formula is a row before another one of the same display, without a number on the way.
func (p *elementPlaces) begins(row, last *selem) bool {
	if row == nil || row.role != "Formula" || last.role != "Formula" || p.parents[row] != p.parents[last] {
		return false
	}
	rows := p.parents[row].kids
	from, to := slices.Index(rows, row), slices.Index(rows, last)
	return from < to && !slices.ContainsFunc(rows[from:to], func(other *selem) bool {
		return other.role != "Formula" || equationNumber.MatchString(strings.TrimSpace(other.alt))
	})
}

// holder is the element that begins with another and is named instead of it: the float or table of a caption, the item of a
// list of its first paragraph.
func (p *elementPlaces) holder(element *selem) *selem {
	found, item := element, element
	captioned := false
	for at := p.parents[element]; at != nil; at = p.parents[at] {
		switch {
		case at.role == "Caption" || tableParts[at.role]:
			captioned = true
		case captioned && (floatRoles[at.role] || at.role == groupRole || at.role == "Table"):
			return at
		case at.role == "LBody" && at.kids[0] == item, at.role == "LI" && item.role == "LBody":
			item = at
			if at.role == "LI" {
				found = at
			}
		case !captioned:
			return found
		}
	}
	return found
}

// stands reports whether something of an element is on a page.
func (p *elementPlaces) stands(element *selem, page int) bool {
	return slices.ContainsFunc(p.spots[page], func(s spot) bool { return p.inside(s.element, element) })
}
