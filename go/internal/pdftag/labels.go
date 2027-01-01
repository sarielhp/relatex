package pdftag

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The structure the model holds without naming it (decision 105, labels and navigation): a list
// item's printed label as Lbl, the document's title as Title, and a table of contents as TOC and
// TOCI. The model keeps an item's label as the first characters of its first paragraph, its title in
// the front matter beside the block that prints it, and a contents list as paragraphs that repeat the
// headings; route 1 (LaTeX's own tagging) tagged all three, and PDF/UA-2 readers navigate by them.

var (
	// bulletLabel opens an item of any list: a bullet, dash or star alone, as a word of its own.
	bulletLabel = regexp.MustCompile(`\A\s*[•·∙◦▪▸►‣⋆★∗–—*-](\s+|\z)`)
	// numberLabel opens an item of an ordered list: a number, roman numeral or letter, in
	// parentheses or before a period, parenthesis or colon ("1.", "(a)", "iv)", "3:").
	numberLabel = regexp.MustCompile(`\A\s*(\([0-9]+\)|\([ivxlcIVXLC]+\)|\([a-zA-Z]\)|([0-9]+|[ivxlcIVXLC]+|[a-zA-Z])[.):])(\s+|\z)`)
	// pageNumber ends a contents entry: its page, after leader dots or spaces.
	pageNumber = regexp.MustCompile(`[\s.·]+([0-9]+|[ivxlcdmIVXLCDM]+)\z`)
)

// itemLabel is the label an item's first paragraph begins with: the label's text, the whole texts of
// the paragraph it takes, and the bytes of the text behind them, spaces after it included.
type itemLabel struct {
	text  string
	whole int
	cut   int
}

// labelLeaf is the leaf of a paragraph's item label.
func labelLeaf(paragraph string) string { return paragraph + "#lbl" }

// textLabel finds the label an item's first paragraph begins with; "" when it has none: the one the
// document names (decision 214), else what looks like one: an ordered list's item may begin with a
// number, any item with a bullet. The paragraph must be one leaf (no table cuts it) and begin with text.
func (b *builder) textLabel(item node) string {
	if len(item.Children) == 0 {
		return ""
	}
	first := b.doc.Nodes[item.Children[0]]
	if first.Type != "paragraph" || len(first.Content) == 0 || first.Content[0].Type != "text" || len(splitRuns(first)) != 1 {
		return ""
	}
	if item.ItemLabel != nil {
		label, ok := namedLabel(first.Content, item.ItemLabel.Spans, item.ItemLabel.Characters)
		if !ok {
			return ""
		}
		b.textLabels[first.ID] = label
		return first.ID
	}
	if b.labelsNamed {
		return ""
	}
	text := first.Content[0].Text
	match := bulletLabel.FindStringIndex(text)
	if match == nil && b.doc.Nodes[b.parents[item.ID]].Type == "ordered_list" {
		match = numberLabel.FindStringIndex(text)
	}
	if match == nil {
		return ""
	}
	b.textLabels[first.ID] = itemLabel{text: strings.TrimSpace(text[:match[1]]), cut: match[1]}
	return first.ID
}

// namedLabel reads the label of so many whole texts and characters of the text behind them; ok is false for a label with a
// formula or a link in it, whose glyphs belong to leaves of their own.
func namedLabel(content []contentItem, spans, characters int) (label itemLabel, ok bool) {
	last := spans
	if characters == 0 {
		last--
	}
	if last < 0 || last >= len(content) {
		return itemLabel{}, false
	}
	for _, item := range content[:last+1] {
		if item.Type != "text" || item.ExternalLink != "" || composeSpacingAccents(item.Text) != item.Text {
			return itemLabel{}, false
		}
		label.text += item.Text
	}
	label.whole = spans
	if characters == 0 {
		label.text = strings.TrimSpace(label.text)
		return label, label.text != ""
	}
	letters := []rune(content[last].Text)
	if characters >= len(letters) {
		return itemLabel{}, false
	}
	rest := string(letters[characters:])
	label.cut = len(content[last].Text) - len(strings.TrimLeftFunc(rest, unicode.IsSpace))
	label.text = strings.TrimSpace(strings.TrimSuffix(label.text, rest))
	return label, label.text != ""
}

