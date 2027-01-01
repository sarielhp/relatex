package papersource

import (
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// Frames drawn over their text. xcolor redefines \fbox: it sets the text first and draws all four rules after it, the top, the left, the right
// and the bottom one, where LaTeX draws the top and the left one before the text. The text is the minipage its last line stands in, for
// \fbox takes lines in no other way that the print tree records; there the first two rules are put before it, and frames.go reads the frame.

// minipagesOf is the innermost minipage each flow owner stands in.
func minipagesOf(candidates []*reading.FlowCandidate, tree []printtree.Entity) map[int64]int64 {
	entities := make(map[int64]printtree.Entity, len(tree))
	for _, entity := range tree {
		entities[entity.ID] = entity
	}
	boxes := map[int64]int64{}
	for _, candidate := range candidates {
		owner, numbered := candidate.Owner.(int64)
		if !numbered {
			continue
		}
		box := candidate.BoxEntity
		for range len(tree) {
			entity, known := entities[box]
			if !known {
				break
			}
			if entity.Type == "minipage" {
				boxes[owner] = box
				break
			}
			box = entity.Parent
		}
	}
	return boxes
}

// openLateFrames puts the first two rules of each frame drawn over its text before the text, where that makes a frame of tabbing lines.
func (s *Source) openLateFrames(document *paperdoc.Document, children []string) {
	for last, id := range children {
		node := document.Nodes[id]
		rules, ok := lateFrame(node)
		if !ok {
			continue
		}
		box := s.minipageOf(node)
		if box == 0 {
			continue
		}
		first := last
		for first > 0 && s.minipageOf(document.Nodes[children[first-1]]) == box {
			first--
		}
		head := document.Nodes[children[first]]
		headBefore, nodeBefore := head.Content, node.Content
		opening := []*paperdoc.Span{node.Content[rules[0]], node.Content[rules[1]]}
		node.Content = slices.Concat(node.Content[:rules[0]], node.Content[rules[2]:])
		head.Content = slices.Concat(opening, head.Content)
		if frames := frameChain(document, children, first); len(frames) != 1 || frames[0].end.block != last || !s.framesTabbing(document, children, frames) {
			head.Content, node.Content = headBefore, nodeBefore
		}
	}
}

// lateFrame are the places of the four rules of one frame that a paragraph ends with, its text before them.
func lateFrame(node *paperdoc.Node) ([]int, bool) {
	at := marks(node)
	if len(at) <= 4 {
		return nil, false
	}
	at = at[len(at)-4:]
	across, upright, opens := rulePair(node.Content[at[0]], node.Content[at[1]])
	below, right, closes := rulePair(node.Content[at[3]], node.Content[at[2]])
	return at, opens && closes && across == below && upright == right
}

// minipageOf is the minipage the paragraph's first tabbing line stands in, 0 for none.
func (s *Source) minipageOf(node *paperdoc.Node) int64 {
	if node == nil || node.Type != "paragraph" {
		return 0
	}
	if lines := s.lineStarts(node); len(lines) > 0 {
		return s.minipages[lines[0].Owner]
	}
	return 0
}
