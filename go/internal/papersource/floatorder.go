package papersource

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// A float TeX shipped at the top of a page lands in reading order wherever the page break fell.
// When that break sits between rows of one display, between a paragraph and a display it
// introduces, or between a display and a continuation paragraph (set without paragraph indent),
// the float cuts that sentence's block chain apart. reorderFloats moves such floats behind the
// end of that chain, keeping several floats in order and leaving floats elsewhere untouched. A float that the author set at its
// place, float.sty's [H], no page break has put there: it stays. One with the text around it (wrapfig) stays unless it cuts a sentence.

const (
	// minParIndentBP is the smallest document \parindent (bp) that reliably separates indented
	// new paragraphs from unindented continuations after a display.
	minParIndentBP = 4.0
	// maxInferredIndentBP bounds a first-line indent inferred from paragraph lines.
	maxInferredIndentBP = 40.0
	// unindentedMaxBP tolerates optical margin protrusion / sidebearing on an unindented line.
	unindentedMaxBP = 3.0
)

type floatOrderer struct {
	doc       *paperdoc.Document
	lines     map[string][]reading.Extent
	columns   []reading.Extent
	parIndent float64
}

// reorderFloats moves floats out of display/sentence chains in every non-float container and
// updates MainBlockOrder and BlockOrder to match the tree.
func reorderFloats(document *paperdoc.Document, lines map[string][]reading.Extent, columns []reading.Extent) {
	if document == nil || len(document.Nodes) == 0 {
		return
	}
	orderer := &floatOrderer{
		doc:       document,
		lines:     lines,
		columns:   columns,
		parIndent: documentParIndent(document, lines, columns),
	}
	ids := make([]string, 0, len(document.Nodes))
	for id := range document.Nodes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	changed := false
	for _, id := range ids {
		node := document.Nodes[id]
		if node == nil || len(node.Children) < 2 || isFloatContainer(node.Type) {
			continue
		}
		if orderer.reorderChildren(node) {
			changed = true
		}
	}
	if changed {
		rebuildBlockOrders(document)
	}
}

func isFloatContainer(kind string) bool {
	return kind == "figure_float" || kind == "table_float" || kind == "float_caption"
}

func isMovableFloat(node *paperdoc.Node) bool {
	return node != nil && (node.Type == "figure_float" || node.Type == "table_float")
}

func (o *floatOrderer) reorderChildren(parent *paperdoc.Node) bool {
	children := parent.Children
	if !slices.ContainsFunc(children, func(id string) bool { return isMovableFloat(o.doc.Nodes[id]) }) {
		return false
	}
	out := make([]string, 0, len(children))
	var deferred []string
	var prev *paperdoc.Node
	changed := false
	for i, id := range children {
		node := o.doc.Nodes[id]
		if isMovableFloat(node) {
			next := o.nextNonFloat(children, i+1)
			if prev != nil && next != nil && !setHere(node) && o.linked(parent, prev, next) && (!textAround(node) || !beginsAnew(prev, next)) {
				deferred = append(deferred, id)
				changed = true
				continue
			}
			out, deferred = flushDeferred(out, deferred)
			out = append(out, id)
			continue
		}
		if len(deferred) > 0 && (prev == nil || !o.linked(parent, prev, node)) {
			out, deferred = flushDeferred(out, deferred)
		}
		out = append(out, id)
		prev = node
	}
	out, _ = flushDeferred(out, deferred)
	if !changed {
		return false
	}
	parent.Children = out
	return true
}

// setHere is whether the author set the float where it stands, between the text above and the text below it.
func setHere(node *paperdoc.Node) bool { return placed(node, "H") && !textAround(node) }

// textAround is whether the text goes on beside the float (wrapfig).
func textAround(node *paperdoc.Node) bool { return placed(node, "W") }

func placed(node *paperdoc.Node, letter string) bool {
	return node.Semantics != nil && node.Semantics.Placement != nil && strings.Contains(*node.Semantics.Placement, letter)
}

// beginsAnew is whether the text behind a display is no part of its sentence, by its first letter: wrapfig sets the text beside a figure without an
// indent, whatever it is.
func beginsAnew(prev, next *paperdoc.Node) bool {
	return prev.Type == "display_math" && next.Type == "paragraph" && !isQEDOnly(next) && !startsContinuationText(next)
}

func flushDeferred(out, deferred []string) ([]string, []string) {
	if len(deferred) == 0 {
		return out, deferred
	}
	return append(out, deferred...), deferred[:0]
}

func (o *floatOrderer) nextNonFloat(children []string, from int) *paperdoc.Node {
	for i := from; i < len(children); i++ {
		node := o.doc.Nodes[children[i]]
		if !isMovableFloat(node) {
			return node
		}
	}
	return nil
}

func (o *floatOrderer) linked(parent, prev, next *paperdoc.Node) bool {
	switch {
	case prev.Type == "display_math" && next.Type == "display_math":
		return sameDisplayEntity(prev, next)
	case prev.Type == "paragraph" && next.Type == "display_math":
		return proseParagraph(prev)
	case prev.Type == "display_math" && next.Type == "paragraph":
		return isQEDOnly(next) || (continuationCandidate(next) && o.continuesAfterDisplay(parent, next))
	default:
		return false
	}
}

func sameDisplayEntity(a, b *paperdoc.Node) bool {
	return a.Semantics != nil && a.Semantics.Entity != nil &&
		b.Semantics != nil && b.Semantics.Entity != nil &&
		*a.Semantics.Entity == *b.Semantics.Entity
}

