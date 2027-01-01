package papersource

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Frames around several blocks of prose: \fbox{\begin{minipage}..} around an algorithm written as a list (books/0004). The two rules a frame
// opens with begin its first paragraph and the two it closes with end its last one, the last item's; or, where xcolor draws the frame after
// its text, all four end the last paragraph or are one by themselves (papers4/1082), and the frame is around the blocks of its minipage. In the
// text the rules were loose bars, or a frame around the last item alone. Paragraphs alone in a float are left to the writers, which set frames
// side by side, and a box of paragraphs that is no minipage, the one a class puts over the title, to the page.

// frameLists puts each such frame's blocks in a framed node.
func (s *Source) frameLists(document *paperdoc.Document) {
	removed := map[string]bool{}
	ids := make([]string, 0, len(document.Nodes))
	for id := range document.Nodes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		node := document.Nodes[id]
		if node == nil || node.Type == "paragraph" || listTypes[node.Type] && node.Type != "list_item" {
			continue
		}
		for last := 0; last < len(node.Children); last++ {
			first, rules, ok := s.listFrame(document, node.Children, last)
			if !ok || !frameable(document, node, first, last, rules) {
				continue
			}
			framed := s.frameBlocks(document, node.Children[first:last+1], rules, removed)
			node.Children = slices.Concat(node.Children[:first:first], []string{framed}, node.Children[last+1:])
			last = first
		}
	}
	drop := func(id string) bool { return removed[id] }
	document.BlockOrder = slices.DeleteFunc(document.BlockOrder, drop)
	document.MainBlockOrder = slices.DeleteFunc(document.MainBlockOrder, drop)
}

var listTypes = map[string]bool{"ordered_list": true, "unordered_list": true, "description_list": true, "list_item": true}

// ruleSpans are the places of a frame's rules in the content of a paragraph.
type ruleSpans struct {
	holder *paperdoc.Node // the node that has the paragraph as its child, nil for the frame itself
	node   *paperdoc.Node
	at     []int
}

// listFrame is the frame that ends with a block, its first block and its rules: one place for all four, or two.
func (s *Source) listFrame(document *paperdoc.Document, children []string, last int) (int, []ruleSpans, bool) {
	holder, end := edgeParagraph(document, children[last], true)
	at := marks(end)
	if len(at) == 0 {
		return 0, nil, false
	}
	if s.frameStarts[end.ID].sided {
		return s.sidedFrame(document, children, last)
	}
	if len(at) < 2 {
		return 0, nil, false
	}
	size, closes := pairAt(end, at[len(at)-1], at[len(at)-2])
	if !closes {
		return 0, nil, false
	}
	// Four rules set behind the text stand there, or the reading put the first two before the last paragraph.
	for _, from := range []int{len(at) - 4, 0} {
		if from < 0 || len(at) < 4 {
			break
		}
		if opening, late := pairAt(end, at[from], at[from+1]); late && opening == size {
			first := s.frameHead(document, children, last)
			return first, []ruleSpans{{holder, end, []int{at[from], at[from+1], at[len(at)-2], at[len(at)-1]}}}, first >= 0
		}
	}
	for block := last; block >= 0; block-- {
		start, head := edgeParagraph(document, children[block], false)
		if head != end && (framedWithin(end, size) || framedWithin(head, size)) {
			continue
		}
		if marked := marks(head); len(marked) > 2 {
			if opening, opens := pairAt(head, marked[0], marked[1]); opens && opening == size {
				return block, []ruleSpans{{start, head, marked[:2]}, {holder, end, at[len(at)-2:]}}, true
			}
		}
	}
	return 0, nil, false
}

// framedWithin reports whether a paragraph has a whole frame of a size around words of its own, \fbox{0} in a sentence.
func framedWithin(node *paperdoc.Node, size frameEnd) bool {
	at, opened := marks(node), false
	for index := 0; index+1 < len(at); index++ {
		opening, opens := pairAt(node, at[index], at[index+1])
		if opens && opening == size {
			opened = true
			index++ // its upright rule closes nothing
			continue
		}
		if closing, closes := pairAt(node, at[index+1], at[index]); closes && closing == size && opened {
			return true
		}
	}
	return false
}

// sidedFrame is a frame of which the document has the rules above and below alone.
func (s *Source) sidedFrame(document *paperdoc.Document, children []string, last int) (int, []ruleSpans, bool) {
	holder, end := edgeParagraph(document, children[last], true)
	first := slices.Index(children[:last+1], s.frameStarts[end.ID].block)
	if first < 0 {
		return 0, nil, false
	}
	start, head := edgeParagraph(document, children[first], false)
	over, under := marks(head), marks(end)
	if len(over) == 0 || !isRule(head.Content[over[0]]) || !isRule(end.Content[under[len(under)-1]]) {
		return 0, nil, false
	}
	return first, []ruleSpans{{start, head, over[:1]}, {holder, end, under[len(under)-1:]}}, true
}

