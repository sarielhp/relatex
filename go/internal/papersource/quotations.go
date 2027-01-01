package papersource

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Quotations (decision 268). LaTeX's quote and quotation print an indented block and say nothing more, so the page showed quoted words like
// the author's own. The collector records where such an environment begins and ends; here the blocks set in between become the children of a
// quote node. A quotation around a heading, a float or a theorem ends at it and goes on behind it.

// quotationRange is the collector's name of the environments of quotations, contentsRange of the lists \tableofcontents and its kin print.
const (
	quotationRange = "quotation"
	contentsRange  = "contents"
)

// quotable are the blocks a quotation may hold.
var quotable = map[string]bool{"paragraph": true, "display_math": true, "ordered_list": true, "unordered_list": true, "description_list": true,
	"theorem": true, "proof": true, "framed": true, "code": true}

// headed are the nodes that begin with words of their own, an item's label or a theorem's head, in the text of their first block. A
// quotation this block begins stays plain: the words in front are not quoted.
var headed = map[string]bool{"list_item": true, "theorem": true, "proof": true}

// printedApart are the nodes whose blocks TeX sets elsewhere than where they are called: a quotation around the call is not theirs.
var printedApart = map[string]bool{"note": true, "figure_float": true, "table_float": true}

// ownersWithin are the environments of a name open while TeX set each paragraph, the outermost first, and while it opened each context (a
// list, an item, a theorem). TeX sets the rows of an aligned display anew when all is measured: they are where the display's context is.
func ownersWithin(records []OwnerStreamRecord, name string) (paragraphs, contexts map[int64][]int64) {
	paragraphs, contexts = map[int64][]int64{}, map[int64][]int64{}
	var open []int64
	displays := map[int64][]int64{}
	before := false // the paragraph before the environment is still to come
	for _, record := range records {
		switch {
		case record.Kind == "range" && record.Name == name:
			before = record.Behind
			open = slices.DeleteFunc(slices.Clone(open), func(id int64) bool { return id == record.Owner })
			if record.Type != "end" {
				open = append(open, record.Owner)
			}
		case before && record.Kind == "flow_candidate" && record.Group == "paragraph":
			before = false
			if len(open) > 1 {
				paragraphs[record.Owner] = open[:len(open)-1]
			}
		case record.Kind == contextRecord && len(open) > 0:
			contexts[record.Owner] = open
		case record.Kind == displayRecord && len(open) > 0:
			displays[record.Owner] = open
		case record.Kind == "flow_candidate" && len(open) > 0:
			paragraphs[record.Owner] = open
		case record.Kind == "flow_candidate" && record.Group != "paragraph" && len(displays[record.Context]) > 0:
			paragraphs[record.Owner] = displays[record.Context]
		}
	}
	return paragraphs, contexts
}

// quotationHints are the quotations each paragraph and each context stands in, and the paragraphs TeX put as a box into another one.
type quotationHints struct {
	paragraphs, contexts map[int64][]int64
	boxed                map[int64][]quotedRun
	items                map[int64][]OwnerFlowItem // of the paragraphs in boxed
}

func readQuotations(records []OwnerStreamRecord) quotationHints {
	paragraphs, contexts := ownersWithin(records, quotationRange)
	hints := quotationHints{paragraphs: paragraphs, contexts: contexts, boxed: quotedRuns(records, paragraphs), items: map[int64][]OwnerFlowItem{}}
	for _, record := range records {
		if record.Kind == "flow_candidate" && len(hints.boxed[record.Owner]) > 0 {
			hints.items[record.Owner] = record.Items
		}
	}
	return hints
}

// quoter puts the blocks of the quotations of a document in quote nodes.
type quoter struct {
	quotationHints
	document *paperdoc.Document
	// plain are the outermost quotations around the abstract: styles set it with the environment (NeurIPS, ICLR).
	plain map[int64]bool
}

// quoteBlocks puts the blocks of each quotation in a quote node.
func (s *Source) quoteBlocks(document *paperdoc.Document) {
	hints := s.ownerHints.quotations
	if len(hints.paragraphs) == 0 {
		return
	}
	s.splitQuoted(document)
	q := &quoter{quotationHints: hints, document: document, plain: map[int64]bool{}}
	if front := document.Frontmatter; front != nil {
		q.leaveAbstract(front.AbstractBlocks)
	}
	q.within(document.Nodes[document.Root], 0)
}

