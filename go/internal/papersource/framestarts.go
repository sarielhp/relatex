package papersource

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// Where the frame that ends with a paragraph begins, as the print shows. With all four rules drawn after the text nothing in TeX's records
// tells how much of the text before them stood in a \parbox (papers6/0793). Where LaTeX draws the frame around other paragraphs, the records
// have only the rules above and below them, and the upright ones, which make them a frame, are in the print alone (framedtext.go).

// frameTail is a block that ends with the rules of a frame, or is nothing but them, among the children of a node.
type frameTail struct {
	textFrame
	children []string
	last     int // the last block with text of the frame
	// base is the baseline of that block's last line.
	base float64
}

// frameStart is where a frame begins: its first block, and whether TeX's records lack its upright rules.
type frameStart struct {
	block string
	sided bool
}

// frameTails are the blocks that a frame may end with.
func frameTails(document *paperdoc.Document, places map[string][]linePlace) []frameTail {
	var tails []frameTail
	for _, parent := range document.Nodes {
		if parent == nil || parent.Type == "paragraph" {
			continue
		}
		for last := range parent.Children {
			_, rules := edgeParagraph(document, parent.Children[last], true)
			frame, alone, ok := closingRules(rules)
			block := last
			if alone {
				block--
			}
			if !ok || block < 0 {
				continue
			}
			_, text := edgeParagraph(document, parent.Children[block], true)
			if text == nil || len(places[text.ID]) == 0 {
				continue
			}
			line := places[text.ID][len(places[text.ID])-1]
			frame.text, frame.page = text, line.page
			tails = append(tails, frameTail{textFrame: frame, children: parent.Children, last: block, base: line.base})
		}
	}
	return tails
}

// closingRules is the frame a paragraph ends with, all four rules or only the one below the text (above), and whether they are all it holds.
func closingRules(node *paperdoc.Node) (textFrame, bool, bool) {
	at := marks(node)
	if len(at) == 0 {
		return textFrame{}, false, false
	}
	if len(at) >= 4 {
		four := at[len(at)-4:]
		size, opens := pairAt(node, four[0], four[1])
		if below, closes := pairAt(node, four[3], four[2]); opens && closes && size == below {
			return textFrame{rules: node, width: bigPoints(size.across), height: bigPoints(size.upright)}, len(at) == 4, true
		}
	}
	under := node.Content[at[len(at)-1]]
	if !isRuleAcross(under) || len(at) > 1 && isRule(node.Content[at[len(at)-2]]) {
		return textFrame{}, false, false
	}
	return textFrame{rules: node, above: true, width: bigPoints(*under.WidthSP)}, len(at) == 1, true
}

// start is the first block printed inside the frame.
func (e *frameTail) start(document *paperdoc.Document, reader *lineReader, printed, upright []pdfHorizRule) (frameStart, bool) {
	over, around := e.over(printed, e.base, e.base)
	if e.above {
		over, around = e.sides(printed, upright)
	}
	if !around {
		return frameStart{}, false
	}
	first := -1
	for block := e.last; block >= 0; block-- {
		_, head := edgeParagraph(document, e.children[block], false)
		if head == nil || len(reader.places[head.ID]) == 0 {
			continue // a formula: the block before it tells
		}
		if !e.inside(over, reader.places[head.ID][0], reader.lines[head.ID]) {
			break
		}
		first = block
	}
	if first < 0 {
		return frameStart{}, false
	}
	if e.above {
		first = e.opening(document, first)
	}
	if first < 0 {
		return frameStart{}, false
	}
	return frameStart{e.children[first], e.above}, true
}

func (e *frameTail) inside(over pdfHorizRule, place linePlace, lines []reading.Extent) bool {
	return place.page == e.page && place.base > over.top && place.base < over.top+e.height &&
		len(lines) > 0 && lines[0].Left >= over.left-framePlace && lines[0].Right <= over.right+framePlace
}

// opening is the block with the rule above the text of a frame: the first one with text, or one of nothing but the rule before it. -1 without.
func (e *frameTail) opening(document *paperdoc.Document, first int) int {
	at := marks(e.rules)
	under := e.rules.Content[at[len(at)-1]]
	for block := first; block >= max(first-1, 0); block-- {
		_, head := edgeParagraph(document, e.children[block], false)
		own := marks(head)
		if len(own) > 0 && isRuleAcross(head.Content[own[0]]) && sameSize(head.Content[own[0]], under) && (block == first && len(own) > 1 || len(own) == 1) {
			return block
		}
	}
	return -1
}

// sides finds the frame whose upright rules only the print has: two of one height, one at each end of a rule over the last line. It sets the
// frame's height and returns the upper rule.
func (e *frameTail) sides(printed, upright []pdfHorizRule) (pdfHorizRule, bool) {
	for _, over := range printed {
		if math.Abs(over.right-over.left-e.width) > framePlace || over.top >= e.base {
			continue
		}
		beside := func(edge float64, side func(pdfHorizRule) float64) int {
			return slices.IndexFunc(upright, func(line pdfHorizRule) bool {
				return math.Abs(side(line)-edge) <= framePlace && math.Abs(line.top-over.bottom) <= framePlace && line.bottom > e.base
			})
		}
		left := beside(over.left, func(line pdfHorizRule) float64 { return line.left })
		if right := beside(over.right, func(line pdfHorizRule) float64 { return line.right }); left >= 0 && right >= 0 {
			e.height = upright[left].bottom - upright[left].top
			return over, true
		}
	}
	return pdfHorizRule{}, false
}

// keepFrameStarts notes where the frames begin, by the paragraph with their last rules. The rules of a frame drawn after the text of its one
// paragraph go around the text.
func (s *Source) keepFrameStarts(document *paperdoc.Document, reader *lineReader, tails []frameTail, printed, upright map[int][]pdfHorizRule) {
	s.frameStarts = map[string]frameStart{}
	for _, tail := range tails {
		start, ok := tail.start(document, reader, printed[tail.page], upright[tail.page])
		if !ok {
			continue
		}
		s.frameStarts[tail.rules.ID] = start
		if !start.sided && tail.rules == tail.text && start.block == tail.text.ID {
			surround(tail.text)
		}
	}
}

// surround puts the first two of the four rules behind a paragraph's text before it.
func surround(node *paperdoc.Node) {
	at := marks(node)
	if at = at[len(at)-4:]; at[0] == 0 {
		return
	}
	content := slices.Clone(node.Content[:at[0]])
	node.Content = slices.Concat(node.Content[at[0]:at[1]+1], content, node.Content[at[2]:])
	moveTitle(node, at[1]+1-at[0])
	node.Align = nil
}

// joined keeps the starts of the frames right when the paragraph of the rules is joined to that of the text.
func (s *Source) joined(rules, text string) {
	if start, known := s.frameStarts[rules]; known {
		s.frameStarts[text] = start
	}
	for end, start := range s.frameStarts {
		if start.block == rules {
			s.frameStarts[end] = frameStart{text, start.sided}
		}
	}
}

// frameHead is the place of the first block of the frame that ends with a paragraph, among the blocks up to its last one: as printed, or the
// first one of its minipage. -1 where nothing tells.
func (s *Source) frameHead(document *paperdoc.Document, children []string, last int) int {
	_, end := edgeParagraph(document, children[last], true)
	if at := slices.Index(children[:last+1], s.frameStarts[end.ID].block); at >= 0 {
		return at
	}
	return s.minipageStart(document, children, last)
}
