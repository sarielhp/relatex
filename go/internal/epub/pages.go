package epub

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/pagetree"
)

// PageMark is where a page of the print PDF begins in the reading order: its physical number, its
// label (the printed number) and the main-text block it begins in (papersource.PageList).
// TextOffset and Word say where in that block's text the page begins (rune offset and the word
// there), 0 and "" when the page begins at the block's start or no glyph alignment proves the
// place; the EPUB package then marks the block, never a guessed word. Before names a descendant
// element of the block (a formula) the page begins at: the marker stands immediately before that
// element, never before the word that follows it.
type PageMark struct {
	Page       int64
	Label      string
	Node       string
	TextOffset int64
	Word       string
	Before     string
	// Split: Before is a formula broken across the previous page and this one; the package declares it.
	Split bool
	// Float: the page holds only floats set inside a running paragraph. Inside is that paragraph on the mark of
	// the page it resumes on: the inline marker goes into it, ahead of the floats' markers, else it stays at Node.
	Float  bool
	Inside string
}

// PageMarksValue is the marks as a plain value, for the export cache's configuration.
func PageMarksValue(marks []PageMark) []any {
	value := make([]any, len(marks))
	for index, mark := range marks {
		value[index] = []any{mark.Page, mark.Label, mark.Node, mark.TextOffset, mark.Word, mark.Before, mark.Split, mark.Float, mark.Inside}
	}
	return value
}

// PrintSource names the print edition the page list follows (dc:source): the PDF's file name and
// SHA-256; "" when the PDF cannot be read.
func PrintSource(pdf string) string {
	file, err := os.Open(pdf)
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return ""
	}
	return filepath.Base(pdf) + ", SHA-256 " + hex.EncodeToString(hash.Sum(nil))
}

// pageBreakSource is the package's pageBreakSource (decision 130): the PDF's identifier (its file
// name and SHA-256, PrintSource), else a statement naming the PDF by the document's title.
func pageBreakSource(printSource, title string) string {
	if printSource != "" {
		return printSource
	}
	if title == "" {
		title = "the document"
	}
	return "relatex: PDF page breaks of " + title
}

// pageEntry is one entry of the page list: the label and the link to its marker.
type pageEntry struct {
	label, href string
}

// flowParents are the elements a page-break marker (a span) may stand in as a child before a block:
// those whose content model takes phrasing content and that a reader does not name from their
// content. A block in any other element (a heading, a list, a table row, a figure whose caption
// must stay first, a formula) is marked before that element instead.
var flowParents = map[string]bool{"div": true, "section": true, "main": true, "article": true, "aside": true,
	"header": true, "footer": true, "blockquote": true, "li": true, "dd": true, "td": true, "th": true, "p": true,
	"details": true}

// markPages puts a page-break marker (epub:type pagebreak, role doc-pagebreak, the label as its
// name) before the element of each mark's block, in the content documents the page was split
// into, and returns the page list: one marker for every mark, in order (decision 130). A mark
// that begins inside its block's text (its TextOffset, decision 094 item 1 as amended
// 2026-12-10) is instead put inline, immediately before that word inside the block's element,
// when the word stands where the mark says and no element that blocks markers holds it; the web
// page keeps the block marker. A mark whose block is not on the page goes with the next mark
// that has a place, so no page is marked before its own block would be; a mark without a block
// (a page after the text) and those still waiting at the end go at the end of the last document.
//
// Marks must stand in the page list's order (decision 130), and each where its page begins. A
// block spanning several pages gives consecutive marks with the same block: a page beginning at
// a descendant element (its first glyphs are a formula's) names that element (Before) and its
// marker goes immediately before it, after an earlier page's inline marker in the same block
// (papers5/1402: page 27 begins at the formula in its paragraph, after page 26 begins at a word
// in it). Only when no such place can be established — the element is not in the block, or no
// inline place proved itself — does the mark keep the block marker before the block, even where
// that precedes an earlier page's inline marker in the same block: the inversion is then the
// page-list check's to report, never a licence to move the marker to the block's end, after its
// own page's words.
func markPages(documents []contentDocument, marks []PageMark) ([]pageEntry, []any) {
	if len(marks) == 0 || len(documents) == 0 {
		return nil, []any{}
	}
	places := blockPlaces(documents)
	elements := elementPlaces(documents)
	floats := floatPages{declared: []any{}, elements: elements}
	taken := documentIDs(documents)
	end := endPlace(documents)
	entries := []pageEntry{}
	waiting := []PageMark{}
	for _, mark := range marks {
		at, ok := places[mark.Node]
		if !ok && mark.Node != "" {
			waiting = append(waiting, mark)
			continue
		}
		if !ok {
			at = end
		}
		for _, each := range waiting {
			entries = append(entries, insertMarker(documents, at, each, taken))
		}
		waiting = waiting[:0]
		inline := mark
		if mark.Inside != "" {
			inline.Node = mark.Inside
		}
		entry, done := insertInlineMarker(documents, elements, inline, taken)
		floats.follow(mark, done)
		if done {
			entries = append(entries, entry)
			continue
		}
		entries = append(entries, insertMarker(documents, at, mark, taken))
	}
	for _, mark := range waiting {
		entries = append(entries, insertMarker(documents, end, mark, taken))
	}
	return entries, floats.declared
}