func (q *quoter) leaveAbstract(blocks []string) {
	for _, id := range blocks {
		if node := q.document.Nodes[id]; node != nil {
			if open, _ := q.quotationsOf(node); len(open) > 0 {
				q.plain[open[0]] = true
			}
		}
	}
}

// within does so for the blocks in a node that is already inside so many quotations.
func (q *quoter) within(node *paperdoc.Node, depth int) {
	if node == nil || printedApart[node.Type] || len(node.Children) == 0 || node.Type == "paragraph" || node.Type == "display_math" {
		return
	}
	children := make([]string, 0, len(node.Children))
	for first := 0; first < len(node.Children); {
		last := q.end(node.Children, first, depth)
		if last < first {
			q.within(q.document.Nodes[node.Children[first]], depth)
			children = append(children, node.Children[first])
			first++
			continue
		}
		if first == 0 && headed[node.Type] {
			children = append(children, node.Children[:last+1]...)
		} else {
			quote := q.node(node.Children[first:last+1], depth)
			q.within(quote, depth+1)
			children = append(children, quote.ID)
		}
		first = last + 1
	}
	node.Children = children
}

// end is the last block of the quotation that begins with a block, -1 when none does.
func (q *quoter) end(blocks []string, first, depth int) int {
	last, quotation := -1, int64(0)
	for at := first; at < len(blocks) && quotable[q.document.Nodes[blocks[at]].Type]; at++ {
		open, known := q.quotationsOf(q.document.Nodes[blocks[at]])
		if !known && last >= 0 {
			continue // a block that TeX's records do not tell of, between two of the quotation
		}
		if len(open) <= depth || q.plain[open[0]] || last >= 0 && open[depth] != quotation {
			break
		}
		last, quotation = at, open[depth]
	}
	return last
}

// quotationsOf are the quotations a block stands in, and whether TeX's records tell: a list or a theorem in those open when TeX began it,
// another block in those that all its paragraphs were set in. Of a table the records tell only what its cells hold.
func (q *quoter) quotationsOf(node *paperdoc.Node) ([]int64, bool) {
	if context, ok := structureContext(node); ok {
		return q.contexts[context], true
	}
	if tableAlone(node) {
		return nil, false
	}
	var common []int64
	known := false
	add := func(open []int64) {
		if !known {
			common, known = open, true
			return
		}
		same := 0
		for same < min(len(common), len(open)) && common[same] == open[same] {
			same++
		}
		common = common[:same]
	}
	for _, run := range flowOf(node) {
		add(q.ofRun(run))
	}
	for _, child := range node.Children {
		if inner := q.document.Nodes[child]; inner != nil && !printedApart[inner.Type] {
			if open, ok := q.quotationsOf(inner); ok {
				add(open)
			}
		}
	}
	return common, known
}

// structureContext is the collector's number of the context a list, an item, a theorem or a proof was read from. (The entity in a node's
// provenance is the print tree's, which counts otherwise.)
func structureContext(node *paperdoc.Node) (int64, bool) {
	_, number, found := strings.Cut(nodeInspectionKey(node), "/structure:")
	context, err := strconv.ParseInt(number, 10, 64)
	return context, found && err == nil
}

// ofRun are the quotations of a run of flow items, those of a paragraph put into another one among them.
func (q *quoter) ofRun(run [3]int64) []int64 {
	for _, boxed := range q.boxed[run[0]] {
		if boxed.first <= run[1] && run[2] <= boxed.last {
			return boxed.open
		}
	}
	return q.paragraphs[run[0]]
}

// tableAlone reports whether a paragraph prints a table and no words beside it.
func tableAlone(node *paperdoc.Node) bool {
	tables := 0
	for _, span := range node.Content {
		switch {
		case span.Type == "table" || span.Type == "table_grid" || span.Type == "rich_table":
			tables++
		case !blankSpan(span):
			return false
		}
	}
	return tables > 0
}

func (q *quoter) node(blocks []string, depth int) *paperdoc.Node {
	head := q.document.Nodes[blocks[0]].Provenance
	quote := &paperdoc.Node{ID: nodeID("quote", blocks[0], depth), Type: "quote", Children: slices.Clone(blocks),
		Provenance: paperdoc.Provenance{InspectionKey: head.InspectionKey + "/quote" + strconv.Itoa(depth), SourceHint: head.SourceHint}}
	q.document.Nodes[quote.ID] = quote
	return quote
}