// labelPieces splits the text at index of a labelled paragraph into its label's piece and the rest.
func (b *builder) labelPieces(leaf string, index int, p piece) []piece {
	label, ok := b.textLabels[leaf]
	switch {
	case !ok || index > label.whole || index == label.whole && index > 0 && label.cut == 0:
		return []piece{p}
	case index < label.whole:
		p.leaf = labelLeaf(leaf)
		return []piece{p}
	case label.whole > 0:
		first := p
		first.leaf, first.text, p.text = labelLeaf(leaf), p.text[:label.cut], p.text[label.cut:]
		return []piece{first, p}
	}
	rest := p
	rest.text = p.text[label.cut:]
	return []piece{{leaf: labelLeaf(leaf), kind: pieceText, text: label.text, caps: p.caps}, rest}
}

// hungLabel is the glyphs at the end that spell the label: the package tasks sets the box of an item's label behind that of its text
// (decision 270). It is printed at the left of the text, which may begin with the same letters: "1. 1.5 metres".
func (t *tagger) hungLabel(held []glyphRef, label []rune) []glyphRef {
	for at := len(held) - 1; at > 0; at-- {
		if t.spells(held[at:], label) == len(held)-at {
			return held[at:]
		}
	}
	return nil
}

// leftOf is whether the first glyph stands at the left of the other one, on its line.
func (t *tagger) leftOf(one, other glyphRef) bool {
	if one.page != other.page {
		return false
	}
	here, there := t.painted[one.page][one.index].baseline, t.painted[other.page][other.index].baseline
	return math.Abs(here[1]-there[1]) < 1 && here[0] < there[0]
}

// bindLabels gives each item label the first glyphs its paragraph's binding holds, in paint order,
// when they spell it: the core owns an item's label as its paragraph's text (TeX sets the label's
// box first on the item's first line). A paragraph whose first glyphs do not spell its label keeps
// them, and its label returns to its expected text. It reports whether any label returned.
func (t *tagger) bindLabels() bool {
	labelled := t.builder.textLabels
	refs := map[string][]glyphRef{}
	for ref, leaf := range t.binding.leafOf {
		if _, ok := labelled[leaf]; ok {
			refs[leaf] = append(refs[leaf], ref)
		}
	}
	returned := false
	for leaf, label := range labelled {
		held := refs[leaf]
		slices.SortFunc(held, func(a, b glyphRef) int { return cmp.Or(a.page-b.page, a.index-b.index) })
		own := held[:t.spells(held, normalized(label.text))]
		if hung := t.hungLabel(held, normalized(label.text)); label.whole > 0 && len(hung) > 0 && (len(own) == 0 || t.leftOf(hung[0], held[0])) {
			own = hung
		}
		if len(own) == 0 {
			delete(labelled, leaf)
			returned = true
			continue
		}
		for _, ref := range own {
			t.binding.leafOf[ref] = labelLeaf(leaf)
		}
	}
	return returned
}

// spells is how many of the glyphs, from the first, spell the label; 0 when they do not.
func (t *tagger) spells(glyphs []glyphRef, label []rune) int {
	var read []rune
	for index, ref := range glyphs {
		painted := t.painted[ref.page]
		if ref.index >= len(painted) {
			return 0
		}
		read = append(read, normalized(painted[ref.index].text)...)
		if len(read) >= len(label) {
			if slices.Equal(read, label) {
				return index + 1
			}
			return 0
		}
	}
	return 0
}

// referenceLabel opens a bibliography entry: its key or number in brackets ("[Gup00]", "[12]").
var referenceLabel = regexp.MustCompile(`\A\s*\[[^\]\s]{1,16}\](\s+|\z)`)

// referenceEntry is the label of a bibliography entry's paragraph: the bracketed label its text opens
// with, else, for a paragraph the model marks as an entry, its number in brackets, which the text
// does not hold (cut 0; bindLabels drops it unless the glyphs spell it). ok is false for another
// paragraph.
func (b *builder) referenceEntry(kid *selem) (label itemLabel, ok bool) {
	if kid.role != "P" || kid.leaf == "" {
		return itemLabel{}, false
	}
	n := b.doc.Nodes[kid.leaf]
	if len(n.Content) == 0 || n.Content[0].Type != "text" || len(splitRuns(n)) != 1 {
		return itemLabel{}, false
	}
	text := n.Content[0].Text
	if match := referenceLabel.FindStringIndex(text); match != nil {
		return itemLabel{text: strings.TrimSpace(text[:match[1]]), cut: match[1]}, true
	}
	if entry := n.Content[0].Entry; entry > 0 {
		return itemLabel{text: "[" + strconv.Itoa(entry) + "]"}, true
	}
	return itemLabel{}, false
}

