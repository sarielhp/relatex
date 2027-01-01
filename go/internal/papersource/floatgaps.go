package papersource

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// A float TeX put at the top of a column stands between the two blocks the column break fell between. Three places of the text are no place
// for it: between a heading and its text (papers4/0999, Fig. 5), between two entries of the references, whose list it would cut in two (papers/0085, Fig. 3), and between the words that
// introduce a list ("... are:") and the list (papers5/1411, Fig. 4).

// gapFiller moves floats out of such places.
type gapFiller struct {
	document *paperdoc.Document
	parents  map[string]string
	tops     map[string]linePlace
	lines    map[string][]reading.Extent
	// behind are the floats put behind each block, in their order.
	behind map[string][]string
}

// closeGaps moves the floats that stand between two blocks that belong together. tops are the places of the first lines of the blocks,
// lines how far their lines reach.
func closeGaps(document *paperdoc.Document, tops map[string]linePlace, lines map[string][]reading.Extent) {
	filler := &gapFiller{document: document, parents: map[string]string{}, tops: tops, lines: lines, behind: map[string][]string{}}
	order := treeOrder(document)
	for _, id := range order {
		if node := document.Nodes[id]; node != nil {
			for _, child := range node.Children {
				filler.parents[child] = id
			}
		}
	}
	moved := false
	for _, id := range order {
		if isMovableFloat(document.Nodes[id]) && filler.move(id) {
			moved = true
		}
	}
	if moved {
		rebuildBlockOrders(document)
	}
}

// move takes one float out of the place it may not have.
func (g *gapFiller) move(float string) bool {
	parent := g.document.Nodes[g.parents[float]]
	if parent == nil {
		return false
	}
	before, behind := g.neighbours(parent.Children, slices.Index(parent.Children, float))
	if before < 0 || behind == len(parent.Children) {
		return false
	}
	switch first, next := g.document.Nodes[parent.Children[before]], g.document.Nodes[parent.Children[behind]]; {
	case first.Type == "heading":
		return g.leaveHeading(parent, before, behind)
	case isReferenceEntry(first) && isReferenceEntry(next):
		g.leaveReferences(parent, float, before, behind)
	case introduces(first) && isListNode(next) && !printedHere(g.document, float, g.tops):
		if before > 0 && g.document.Nodes[parent.Children[before-1]].Type == "display_math" {
			g.put(float, parent.ID, parent.Children[behind], 1) // the words may go on with the sentence of the display
			return true
		}
		if before > 0 && g.document.Nodes[parent.Children[before-1]].Type == "heading" {
			g.putOver(float, parent.ID, parent.Children[before-1])
			return true
		}
		g.put(float, parent.ID, parent.Children[before], 0)
	default:
		return false
	}
	return true
}

// neighbours are the nearest blocks before and behind a float that are no floats themselves.
func (g *gapFiller) neighbours(children []string, at int) (before, behind int) {
	before, behind = at-1, at+1
	for before >= 0 && isMovableFloat(g.document.Nodes[children[before]]) {
		before--
	}
	for behind < len(children) && isMovableFloat(g.document.Nodes[children[behind]]) {
		behind++
	}
	return before, behind
}

// leaveHeading moves the floats between a heading and its text: one printed after the first line of the text behind the text's first block, one
// printed before the heading before it. One printed there, under the heading and over the text, stays, and one whose place is not known.
func (g *gapFiller) leaveHeading(section *paperdoc.Node, before, behind int) bool {
	heading, text := section.Children[before], g.document.Nodes[section.Children[behind]]
	title, words := g.firstLine(heading), g.firstLine(text.ID)
	var early, late []string
	for _, float := range section.Children[before+1 : behind] {
		own := g.firstLine(float)
		switch {
		case own.page == 0 || title.page == 0 || words.page == 0 || title.before(own) && own.before(words):
		case own.before(title):
			early = append(early, float)
		default:
			late = append(late, float)
		}
	}
	owner, first := text.ID, ""
	if text.Type == "section" && len(text.Children) > 1 {
		first = text.Children[0] // the heading of a subsection, whose text is the next one
	}
	for _, float := range late {
		if first != "" {
			g.put(float, owner, first, 1)
			continue
		}
		g.put(float, section.ID, owner, 1)
	}
	if first != "" && len(late) > 0 {
		g.move(late[0])
	}
	for _, float := range early {
		g.putOver(float, section.ID, heading)
	}
	return len(early)+len(late) > 0
}