// floatPages collects the pages that hold only a float inside a running paragraph: declared, and those the next page
// still decides.
type floatPages struct {
	declared []any
	pending  []PageMark
	elements map[string]elementPlace
}

// follow takes the next mark, and whether its marker went inline. The floats' pages before it are declared only when
// its marker went ahead of theirs: a float set before the paragraph that runs over its page, as one of the section before, is in order.
func (f *floatPages) follow(mark PageMark, inline bool) {
	if mark.Float {
		f.pending = append(f.pending, mark)
		return
	}
	if inline && mark.Inside != "" {
		paragraph := f.elements[mark.Inside]
		for _, float := range f.pending {
			if own, ok := f.elements[float.Node]; !ok || own.order > paragraph.order {
				f.declared = append(f.declared, ojson.Object{{"page", float.Page}, {"block", float.Node}})
			}
		}
	}
	f.pending = f.pending[:0]
}

// splitFormulaPages declares the pages that begin inside a formula, whose markers stand before it.
func splitFormulaPages(marks []PageMark) []any {
	declared := []any{}
	for _, mark := range marks {
		if mark.Split {
			declared = append(declared, ojson.Object{{"page", mark.Page}, {"formula", mark.Before}})
		}
	}
	return declared
}

// documentIDs are the ids the content documents use.
func documentIDs(documents []contentDocument) map[string]bool {
	taken := map[string]bool{}
	for _, document := range documents {
		for _, child := range document.body {
			child.Walk(func(n *pagetree.Node) {
				if id, ok := n.Attr("id"); ok {
					taken[id] = true
				}
			})
		}
	}
	return taken
}

// makeMarker is a mark's empty page-break span and its label.
func makeMarker(mark PageMark, taken map[string]bool) (*pagetree.Node, string, string) {
	id := markerID(mark.Page, taken)
	label := mark.Label
	if label == "" {
		label = strconv.FormatInt(mark.Page, 10)
	}
	marker := &pagetree.Node{Name: "span", Attrs: []pagetree.Attribute{{Name: "id", Value: id}, {Name: "epub:type", Value: "pagebreak"},
		{Name: "role", Value: "doc-pagebreak"}, {Name: "aria-label", Value: label}}}
	return marker, id, label
}

// insertMarker puts the mark's marker at the place and returns its page-list entry.
func insertMarker(documents []contentDocument, at place, mark PageMark, taken map[string]bool) pageEntry {
	marker, id, label := makeMarker(mark, taken)
	at.insert(marker)
	return pageEntry{label: label, href: documents[at.document].name + "#" + id}
}

// elementPlace is an element by id and its ancestors (the body as nil, then each element down
// to the element itself), and how many elements with an id come before it.
type elementPlace struct {
	document, order int
	node            *pagetree.Node
	path            []*pagetree.Node
}

// elementPlaces maps each element id to where it stands.
func elementPlaces(documents []contentDocument) map[string]elementPlace {
	places := map[string]elementPlace{}
	for index := range documents {
		for _, child := range documents[index].body {
			collectElements(child, []*pagetree.Node{nil}, index, places)
		}
	}
	return places
}

// collectElements records n and its descendants, path holding n's ancestors (nil for the body).
func collectElements(n *pagetree.Node, path []*pagetree.Node, document int, places map[string]elementPlace) {
	if n.Name == "" {
		return
	}
	full := append(slices.Clone(path), n)
	if id, ok := n.Attr("id"); ok {
		if _, seen := places[id]; !seen {
			places[id] = elementPlace{document: document, order: len(places), node: n, path: full}
		}
	}
	if n.Name == "math" || n.Name == "svg" {
		return
	}
	for _, child := range n.Children {
		collectElements(child, full, document, places)
	}
}