func proseParagraph(node *paperdoc.Node) bool {
	return node != nil && node.Type == "paragraph" && node.Align == nil &&
		!holdsTable(node) && len(node.ProgramLines) == 0 && hasProse(node)
}

func continuationCandidate(node *paperdoc.Node) bool {
	if !proseParagraph(node) {
		return false
	}
	return node.Semantics == nil || node.Semantics.Runin == nil || !*node.Semantics.Runin
}

func hasProse(node *paperdoc.Node) bool {
	for _, span := range node.Content {
		if span.Type == "math" || span.Type == "reference" {
			return true
		}
		if span.Type == "text" && span.Text != nil && strings.TrimSpace(*span.Text) != "" {
			return true
		}
	}
	return false
}

func isQEDOnly(node *paperdoc.Node) bool {
	if node == nil || node.Type != "paragraph" || len(node.Content) == 0 {
		return false
	}
	seenQED := false
	for _, span := range node.Content {
		if span.Type == "text" && (span.Text == nil || strings.TrimSpace(*span.Text) == "") {
			continue
		}
		if span.Type == "symbol" && span.Name != nil && (*span.Name == "qed" || *span.Name == "qed_open_square") {
			seenQED = true
			continue
		}
		return false
	}
	return seenQED
}

func (o *floatOrderer) continuesAfterDisplay(parent, node *paperdoc.Node) bool {
	if o.parIndent < minParIndentBP {
		return startsContinuationText(node)
	}
	plines := o.lines[node.ID]
	if len(plines) == 0 {
		return startsContinuationText(node)
	}
	indent, ok := o.firstLineIndent(parent, plines)
	if !ok {
		return startsContinuationText(node)
	}
	limit := min(unindentedMaxBP, o.parIndent/2)
	return indent >= -unindentedMaxBP && indent <= limit
}

func (o *floatOrderer) firstLineIndent(parent *paperdoc.Node, plines []reading.Extent) (float64, bool) {
	col0 := reading.Tightest(plines[:1], o.columns)
	if len(plines) >= 2 {
		col1 := reading.Tightest(plines[1:2], o.columns)
		if col0 == col1 {
			return plines[0].Left - plines[1].Left, true
		}
	}
	if col0 == (reading.Extent{}) {
		return 0, false
	}
	baseLeft := col0.Left
	if parent.Type == "list_item" || parent.Type == "blockquote" {
		if left, found := o.containerWrappedLeft(parent, col0); found {
			baseLeft = left
		}
	}
	return plines[0].Left - baseLeft, true
}

func (o *floatOrderer) containerWrappedLeft(parent *paperdoc.Node, col reading.Extent) (float64, bool) {
	found := false
	best := 0.0
	for _, id := range parent.Children {
		plines := o.lines[id]
		if len(plines) < 2 {
			continue
		}
		for _, line := range plines[1:] {
			if reading.Tightest([]reading.Extent{line}, o.columns) != col {
				continue
			}
			if !found || line.Left < best {
				best, found = line.Left, true
			}
		}
	}
	return best, found
}

func startsContinuationText(node *paperdoc.Node) bool {
	for _, span := range node.Content {
		if span.Type == "text" && span.Text != nil {
			trimmed := strings.TrimSpace(*span.Text)
			if trimmed == "" {
				continue
			}
			r, _ := utf8.DecodeRuneInString(trimmed)
			return unicode.IsLower(r) || r == ',' || r == ';' || r == ':' || r == ')'
		}
		return false
	}
	return false
}

func documentParIndent(document *paperdoc.Document, lines map[string][]reading.Extent, columns []reading.Extent) float64 {
	if document.PageGeometry != nil && document.PageGeometry.ParIndentSP != nil {
		return max(0.0, bigPoints(*document.PageGeometry.ParIndentSP))
	}
	var samples []float64
	for id, plines := range lines {
		node := document.Nodes[id]
		if node == nil || node.Type != "paragraph" || len(plines) < 2 {
			continue
		}
		if reading.Tightest(plines[:1], columns) != reading.Tightest(plines[1:2], columns) {
			continue
		}
		diff := plines[0].Left - plines[1].Left
		if diff >= minParIndentBP && diff <= maxInferredIndentBP {
			samples = append(samples, diff)
		}
	}
	if len(samples) < 2 {
		return 0
	}
	slices.Sort(samples)
	return samples[len(samples)/2]
}

// rebuildBlockOrders rewrites MainBlockOrder and BlockOrder in tree DFS order after floats move.
func rebuildBlockOrders(document *paperdoc.Document) {
	if document.Root == "" || document.Nodes[document.Root] == nil {
		return
	}
	if len(document.MainBlockOrder) > 0 {
		mainSet := make(map[string]bool, len(document.MainBlockOrder))
		for _, id := range document.MainBlockOrder {
			mainSet[id] = true
		}
		document.MainBlockOrder = collectOrder(document, document.Root, mainSet)
	}
	if len(document.BlockOrder) == 0 {
		return
	}
	blockSet := make(map[string]bool, len(document.BlockOrder))
	for _, id := range document.BlockOrder {
		blockSet[id] = true
	}
	order := collectOrder(document, document.Root, blockSet)
	for _, noteID := range document.NoteOrder {
		order = append(order, collectOrder(document, noteID, blockSet)...)
	}
	document.BlockOrder = order
}

func collectOrder(document *paperdoc.Document, root string, wanted map[string]bool) []string {
	var out []string
	seen := map[string]bool{}
	var walk func(id string)
	walk = func(id string) {
		if seen[id] {
			return
		}
		seen[id] = true
		if wanted[id] {
			out = append(out, id)
			return
		}
		node := document.Nodes[id]
		if node == nil {
			return
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(root)
	return out
}
