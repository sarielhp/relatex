package papersource

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"slices"
	"strconv"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// The nodes of framed code (frames.go). Frames set side by side in the text are one paragraph of the reading; each
// frame takes its own lines of it, and the flow items of those lines go with them.

// part is the frame's own content of the paragraph at block, without the frame's rules.
func (frame frameSpan) part(node *paperdoc.Node, block int) []*paperdoc.Span {
	from, to := 0, len(node.Content)
	if block == frame.open.block {
		from = frame.open.span
		for rules := 2; rules > 0; from++ {
			if node.Content[from].Type == "rule" {
				rules--
			}
		}
	}
	if block == frame.end.block {
		to = frame.end.span
	}
	return node.Content[from:to]
}

// framesIn are the frames that have something in the paragraph at block.
func framesIn(frames []frameSpan, block int) []frameSpan {
	return slices.DeleteFunc(slices.Clone(frames), func(frame frameSpan) bool { return block < frame.open.block || block > frame.end.block })
}

// partLines counts the lines of a part of a paragraph.
func partLines(part []*paperdoc.Span) int {
	lines := 1
	for at, span := range part {
		if span.LineBreak && len(marks(&paperdoc.Node{Type: "paragraph", Content: part[at+1:]})) > 0 {
			lines++
		}
	}
	return lines
}

// framedNodes makes the frames' nodes and takes their rules off the paragraphs. A paragraph the rules were all of is
// dropped.
func (s *Source) framedNodes(document *paperdoc.Document, children []string, frames []frameSpan, removed map[string]bool) []string {
	head := document.Nodes[children[frames[0].open.block]].Provenance
	framed := make([]*paperdoc.Node, len(frames))
	ids := make([]string, len(frames))
	for at, frame := range frames {
		ids[at] = nodeID("frame", children[frame.open.block], at)
		key := head.InspectionKey
		if at > 0 {
			key += "/" + strconv.Itoa(at+1)
		}
		framed[at] = &paperdoc.Node{ID: ids[at], Type: "framed",
			Provenance: paperdoc.Provenance{InspectionKey: key + "/frame", SourceHint: head.SourceHint}}
	}
	for block := frames[0].open.block; block <= frames[len(frames)-1].end.block; block++ {
		node := document.Nodes[children[block]]
		if !s.shareParagraph(document, node, block, frames, framed) {
			removed[node.ID] = true
			delete(document.Nodes, node.ID)
		}
	}
	for at, id := range ids {
		document.Nodes[id] = framed[at]
	}
	return ids
}

// shareParagraph gives each frame its part of the paragraph at block; false when the paragraph holds only rules.
func (s *Source) shareParagraph(document *paperdoc.Document, node *paperdoc.Node, block int, frames []frameSpan, framed []*paperdoc.Node) bool {
	whole, starts := *node, s.lineStarts(node)
	own, used := (*paperdoc.Node)(nil), 0
	for at, frame := range frames {
		if block < frame.open.block || block > frame.end.block {
			continue
		}
		part := slices.Clone(frame.part(&whole, block))
		if len(marks(&paperdoc.Node{Type: "paragraph", Content: part})) == 0 {
			continue
		}
		if own == nil {
			own = node
		} else {
			own = s.splitParagraph(document, own, part, starts[used])
		}
		used += partLines(part)
		own.Content = part
		// Lines inside a frame stand where the frame puts them, not centred on the page's column.
		own.Align = nil
		framed[at].Children = append(framed[at].Children, own.ID)
	}
	return own != nil
}

// nodeID names a node made from another; the first keeps the name frames had before several could share a paragraph.
func nodeID(kind, from string, number int) string {
	name := kind + "\x00" + from
	if number > 0 {
		name += "\x00" + strconv.Itoa(number)
	}
	sum := sha256.Sum256([]byte(name))
	return "n-" + hex.EncodeToString(sum[:])
}

// splitParagraph is a new paragraph after node holding content, whose lines start at the flow item start; the flow
// items from there on, the formulas and the pages go with them.
func (s *Source) splitParagraph(document *paperdoc.Document, node *paperdoc.Node, content []*paperdoc.Span, start reading.SlotKey) *paperdoc.Node {
	key := nodeInspectionKey(node)
	split := *node
	split.ID, split.Provenance.InspectionKey = nodeID("part", node.ID, 0), key+"/2"
	s.moveFlowItems(key, split.Provenance.InspectionKey, start)
	stay, moved := []any{}, []any{}
	for _, run := range flowOf(node) {
		if run[0] == start.Owner && run[2] >= start.Slot {
			from := max(run[1], start.Slot)
			moved = append(moved, []any{run[0], from, run[2]})
			run[2] = from - 1
		}
		if run[1] <= run[2] {
			stay = append(stay, []any{run[0], run[1], run[2]})
		}
	}
	split.Extra, node.Extra = withFlow(node.Extra, split.Provenance.InspectionKey, moved), withFlow(node.Extra, key, stay)
	formulas := map[string]bool{}
	for _, span := range content {
		if span.Node != nil {
			formulas[*span.Node] = true
		}
	}
	other := func(id string) bool { return !formulas[id] }
	split.Children = slices.DeleteFunc(slices.Clone(node.Children), other)
	node.Children = slices.DeleteFunc(slices.Clone(node.Children), func(id string) bool { return formulas[id] })
	document.Nodes[split.ID] = &split
	moveNoteCalls(document, content, node.ID, split.ID)
	for _, order := range []*[]string{&document.BlockOrder, &document.MainBlockOrder} {
		if at := slices.Index(*order, node.ID); at >= 0 {
			*order = slices.Insert(*order, at+1, split.ID)
		}
	}
	return &split
}

// moveNoteCalls tells the notes called in some content that another block holds it now.
func moveNoteCalls(document *paperdoc.Document, content []*paperdoc.Span, from, to string) {
	calls := map[string]bool{}
	for _, span := range content {
		if span.Type == "note_reference" && span.Callsite != nil {
			calls[*span.Callsite] = true
		}
	}
	if len(calls) == 0 {
		return
	}
	for _, id := range document.NoteOrder {
		note := document.Nodes[id]
		for at, call := range note.Callsites {
			if call.Block == from && calls[call.ID] {
				note.Callsites[at].Block = to
			}
		}
	}
}

// moveFlowItems puts the flow items of block key from start on under the block newKey, on the same pages.
func (s *Source) moveFlowItems(key, newKey string, start reading.SlotKey) {
	for _, blocks := range []map[reading.SlotKey]string{s.slotBlocks, s.flowBlocks} {
		for slot, block := range blocks {
			if block == key && slot.Owner == start.Owner && slot.Slot >= start.Slot {
				blocks[slot] = newKey
			}
		}
	}
	if page, known := s.blockPages[key]; known {
		s.blockPages[newKey] = page
	}
	if pages, known := s.pageSets[key]; known {
		s.pageSets[newKey] = pages
	}
}

// withFlow is a node's extra fields with another inspection key and flow in the provenance.
func withFlow(extra map[string]any, key string, flow []any) map[string]any {
	provenance, _ := extra["provenance"].(map[string]any)
	provenance = maps.Clone(provenance)
	provenance["inspection_key"], provenance["flow"] = key, flow
	extra = maps.Clone(extra)
	extra["provenance"] = provenance
	return extra
}