// inTable: a page that begins inside a table keeps its block marker (decision 094 as amended):
// the word's place in the table's reading order is the table writer's, not the paragraph's.
func inTable(n *pagetree.Node) bool {
	switch n.Name {
	case "table", "thead", "tbody", "tfoot", "tr", "td", "th":
		return true
	}
	return false
}

// uncountedParents are subtrees whose text is not the node's text for a word offset: a formula
// or drawing's text, and raw-text elements.
var uncountedParents = map[string]bool{"math": true, "svg": true, "script": true, "style": true}

// insertInlineMarker puts the mark's marker inline, immediately before the word at its text
// offset inside its block's element, splitting the text node there — or, when the page begins
// at a descendant element (Before), immediately before that element (insertBeforeMarker). It
// reports false, and puts nothing, when the offset does not stand at the mark's word in the
// element's counted text, or
// an element that blocks markers (a heading, a link, a figure, a formula's neighbour) holds
// the element or the word; the block marker then stands as before.
func insertInlineMarker(documents []contentDocument, elements map[string]elementPlace, mark PageMark, taken map[string]bool) (pageEntry, bool) {
	if mark.Before != "" {
		// The page begins at that descendant element, not at the word after it: only its own
		// place may be used, never the following word (which would mark the page after the
		// element it begins at).
		return insertBeforeMarker(documents, elements, mark, taken)
	}
	if mark.TextOffset <= 0 || mark.Word == "" {
		return pageEntry{}, false
	}
	at, ok := elements[mark.Node]
	if !ok || blocksMarkers(at.node) || inTable(at.node) {
		return pageEntry{}, false
	}
	for _, ancestor := range at.path[1 : len(at.path)-1] {
		if ancestor != nil && (blocksMarkers(ancestor) || inTable(ancestor)) {
			return pageEntry{}, false
		}
	}
	parent, child, split, found := textAtOffset(at.node, mark.TextOffset)
	if !found {
		// The word is in an element no marker may stand in: a link that begins with it takes the marker before it.
		parent, child, found = linkOpeningAt(at.node, mark.TextOffset)
		split = 0
	}
	// The word may go on in the next element: an emphasized one with the comma after it.
	if !found || !hasWordPrefix([]rune(countedText(at.node)), mark.TextOffset, mark.Word) {
		return pageEntry{}, false
	}
	marker, id, label := makeMarker(mark, taken)
	if split == 0 {
		parent.Children = append(parent.Children[:child:child], append([]*pagetree.Node{marker}, parent.Children[child:]...)...)
		return pageEntry{label: label, href: documents[at.document].name + "#" + id}, true
	}
	text := parent.Children[child]
	rest := &pagetree.Node{Text: text.Text[split:]}
	parent.Children[child].Text = text.Text[:split]
	parent.Children = append(parent.Children[:child+1:child+1],
		append([]*pagetree.Node{marker, rest}, parent.Children[child+1:]...)...)
	return pageEntry{label: label, href: documents[at.document].name + "#" + id}, true
}

// insertBeforeMarker puts the mark's marker immediately before the descendant element its page
// begins at (Before), inside that element's parent. It reports false, and puts nothing, when
// the block or the element is not established: the block is missing or held by an element that
// blocks markers, the descendant is not in the block's element, or an element that blocks
// markers holds the descendant from its parent inward (the marker would stand inside a heading,
// a link, a table or the like). The element itself may block markers inside it (a formula): the
// marker stands before it, not in it. The block marker then stands as before.
func insertBeforeMarker(documents []contentDocument, elements map[string]elementPlace, mark PageMark, taken map[string]bool) (pageEntry, bool) {
	at, ok := elements[mark.Node]
	if !ok || blocksMarkers(at.node) || inTable(at.node) {
		return pageEntry{}, false
	}
	for _, ancestor := range at.path[1 : len(at.path)-1] {
		if ancestor != nil && (blocksMarkers(ancestor) || inTable(ancestor)) {
			return pageEntry{}, false
		}
	}
	before, ok := elements[mark.Before]
	if !ok || before.node == at.node || len(before.path) < 3 {
		return pageEntry{}, false
	}
	block := slices.Index(before.path, at.node)
	parent := before.path[len(before.path)-2]
	if block < 0 || block == len(before.path)-1 || parent == nil {
		return pageEntry{}, false
	}
	for _, ancestor := range before.path[block+1 : len(before.path)-1] {
		if ancestor != nil && (blocksMarkers(ancestor) || inTable(ancestor)) {
			return pageEntry{}, false
		}
	}
	for index, child := range parent.Children {
		if child != before.node {
			continue
		}
		marker, id, label := makeMarker(mark, taken)
		parent.Children = append(parent.Children[:index:index],
			append([]*pagetree.Node{marker}, parent.Children[index:]...)...)
		return pageEntry{label: label, href: documents[before.document].name + "#" + id}, true
	}
	return pageEntry{}, false
}