// continuesReference tells whether the kid is a further paragraph or a display of the entry that begins with the paragraph
// opening: the model marks both with one entry. It may open with a word in brackets, "[Preprint]".
func (b *builder) continuesReference(opening, kid *selem) bool {
	n := b.doc.Nodes[kid.leaf]
	if kid.role == "Formula" {
		n = b.doc.Nodes[b.parents[kid.leaf]]
	} else if kid.role != "P" {
		return false
	}
	entry := b.doc.Nodes[opening.leaf].Content[0].Entry
	return entry > 0 && len(n.Content) > 0 && n.Content[0].Entry == entry
}

// underHeading tells whether the paragraph is an entry the model marks and stands right behind a heading, the last of the
// elements before it.
func (b *builder) underHeading(before []*selem, entry *selem) bool {
	if len(before) == 0 {
		return false
	}
	role := before[len(before)-1].role
	return len(role) == 2 && role[0] == 'H' && b.doc.Nodes[entry.leaf].Content[0].Entry > 0
}

// markReferences makes each run of bibliography entries (paragraphs the model marks as entries or
// that open with a bracketed label) an L, each entry an LI with its label as Lbl and all its
// paragraphs in one LBody. A run is at least two entries long, or an entry alone right behind a heading that the bibliography
// goes on under ("References II").
func (b *builder) markReferences(element *selem) {
	for _, kid := range element.kids {
		b.markReferences(kid)
	}
	var out, list []*selem
	listed := false
	closeRun := func() {
		if len(list) > 1 || len(list) == 1 && listed && b.underHeading(out, list[0].kids[1].kids[0]) {
			listed = true
			for _, item := range list {
				opening := item.kids[1].kids[0]
				b.textLabels[opening.leaf], _ = b.referenceEntry(opening)
				item.kids[0] = b.leaf("Lbl", labelLeaf(opening.leaf))
			}
			out = append(out, &selem{role: "L", kids: list})
		} else if len(list) == 1 {
			out = append(out, list[0].kids[1].kids...)
		}
		list = nil
	}
	for _, kid := range element.kids {
		if len(list) > 0 {
			if body := list[len(list)-1].kids[1]; b.continuesReference(body.kids[0], kid) {
				body.kids = append(body.kids, kid)
				continue
			}
		}
		if _, entry := b.referenceEntry(kid); !entry {
			closeRun()
			out = append(out, kid)
			continue
		}
		list = append(list, &selem{role: "LI", kids: []*selem{nil, {role: "LBody", kids: []*selem{kid}}}})
	}
	closeRun()
	element.kids = out
}

// markTitle makes the paragraph that prints the front matter's title, a kid of the Document before
// its first section, a Title holding it.
func (b *builder) markTitle(root *selem) {
	title, _ := b.doc.Frontmatter.Title.(string)
	want := letters(title)
	if len(want) == 0 {
		return
	}
	if b.doc.Frontmatter.TitleInferred {
		b.markHandTitle(root)
		return
	}
	for index, kid := range root.kids {
		if kid.role != "P" && kid.role != "Title" {
			return
		}
		if named := b.doc.Frontmatter.TitleBlocks; len(named) > 0 {
			if kid.leaf == named[0] {
				root.kids[index] = &selem{role: "Title", kids: []*selem{kid}}
				return
			}
			continue
		}
		if kid.leaf == "" || !strings.HasPrefix(letters(b.leafText(kid.leaf)), want) {
			continue
		}
		if extra := len([]rune(letters(b.leafText(kid.leaf)))) - len([]rune(want)); extra <= titleMarks {
			root.kids[index] = &selem{role: "Title", kids: []*selem{kid}}
		}
		return
	}
}

