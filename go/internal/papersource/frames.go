package papersource

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// Framed code. A \framebox or \fbox draws four rules around its box: a horizontal and a vertical rule before the
// material, a vertical and a horizontal rule after it, the two of a pair of one size. Around two or more lines of a
// tabbing the reading left the rules as inline boxes among the lines; here they become a framed node holding the
// paragraphs between them. Frames side by side are a node each, also where one paragraph holds them (framesplit.go).
// A frame around anything else (a word, a picture, prose), or around another frame, stays as it was read.

// frameEnd is the size of the rule pair a frame opens with.
type frameEnd struct {
	across  int64 // the horizontal rule's width
	upright int64 // the vertical rule's height
}

// spanMark is a visible span of a paragraph: the paragraph's place among its siblings and the span's in its content.
type spanMark struct{ block, span int }

// frameSpan is one frame: the first of the two rules it opens with, and of the two it closes with.
type frameSpan struct{ open, end spanMark }

// frameTabbing takes out the rules that a formula beside them draws itself (dropFormulaRules), puts the bars at the sides of displays around
// them (drawSides) and wraps every four-rule frame around
// tabbing lines in a framed node.
func (s *Source) frameTabbing(document *paperdoc.Document) {
	s.dropFormulaRules(document)
	s.drawSides(document)
	if len(s.tabbingLines) == 0 {
		return
	}
	removed := map[string]bool{}
	ids := make([]string, 0, len(document.Nodes))
	for id := range document.Nodes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if node := document.Nodes[id]; node != nil {
			node.Children = s.frameSiblings(document, node.Children, removed)
		}
	}
	if len(removed) == 0 {
		return
	}
	drop := func(id string) bool { return removed[id] }
	document.BlockOrder = slices.DeleteFunc(document.BlockOrder, drop)
	document.MainBlockOrder = slices.DeleteFunc(document.MainBlockOrder, drop)
}

// frameSiblings is a node's children with the paragraphs of each frame as one framed node.
func (s *Source) frameSiblings(document *paperdoc.Document, children []string, removed map[string]bool) []string {
	s.openLateFrames(document, children)
	for first := 0; first < len(children); first++ {
		if _, ok := openingFrame(document.Nodes[children[first]]); !ok {
			continue
		}
		frames := frameChain(document, children, first)
		if len(frames) == 0 || !s.framesTabbing(document, children, frames) {
			continue
		}
		last := frames[len(frames)-1].end.block
		framed := s.framedNodes(document, children, frames, removed)
		children = slices.Concat(children[:first:first], framed, children[last+1:])
		first += len(framed) - 1
	}
	return children
}

// marks are the content positions of the paragraph's spans that are not blank text.
func marks(node *paperdoc.Node) []int {
	at := []int{}
	if node == nil || node.Type != "paragraph" {
		return at
	}
	for i, span := range node.Content {
		if span.Type != "text" || span.LineBreak || (span.Text != nil && strings.TrimSpace(*span.Text) != "") {
			at = append(at, i)
		}
	}
	return at
}

// rulePair reads two spans as a horizontal rule and a vertical one, in either order.
func rulePair(across, upright *paperdoc.Span) (int64, int64, bool) {
	if across.Type != "rule" || upright.Type != "rule" || across.WidthSP == nil || across.HeightSP == nil ||
		upright.WidthSP == nil || upright.HeightSP == nil {
		return 0, 0, false
	}
	if *across.WidthSP < 10*max(*across.HeightSP, 1) || *upright.HeightSP < 10*max(*upright.WidthSP, 1) {
		return 0, 0, false
	}
	return *across.WidthSP, *upright.HeightSP, true
}

func openingFrame(node *paperdoc.Node) (frameEnd, bool) {
	at := marks(node)
	if len(at) < 2 {
		return frameEnd{}, false
	}
	across, upright, ok := rulePair(node.Content[at[0]], node.Content[at[1]])
	return frameEnd{across: across, upright: upright}, ok
}