// pairAt is the size of the rules at two places of a paragraph, a horizontal and a vertical one.
func pairAt(node *paperdoc.Node, across, upright int) (frameEnd, bool) {
	width, height, ok := rulePair(node.Content[across], node.Content[upright])
	return frameEnd{width, height}, ok
}

// edgeParagraph is the first or last paragraph of a block, in a list that of its first or last item, and the item.
func edgeParagraph(document *paperdoc.Document, id string, last bool) (*paperdoc.Node, *paperdoc.Node) {
	var holder *paperdoc.Node
	node := document.Nodes[id]
	for node != nil && listTypes[node.Type] && len(node.Children) > 0 {
		edge := node.Children[0]
		if last {
			edge = node.Children[len(node.Children)-1]
		}
		holder, node = node, document.Nodes[edge]
	}
	return holder, node
}

// minipageStart is the first of the blocks up to the last one that stand in its minipage, -1 when it is in none.
func (s *Source) minipageStart(document *paperdoc.Document, children []string, last int) int {
	box := func(block int) int64 {
		_, node := edgeParagraph(document, children[block], false)
		if node == nil || len(flowOf(node)) == 0 {
			return 0
		}
		return s.minipages[flowOf(node)[0][0]]
	}
	first := last
	if _, end := edgeParagraph(document, children[last], true); len(marks(end)) == 4 { // the rules alone, behind the box
		if first--; first < 0 {
			return -1
		}
		if box(first) == 0 && listTypes[document.Nodes[children[first]].Type] {
			return first // a \parbox, which TeX does not record, with a list for its text
		}
	}
	own := box(first)
	if own == 0 {
		return -1
	}
	for first > 0 && (box(first-1) == own || inFrameLine(document, children[first-1], children[last])) {
		first--
	}
	return first
}

// inFrameLine reports whether a block's text begins the line the frame of another one stands in: the first paragraph of the minipage is read
// with that line, and the rules behind the last paragraph are of it.
func inFrameLine(document *paperdoc.Document, block, last string) bool {
	_, head := edgeParagraph(document, block, false)
	_, end := edgeParagraph(document, last, true)
	begins, ends := flowOf(head), flowOf(end)
	if len(begins) == 0 || len(ends) < 2 {
		return false
	}
	rules := ends[len(ends)-1]
	return begins[0][0] == rules[0] && begins[0][2] < rules[1] && ends[0][0] != rules[0]
}

// frameable reports whether blocks of a parent are paragraphs and lists that a frame goes around, none of them a box beside others. Without a
// list they are two or more, no float has them, and all four rules stand behind them; no writer knows a frame without its upright rules.
func frameable(document *paperdoc.Document, parent *paperdoc.Node, first, last int, rules []ruleSpans) bool {
	lists := 0
	for _, id := range parent.Children[first : last+1] {
		node := document.Nodes[id]
		switch {
		case node == nil || node.Panel != nil:
			return false
		case listTypes[node.Type]:
			lists++
		case node.Type != "paragraph" && node.Type != "display_math":
			return false
		}
	}
	late, sided := len(rules) == 1, len(rules[0].at) == 1
	return lists > 0 || sided || late && last > first && !strings.HasSuffix(parent.Type, "_float")
}

// ruleFrame tells a framed node made from the rules of its frame.
func ruleFrame(node *paperdoc.Node) bool {
	return node.Type == "framed" && strings.HasSuffix(node.Provenance.InspectionKey, "/frame")
}

// frameBlocks makes the framed node of blocks and takes the rules off their paragraphs; a paragraph that was nothing but rules goes with them.
func (s *Source) frameBlocks(document *paperdoc.Document, blocks []string, rules []ruleSpans, removed map[string]bool) string {
	head := document.Nodes[blocks[0]].Provenance
	framed := &paperdoc.Node{ID: nodeID("frame", blocks[0], 0), Type: "framed", Children: slices.Clone(blocks),
		Provenance: paperdoc.Provenance{InspectionKey: head.InspectionKey + "/frame", SourceHint: head.SourceHint}}
	for _, rule := range slices.Backward(rules) { // the later rules first: both may be in one paragraph
		content := slices.Clone(rule.node.Content)
		title := 0
		if semantics := rule.node.Semantics; semantics != nil && semantics.TitleSpans != nil {
			title = int(*semantics.TitleSpans)
		}
		for _, at := range slices.Backward(rule.at) {
			content = slices.Delete(content, at, at+1)
			if at < title {
				moveTitle(rule.node, -1)
			}
		}
		// The rules made the paragraph as wide as the frame: its text stands where the frame puts it.
		rule.node.Content, rule.node.Align = content, nil
		holder := rule.holder
		if holder == nil {
			holder = framed
		}
		if len(marks(rule.node)) == 0 && len(holder.Children) > 1 {
			holder.Children = slices.DeleteFunc(slices.Clone(holder.Children), func(id string) bool { return id == rule.node.ID })
			removed[rule.node.ID] = true
			delete(document.Nodes, rule.node.ID)
		}
	}
	document.Nodes[framed.ID] = framed
	return framed.ID
}