// markHandTitle makes the paragraphs of a title set by hand (decision 216), the lines of one, a Title holding them all. A picture may stand
// before them.
func (b *builder) markHandTitle(root *selem) {
	named := b.doc.Frontmatter.TitleBlocks
	first := slices.IndexFunc(root.kids, func(kid *selem) bool { return kid.leaf != "" && kid.leaf == named[0] })
	if first < 0 || first+len(named) > len(root.kids) {
		return
	}
	lines := slices.Clone(root.kids[first : first+len(named)])
	if !slices.EqualFunc(lines, named, func(kid *selem, id string) bool { return kid.role == "P" && kid.leaf == id }) {
		return
	}
	root.kids = slices.Replace(root.kids, first, first+len(named), &selem{role: "Title", kids: lines})
}

// titleMarks bounds the characters a title paragraph may print after the title (\thanks marks).
const titleMarks = 3

// letters is a text's letters and digits, lower case.
func letters(text string) string {
	var out strings.Builder
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out.WriteRune(unicode.ToLower(r))
		}
	}
	return out.String()
}

// leafText is the text a block leaf's content prints.
func (b *builder) leafText(leaf string) string {
	var text strings.Builder
	for _, item := range b.doc.Nodes[leaf].Content {
		text.WriteString(item.Text)
	}
	return text.String()
}

// markContents wraps each run of contents entries among an element's kids, and its descendants', in
// a TOC with a TOCI for each: paragraphs that print a heading of the document and a page number.
// A run is at least two entries long. Each TOCI refers to its heading (/Ref, PDF/UA-2 8.2.5.8): the
// first heading of its name no entry took yet. More entries with one name than headings that have it leave no telling which is the short
// title of another heading (\section[Results]{Preliminary results}): they refer to none, and settleContents takes them out.
func (b *builder) markContents(element *selem) {
	headings := b.headingTexts()
	if len(headings) == 0 {
		return
	}
	taken := map[string]int{}
	entry := func(kid *selem) string {
		if kid.role != "P" || kid.leaf == "" {
			return ""
		}
		return namesHeading(headings, b.leafText(kid.leaf))
	}
	target := func(name string, claims int) *selem {
		ids := headings[name]
		if claims > len(ids) {
			return nil
		}
		index := min(taken[name], len(ids)-1)
		taken[name]++
		return b.leaves[ids[index]]
	}
	place := func(heading *selem) int {
		return slices.IndexFunc(b.doc.BlockOrder, func(id string) bool { return b.leaves[id] == heading })
	}
	var walk func(*selem)
	walk = func(parent *selem) {
		for _, kid := range parent.kids {
			walk(kid)
		}
		parent.kids = contentsRuns(parent.kids, entry, target, place)
	}
	walk(element)
}

// dropCrossed takes the heading from the entries of a list that refer to one out of the order of the others: an entry is the short title
// of another heading then.
func dropCrossed(entries []*selem, place func(*selem) int) {
	entries = slices.DeleteFunc(slices.Clone(entries), func(entry *selem) bool { return entry.ref == nil })
	places := make([]int, len(entries))
	for index, entry := range entries {
		places[index] = place(entry.ref)
	}
	for index, out := range paperdoc.OutOfOrder(places) {
		if out {
			entries[index].ref = nil
		}
	}
}

// contentsRuns replaces each run of at least two entries in kids by a TOC.
func contentsRuns(kids []*selem, entry func(*selem) string, target func(name string, claims int) *selem, place func(*selem) int) []*selem {
	var out []*selem
	for start := 0; start < len(kids); {
		end := start
		for end < len(kids) && entry(kids[end]) != "" {
			end++
		}
		if end-start < 2 {
			out = append(out, kids[start])
			start++
			continue
		}
		contents := &selem{role: "TOC"}
		claims := map[string]int{}
		for _, kid := range kids[start:end] {
			claims[entry(kid)]++
		}
		for _, kid := range kids[start:end] {
			contents.kids = append(contents.kids, &selem{role: "TOCI", kids: []*selem{kid}, ref: target(entry(kid), claims[entry(kid)])})
		}
		dropCrossed(contents.kids, place)
		out = append(out, contents)
		start = end
	}
	return out
}

