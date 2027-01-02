package pdftag

import (
	"cmp"
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Where a note is read (decision 121, amendment 10): right after what calls it first, as a reader of the page looks down
// at it there. A note that nothing in the text calls, an address or a grant at the foot of the first page, has no such
// place and stays at the document's end.

// noteParents are the roles a note is put in; from any other element it goes out to one of them.
var noteParents = map[string]bool{"Document": true, "Sect": true, "LBody": true, "Div": true}

// wholeRoles are read as a whole: a note called in one of them follows it.
var wholeRoles = map[string]bool{"Aside": true, "Table": true, "Figure": true, "Caption": true, "TOC": true}

// placeNotes moves the notes at the document's end behind what calls them, those of one place in their own order.
func (b *builder) placeNotes(root *selem) {
	if len(b.doc.NoteOrder) == 0 {
		return
	}
	parents := map[*selem]*selem{}
	adoptAll(root, parents)
	callers := b.noteCallers()
	placed := map[*selem]*selem{} // the last note behind an element
	for _, id := range b.doc.NoteOrder {
		note, caller := b.notesByID[id], callers[id]
		if note == nil || caller == nil || parents[note] != root {
			continue
		}
		at := notePlace(caller, parents)
		if at == nil {
			continue
		}
		behind := at
		if last := placed[at]; last != nil {
			behind = last
		}
		root.kids = slices.DeleteFunc(root.kids, func(kid *selem) bool { return kid == note })
		parent := parents[at]
		parent.kids = slices.Insert(parent.kids, slices.Index(parent.kids, behind)+1, note)
		parents[note], placed[at] = parent, note
	}
}

func adoptAll(element *selem, parents map[*selem]*selem) {
	for _, kid := range element.kids {
		parents[kid] = element
		adoptAll(kid, parents)
	}
}

// noteCallers are the elements that call each note first, in the document's order: the paragraph, which goes on after its
// formulas, or a table's cell, which a title page's authors are too. A note called in another note is not called in the text.
func (b *builder) noteCallers() map[string]*selem {
	callers := map[string]*selem{}
	for _, id := range b.doc.BlockOrder {
		if parent := b.doc.Nodes[b.parents[id]].Type; parent == "note" || parent == "footnote" {
			continue
		}
		runs := b.split(b.doc.Nodes[id])
		for index, part := range runs {
			element := b.leaves[runID(b.doc.Nodes[id], len(runs), index)]
			if index == len(runs)-1 && slices.ContainsFunc(part.items, func(item contentItem) bool { return item.Type == "note_reference" }) {
				element = cmp.Or(b.ends[b.lastPart(id)], element) // behind a displayed formula its call is a paragraph of its own
			}
			if part.grid != nil {
				b.gridCallers(part.grid, callers)
				continue
			}
			b.itemCallers(part.items, element, callers)
		}
	}
	return callers
}

func (b *builder) itemCallers(items []contentItem, element *selem, callers map[string]*selem) {
	for _, item := range items {
		if item.Type == "note_reference" && callers[item.Target] == nil {
			callers[item.Target] = element
		}
		if item.Grid != nil {
			b.gridCallers(item.Grid, callers)
		}
	}
}

func (b *builder) gridCallers(grid *tableGrid, callers map[string]*selem) {
	for _, cell := range grid.Cells {
		b.itemCallers(cell.Content, b.leaves[cell.ID], callers)
	}
}

// lastPart is the block a paragraph ends with: a displayed formula interrupts it, and it goes on in a block of its own that
// begins with a small letter or a sign, or follows a formula that ends in a comma.
func (b *builder) lastPart(id string) string {
	beside := b.doc.Nodes[b.parents[id]].Children
	for at := slices.Index(beside, id) + 1; at > 0 && at < len(beside); at++ {
		next := b.doc.Nodes[beside[at]]
		interrupted := b.doc.Nodes[id].Type == "display_math"
		if next.Type != "display_math" && (!interrupted || next.Type != "paragraph" || !goesOn(next) && !b.endsInComma(id)) {
			break
		}
		id = beside[at]
	}
	return id
}

// markup is a tag of a formula's MathML.
var markup = regexp.MustCompile(`<[^>]*>`)

// endsInComma is whether a displayed formula ends in a sign after which the sentence goes on.
func (b *builder) endsInComma(display string) bool {
	formulas := b.doc.Nodes[display].Children
	if len(formulas) == 0 {
		return false
	}
	signs := strings.TrimSpace(html.UnescapeString(markup.ReplaceAllString(b.doc.Nodes[formulas[len(formulas)-1]].MathML, "")))
	return strings.HasSuffix(signs, ",") || strings.HasSuffix(signs, ";") || strings.HasSuffix(signs, ":")
}

func goesOn(paragraph node) bool {
	if len(paragraph.Content) == 0 || paragraph.Content[0].Type != "text" {
		return false
	}
	for _, letter := range paragraph.Content[0].Text {
		if !unicode.IsSpace(letter) {
			return !unicode.IsUpper(letter) && !unicode.IsDigit(letter)
		}
	}
	return false
}

// notePlace is the element a note called in another one follows; nil when the element is not in the tree.
func notePlace(at *selem, parents map[*selem]*selem) *selem {
	if at == nil || parents[at] == nil {
		return nil
	}
	for around := at; around != nil; around = parents[around] {
		if wholeRoles[around.role] {
			at = around
		}
	}
	for parents[at] != nil && !noteParents[parents[at].role] {
		at = parents[at]
	}
	if parents[at] == nil {
		return nil
	}
	return at
}