// frameChain are the frames that stand one after another from the paragraph at first, nothing but blanks between them
// in a paragraph two of them share. None when a frame is not closed before another opens, holds a frame directly
// inside it (a doubled \fbox), or has text beside it.
func frameChain(document *paperdoc.Document, children []string, first int) []frameSpan {
	at := []spanMark{}
	for block := first; block < len(children); block++ {
		node := document.Nodes[children[block]]
		if node == nil || node.Type != "paragraph" {
			break
		}
		for _, span := range marks(node) {
			at = append(at, spanMark{block: block, span: span})
		}
	}
	span := func(i int) *paperdoc.Span { return document.Nodes[children[at[i].block]].Content[at[i].span] }
	frames := []frameSpan{}
	for next := 0; ; {
		end := frameEndAfter(at, span, next)
		if end < 0 {
			return nil
		}
		frames = append(frames, frameSpan{open: at[next], end: at[end]})
		if next = end + 2; next >= len(at) || at[next].block != at[end].block {
			return frames
		}
	}
}

// frameEndAfter is the mark of the first rule pair that closes the frame opening at the mark open, -1 when there is no
// such frame.
func frameEndAfter(at []spanMark, span func(int) *paperdoc.Span, open int) int {
	opens := func(i int) (frameEnd, bool) {
		if i+1 >= len(at) || at[i].block != at[i+1].block {
			return frameEnd{}, false
		}
		across, upright, ok := rulePair(span(i), span(i+1))
		return frameEnd{across: across, upright: upright}, ok
	}
	size, ok := opens(open)
	if _, doubled := opens(open + 2); !ok || doubled {
		return -1
	}
	for i := open + 2; i+1 < len(at); i++ {
		if across, upright, closes := rulePair(span(i+1), span(i)); closes && at[i].block == at[i+1].block && size == (frameEnd{across, upright}) {
			return i
		}
		if inner, another := opens(i); another && (inner == size || at[i].block != at[i-1].block) {
			return -1
		}
	}
	return -1
}

// framesTabbing tells that each frame holds two or more tabbing lines, every line of a shared paragraph in one of them.
func (s *Source) framesTabbing(document *paperdoc.Document, children []string, frames []frameSpan) bool {
	lines := map[int]int{} // the lines of the frames in each paragraph
	for _, frame := range frames {
		held := 0
		for block := frame.open.block; block <= frame.end.block; block++ {
			part := frame.part(document.Nodes[children[block]], block)
			if len(marks(&paperdoc.Node{Type: "paragraph", Content: part})) == 0 {
				continue
			}
			count := partLines(part)
			lines[block] += count
			held += min(count, len(s.lineStarts(document.Nodes[children[block]])))
		}
		if held < 2 {
			return false
		}
	}
	first, last := frames[0].open.block, frames[len(frames)-1].end.block
	for block := first; block <= last; block++ {
		node := document.Nodes[children[block]]
		if shared := len(framesIn(frames, block)) > 1; shared && (lines[block] != len(s.lineStarts(node)) || holdsTable(node)) {
			return false
		}
	}
	return true
}

// lineStarts are the flow items of the paragraph that start a tabbing line, in order.
func (s *Source) lineStarts(node *paperdoc.Node) []reading.SlotKey {
	starts := []reading.SlotKey{}
	for _, run := range flowOf(node) {
		for slot := run[1]; slot <= run[2]; slot++ {
			if start := (reading.SlotKey{Owner: run[0], Slot: slot}); s.tabbingLines[start] {
				starts = append(starts, start)
			}
		}
	}
	return starts
}

// flowOf are the node's flow runs [owner, first slot, last slot] (flowprovenance.go).
func flowOf(node *paperdoc.Node) [][3]int64 {
	provenance, _ := node.Extra["provenance"].(map[string]any)
	rows, _ := provenance["flow"].([]any)
	runs := make([][3]int64, 0, len(rows))
	for _, row := range rows {
		if run, ok := row.([]any); ok && len(run) == 3 {
			owner, a := run[0].(int64)
			first, b := run[1].(int64)
			last, c := run[2].(int64)
			if a && b && c {
				runs = append(runs, [3]int64{owner, first, last})
			}
		}
	}
	return runs
}