// settleContents runs after pruning: a TOCI whose heading was pruned (no glyph of the heading was
// bound to it; papers3/0629's "5 Superfluid transport ..." heading) can name no /Ref, which PDF/UA-2
// requires of every TOCI (8.2.5.8). Such an entry leaves its TOC: its paragraph stands in the TOC's
// place, between TOCs of the entries before and after it that keep their targets.
func settleContents(root *selem) {
	kept := map[*selem]bool{}
	var mark func(*selem)
	mark = func(element *selem) {
		kept[element] = true
		for _, kid := range element.kids {
			mark(kid)
		}
	}
	mark(root)
	var walk func(*selem)
	walk = func(parent *selem) {
		var out []*selem
		for _, kid := range parent.kids {
			if kid.role != "TOC" {
				walk(kid)
				out = append(out, kid)
				continue
			}
			out = append(out, splitContents(kid, kept)...)
		}
		parent.kids = out
	}
	walk(root)
}

// splitContents is a TOC without its entries whose target is not kept: those entries' paragraphs,
// and TOCs of the runs of entries between them.
func splitContents(contents *selem, kept map[*selem]bool) []*selem {
	var out []*selem
	var run *selem
	for _, entry := range contents.kids {
		if entry.role != "TOCI" || (entry.ref != nil && kept[entry.ref]) {
			if run == nil {
				run = &selem{role: "TOC"}
				out = append(out, run)
			}
			run.kids = append(run.kids, entry)
			continue
		}
		run = nil
		out = append(out, entry.kids...)
	}
	if len(out) == 1 && out[0].role == "TOC" {
		return []*selem{contents}
	}
	return out
}

// headingTexts are the document's headings, in reading order, by their names as namesHeading
// compares them: with their numbers and without.
func (b *builder) headingTexts() map[string][]string {
	texts := map[string][]string{}
	for _, id := range b.doc.BlockOrder {
		h := b.doc.Nodes[id]
		if h.Type != "heading" {
			continue
		}
		text := b.leafText(id)
		bareText := sectionNumber.ReplaceAllString(text, "")
		if h.Semantics.HeadingParts != nil && h.Semantics.HeadingParts.Title != "" {
			bareText = h.Semantics.HeadingParts.Title
		}
		full, bare := letters(text), letters(bareText)
		for _, form := range slices.Compact([]string{full, bare}) {
			if form != "" {
				texts[form] = append(texts[form], id)
			}
		}
	}
	return texts
}

// sectionNumber opens a contents entry or a heading: its number ("3.6", "A", "IV").
var sectionNumber = regexp.MustCompile(`\A\s*([0-9]+|[A-Z]|[IVXLC]+)(\.[0-9]+)*\.?\s+`)

// namesHeading is the name of the heading a contents entry names, with its number or without; ""
// when the paragraph names none or ends with no page number.
func namesHeading(headings map[string][]string, text string) string {
	name := entryHeading(text)
	if !strings.ContainsFunc(name, unicode.IsLetter) {
		return ""
	}
	if full := letters(name); len(headings[full]) > 0 {
		return full
	}
	if bare := letters(sectionNumber.ReplaceAllString(name, "")); len(headings[bare]) > 0 {
		return bare
	}
	return ""
}

// entryHeading is the heading a contents entry names: its text without the page number; "" when
// it ends with none.
func entryHeading(text string) string {
	text = strings.TrimSpace(text)
	match := pageNumber.FindStringIndex(text)
	if match == nil || match[0] == 0 {
		return ""
	}
	return text[:match[0]]
}

// noteMarkLeaf is the leaf a note's mark takes when the owners give its glyph to the mark's math
// node (a footnote number typeset as $^{*}$, as arXiv styles do): the note's block, whose text the
// mark opens (noteLabels) and where the glyph reads back. The math node is no leaf of its own, so
// the owners left the glyph open, and the alignment did not bind it either: a note comes last in
// block order, and a one-symbol key is searched only a window back from the end of the reading
// (papers 0016, 0073, 0390). "" when node is no note mark or its block is no leaf (a block cut at
// its tables keeps the alignment).
func (b *builder) noteMarkLeaf(node string) string {
	if b.noteMarks == nil {
		b.noteMarks = map[string]string{}
		for _, id := range b.doc.NoteOrder {
			for _, label := range b.doc.Nodes[id].Labels {
				if label.Math != "" {
					b.noteMarks[label.Math] = label.Block
				}
			}
		}
	}
	if _, isLeaf := b.leaves[b.noteMarks[node]]; isLeaf {
		return b.noteMarks[node]
	}
	return ""
}