func letterOrDigit(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// hasWordPrefix is whether the counted runes from offset begin with the mark's word, the next
// counted rune not continuing it as a longer word (a reference set against the word, with no
// space, does not continue it).
func hasWordPrefix(counted []rune, offset int64, word string) bool {
	if offset < 0 || offset >= int64(len(counted)) {
		return false
	}
	end := offset
	for _, want := range word {
		if end >= int64(len(counted)) || counted[end] != want {
			return false
		}
		end++
	}
	return end >= int64(len(counted)) || !letterOrDigit(counted[end])
}

// textAtOffset finds the text node holding the rune at offset in element's counted text (every
// text node but a formula's or drawing's), with its parent, child index and byte split.
// The node holding the offset must not stand in an element that blocks markers.
// The counted text includes link text (a reference's printed number or name), and the document
// text a page offset was aligned against includes a reference span's printed text too
// (nodeTextRunes), so an offset past a reference stands at the same place in both. An offset
// inside the link itself finds no unblocked node and keeps the block marker; hasWordPrefix
// guards the rest: the mark's word must stand at the offset in the counted text, or no inline
// marker is put there.
func textAtOffset(element *pagetree.Node, offset int64) (*pagetree.Node, int, int, bool) {
	counted := int64(0)
	var found *pagetree.Node
	foundChild, foundSplit := 0, 0
	var walk func(parent *pagetree.Node, blocked bool)
	walk = func(parent *pagetree.Node, blocked bool) {
		for index, child := range parent.Children {
			if found != nil {
				return
			}
			if child.Name == "" {
				runes := []rune(child.Text)
				if !blocked && counted <= offset && offset < counted+int64(len(runes)) {
					found, foundChild = child, index
					foundSplit = len(string(runes[:offset-counted]))
				}
				counted += int64(len(runes))
				continue
			}
			if uncountedParents[child.Name] {
				continue
			}
			walk(child, blocked || blocksMarkers(child))
		}
	}
	walk(element, false)
	if found == nil {
		return nil, 0, 0, false
	}
	return elementParentOf(element, found), foundChild, foundSplit, true
}

// linkOpeningAt is the outermost link whose printed text begins at offset (white space aside), with its parent
// and place there: a page beginning at a footnote mark or a reference is marked before the link, which no marker
// may stand in. ok is false when no link does, or an element that blocks markers holds it.
func linkOpeningAt(element *pagetree.Node, offset int64) (*pagetree.Node, int, bool) {
	counted := 0
	var parent *pagetree.Node
	at := 0
	var walk func(node *pagetree.Node)
	walk = func(node *pagetree.Node) {
		for index, child := range node.Children {
			if parent != nil || int64(counted) > offset {
				return
			}
			switch {
			case child.Name == "":
				counted += utf8.RuneCountInString(child.Text)
			case uncountedParents[child.Name]:
			case child.Name == "a" && opensAt(child, offset-int64(counted)):
				parent, at = node, index
			case blocksMarkers(child):
				counted += utf8.RuneCountInString(countedText(child))
			default:
				walk(child)
			}
		}
	}
	walk(element)
	return parent, at, parent != nil
}

// opensAt: the rune at place in the element's counted text is its first that is not white space.
func opensAt(element *pagetree.Node, place int64) bool {
	text := []rune(countedText(element))
	return place >= 0 && place < int64(len(text)) && !unicode.IsSpace(text[place]) &&
		strings.TrimSpace(string(text[:place])) == ""
}

// countedText is the element's text as textAtOffset counts it.
func countedText(element *pagetree.Node) string {
	text := strings.Builder{}
	for _, child := range element.Children {
		switch {
		case child.Name == "":
			text.WriteString(child.Text)
		case !uncountedParents[child.Name]:
			text.WriteString(countedText(child))
		}
	}
	return text.String()
}

// elementParentOf is the parent of target in element's tree, for splitting its text.
func elementParentOf(element, target *pagetree.Node) *pagetree.Node {
	for _, child := range element.Children {
		if child == target {
			return element
		}
		if child.Name != "" {
			if parent := elementParentOf(child, target); parent != nil {
				return parent
			}
		}
	}
	return nil
}

// endContainers are the divisions the end of the text is looked for in, from the body down;
// trailers follow the text without being part of it (notes, navigation).
var (
	endContainers = map[string]bool{"main": true, "div": true, "section": true, "article": true}
	trailers      = map[string]bool{"aside": true, "nav": true, "footer": true, "script": true}
)

// endPlace is the end of the text: the end of the innermost division that ends the last
// document, before the notes and navigation that follow it.
func endPlace(documents []contentDocument) place {
	last := len(documents) - 1
	at := place{document: last, body: &documents[last].body}
	children := documents[last].body
	for {
		var final *pagetree.Node
		at.element = nil
		for index := len(children) - 1; index >= 0 && final == nil; index-- {
			switch child := children[index]; {
			case child.Name == "":
			case trailers[child.Name]:
				at.element = child
			default:
				final = child
			}
		}
		if final == nil || !textDivision(final) {
			return at
		}
		at.parent, children = final, final.Children
	}
}

// textDivision: main, a section or an article, or a division of the document's structure (the
// document, a section), not a display (a formula, a code block).
func textDivision(n *pagetree.Node) bool {
	_, structure := n.Attr("data-structure")
	return endContainers[n.Name] && (n.Name != "div" || structure)
}

func markerID(page int64, taken map[string]bool) string {
	id := "page-" + strconv.FormatInt(page, 10)
	for suffix := 2; taken[id]; suffix++ {
		id = "page-" + strconv.FormatInt(page, 10) + "-" + strconv.Itoa(suffix)
	}
	taken[id] = true
	return id
}

// place is where a block's markers go: before the element in its parent (or among the document's
// body children when parent is nil).
type place struct {
	document int
	parent   *pagetree.Node
	body     *[]*pagetree.Node
	element  *pagetree.Node
}

// insert puts the marker just before the element, after markers inserted there before; at the
// end of the parent when the place has no element (endPlace).
func (p place) insert(marker *pagetree.Node) {
	children := p.body
	if p.parent != nil {
		children = &p.parent.Children
	}
	if p.element == nil {
		*children = append(*children, marker)
		return
	}
	for index, child := range *children {
		if child == p.element {
			*children = append((*children)[:index:index], append([]*pagetree.Node{marker}, (*children)[index:]...)...)
			return
		}
	}
}

// blockPlaces maps each element id to its marker place: the element itself when its parent takes
// a marker, else its nearest ancestor whose parent does.
func blockPlaces(documents []contentDocument) map[string]place {
	places := map[string]place{}
	for index := range documents {
		body := &documents[index].body
		for _, child := range *body {
			collectPlaces(child, []*pagetree.Node{nil}, index, body, places)
		}
	}
	return places
}

// collectPlaces records the places of n and its descendants; path holds n's ancestors (nil for
// the body).
func collectPlaces(n *pagetree.Node, path []*pagetree.Node, document int, body *[]*pagetree.Node, places map[string]place) {
	if n.Name == "" {
		return
	}
	if id, ok := n.Attr("id"); ok {
		if _, seen := places[id]; !seen {
			places[id] = markerPlace(append(path, n), document, body)
		}
	}
	if n.Name == "math" || n.Name == "svg" {
		return
	}
	path = append(slices.Clip(path), n)
	for _, child := range n.Children {
		collectPlaces(child, path, document, body, places)
	}
}

// markerPlace: path runs from the body (nil) to the element; the place is the deepest element on
// it whose parent takes a marker, or the outermost element on it that blocks markers.
func markerPlace(path []*pagetree.Node, document int, body *[]*pagetree.Node) place {
	chosen := len(path) - 1
	for index := len(path) - 1; index >= 1; index-- {
		parent := path[index-1]
		if parent == nil || flowParents[parent.Name] {
			chosen = index
			break
		}
	}
	for index := 1; index < chosen; index++ {
		if blocksMarkers(path[index]) {
			chosen = index
			break
		}
	}
	return place{document: document, parent: path[chosen-1], body: body, element: path[chosen]}
}

// blocksMarkers: an element no marker may stand inside, even where its content takes one: a heading
// or a link would read the page number as part of its name, a formula or a drawing cannot hold one,
// a figure keeps its caption first, preformatted text its lines.
func blocksMarkers(n *pagetree.Node) bool {
	switch n.Name {
	case "h1", "h2", "h3", "h4", "h5", "h6", "a", "math", "svg", "figure", "pre", "button", "label":
		return true
	}
	return false
}