// firstLine is where the first line of a block or of its parts is printed, with how far it reaches; page 0 where that is not known.
type firstLine struct {
	linePlace
	reading.Extent
}

func (g *gapFiller) firstLine(id string) firstLine {
	var found firstLine
	for part := range floatParts(g.document, id) {
		if place, printed := g.tops[part]; printed && len(g.lines[part]) > 0 {
			if own := (firstLine{place, g.lines[part][0]}); found.page == 0 || own.before(found) {
				found = own
			}
		}
	}
	return found
}

// before is whether a line is printed before another: on a page before, higher in the same column, or in a column to the left.
func (l firstLine) before(other firstLine) bool {
	switch {
	case l.page != other.page:
		return l.page < other.page
	case l.Left < other.Right && other.Left < l.Right:
		return l.base < other.base
	}
	return l.Left < other.Left
}

// leaveReferences moves a float to the nearer end of the list of references: before its heading, or behind its last entry.
func (g *gapFiller) leaveReferences(parent *paperdoc.Node, float string, before, behind int) {
	children, first, last := parent.Children, before, behind
	inList := func(id string) bool {
		return isReferenceEntry(g.document.Nodes[id]) || isMovableFloat(g.document.Nodes[id])
	}
	for first > 0 && inList(children[first-1]) {
		first--
	}
	for last+1 < len(children) && inList(children[last+1]) {
		last++
	}
	for isMovableFloat(g.document.Nodes[children[first]]) {
		first++ // one that stands before the list already
	}
	for isMovableFloat(g.document.Nodes[children[last]]) {
		last--
	}
	if before-first > last-behind {
		g.put(float, parent.ID, children[last], 1)
		return
	}
	if first > 0 && g.document.Nodes[children[first-1]].Type == "heading" {
		first--
	}
	g.putOver(float, parent.ID, children[first])
}

// putOver moves a float before a block of the owner, before the whole section when the block is its heading.
func (g *gapFiller) putOver(float, owner, target string) {
	if g.document.Nodes[owner].Children[0] == target && g.parents[owner] != "" && g.document.Nodes[target].Type == "heading" {
		owner, target = g.parents[owner], owner
	}
	g.put(float, owner, target, 0)
}

// put moves a float before a block of the owner, or behind it and the floats already put there.
func (g *gapFiller) put(float, owner, target string, behind int) {
	from := g.document.Nodes[g.parents[float]]
	from.Children = slices.DeleteFunc(slices.Clone(from.Children), func(child string) bool { return child == float })
	to := g.document.Nodes[owner]
	at := slices.Index(to.Children, target) + behind
	if behind > 0 {
		for at < len(to.Children) && slices.Contains(g.behind[target], to.Children[at]) {
			at++
		}
		g.behind[target] = append(g.behind[target], float)
	}
	to.Children = slices.Insert(slices.Clone(to.Children), at, float)
	g.parents[float] = owner
}

// isReferenceEntry is whether a block begins in an entry of the references.
func isReferenceEntry(node *paperdoc.Node) bool {
	return node != nil && (node.Type == "paragraph" || node.Type == "display_math") && len(node.Content) > 0 && node.Content[0].BibliographyEntry != nil
}

func isListNode(node *paperdoc.Node) bool {
	return node != nil && closedKinds[node.Type] && node.Type != "theorem"
}

// introduces is whether the last words of a paragraph end in a colon.
func introduces(node *paperdoc.Node) bool {
	if node == nil || node.Type != "paragraph" {
		return false
	}
	for _, span := range slices.Backward(node.Content) {
		if paperdoc.BlankSpan(span) {
			continue
		}
		return span.Type == "text" && span.Text != nil && strings.HasSuffix(strings.TrimSpace(*span.Text), ":")
	}
	return false
}
