package papersource

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// The labels of the package tasks (decision 270). \task sets the box of its text first and hangs the box of its label at its left: in TeX's
// order the label comes after the text, "Find two solutions. a)". The collector records the paragraph of the label as a range; here the
// label is put before the text it is printed before, as \item has it.

// taskLabelRange is the collector's name of the paragraph of such a label.
const taskLabelRange = "task_label"

// hungLabel is the paragraph of a label: its letters as an item's label has them (itemlabels.go), "" for a label with a picture or a frame, and
// how many flow items it is.
type hungLabel struct {
	owner  int64
	text   string
	length int64
}

// readHungLabels are the labels by the item that each belongs to: the first paragraph set in each range. The line around the items is set
// in a range too, that of its last label.
func readHungLabels(records []OwnerStreamRecord) map[int64]hungLabel {
	labels := map[int64]hungLabel{}
	open := false
	for _, record := range records {
		switch {
		case record.Kind == "range" && record.Name == taskLabelRange:
			open = record.Type != "end"
		case open && record.Kind == "flow_candidate" && record.Group == "paragraph":
			open = false
			labels[record.Context] = hungLabel{owner: record.Owner, text: hungText(record.Items), length: int64(len(record.Items))}
		}
	}
	return labels
}

// hungText is the label's text without spaces, a sign for each formula; "" when it holds something else, a picture or a rule.
func hungText(items []OwnerFlowItem) string {
	var text strings.Builder
	formula := int64(0)
	for _, item := range items {
		switch {
		case item.Type == "text":
			text.WriteString(withoutSpaces(item.Text))
		case item.Type == "math" && item.Formula != formula:
			formula = item.Formula
			text.WriteRune(labelFormula)
		case item.Type != "math":
			return ""
		}
	}
	return text.String()
}

// leadHungLabels puts each such label before the text of its item.
func (s *Source) leadHungLabels(document *paperdoc.Document) {
	dropped := map[string]bool{}
	for _, node := range document.Nodes {
		context, found := structureContext(node)
		label, hung := s.ownerHints.hungLabels[context]
		if !found || !hung || node.Type != "list_item" || len(node.Children) == 0 {
			continue
		}
		// The first letters of its text are no label, as they may seem where the label is not read.
		delete(s.itemLabels, context)
		first, last := document.Nodes[node.Children[0]], document.Nodes[node.Children[len(node.Children)-1]]
		start := hungStart(last, label.text)
		switch {
		case start < 0 || start == 0 && first == last:
			continue
		case first.Type == "paragraph":
			s.leadLabel(document, first, last, start, label.length)
		case start > 0:
			continue
		default:
			node.Children = append([]string{last.ID}, node.Children[:len(node.Children)-1]...)
			moveBefore(&document.BlockOrder, last.ID, first.ID)
			moveBefore(&document.MainBlockOrder, last.ID, first.ID)
		}
		s.itemLabels[context] = label.text
		if first.Type == "paragraph" && start == 0 {
			node.Children = node.Children[:len(node.Children)-1]
			dropped[last.ID] = true
		}
	}
	drop := func(id string) bool { return dropped[id] }
	document.BlockOrder = slices.DeleteFunc(document.BlockOrder, drop)
	document.MainBlockOrder = slices.DeleteFunc(document.MainBlockOrder, drop)
	for id := range dropped {
		delete(document.Nodes, id)
	}
}

// hungStart is the first of the spans that the label is at the end of the paragraph, -1 when the paragraph does not end with the label.
func hungStart(node *paperdoc.Node, label string) int {
	if node == nil || node.Type != "paragraph" {
		return -1
	}
	for at := len(node.Content) - 1; at >= 0 && label != ""; at-- {
		span := node.Content[at]
		text := string(labelFormula)
		if span.Type != "math" {
			if span.Text == nil {
				return -1
			}
			text = withoutSpaces(*span.Text)
		}
		rest, found := strings.CutSuffix(label, text)
		if !found {
			return -1
		}
		if label = rest; label == "" {
			return at
		}
	}
	return -1
}

// leadLabel puts the label that ends one paragraph of the item, from the span start on, before the text of the first one; both may be the same.
func (s *Source) leadLabel(document *paperdoc.Document, first, last *paperdoc.Node, start int, length int64) {
	content := last.Content[start:]
	formulas := map[string]bool{}
	for _, span := range content {
		if span.Node != nil {
			formulas[*span.Node] = true
		}
	}
	children := slices.DeleteFunc(slices.Clone(last.Children), func(id string) bool { return !formulas[id] })
	slots := cutFlow(last, length)
	last.Content = trimBlanks(last.Content[:start])
	last.Children = slices.DeleteFunc(slices.Clone(last.Children), func(id string) bool { return formulas[id] })
	first.Content = labelledText(trimBlanks(content), first.Content)
	first.Children = append(children, first.Children...)
	setFlow(first, append(slots, flowOf(first)...))
	if first == last {
		return
	}
	moveNoteCalls(document, content, last.ID, first.ID)
	for _, blocks := range []map[reading.SlotKey]string{s.slotBlocks, s.flowBlocks} {
		for slot, block := range blocks {
			if block == nodeInspectionKey(last) && inFlow(slots, slot) {
				blocks[slot] = nodeInspectionKey(first)
			}
		}
	}
}

// cutFlow takes so many flow items from the end of the paragraph's flow.
func cutFlow(node *paperdoc.Node, length int64) [][3]int64 {
	runs := flowOf(node)
	var cut [][3]int64
	for length > 0 && len(runs) > 0 {
		last := runs[len(runs)-1]
		from := max(last[1], last[2]-length+1)
		cut = append([][3]int64{{last[0], from, last[2]}}, cut...)
		length -= last[2] - from + 1
		runs = runs[:len(runs)-1]
		if from > last[1] {
			runs = append(runs, [3]int64{last[0], last[1], from - 1})
		}
	}
	setFlow(node, runs)
	return cut
}

func setFlow(node *paperdoc.Node, runs [][3]int64) {
	if len(runs) == 0 && len(flowOf(node)) == 0 {
		return
	}
	flow := make([]any, 0, len(runs))
	for _, run := range runs {
		flow = append(flow, []any{run[0], run[1], run[2]})
	}
	node.Extra = withFlow(node.Extra, nodeInspectionKey(node), flow)
}

func inFlow(runs [][3]int64, slot reading.SlotKey) bool {
	return slices.ContainsFunc(runs, func(run [3]int64) bool { return slot.Owner == run[0] && slot.Slot >= run[1] && slot.Slot <= run[2] })
}

func labelledText(label, text []*paperdoc.Span) []*paperdoc.Span {
	return slices.Concat(label, []*paperdoc.Span{{Type: "text", Text: new(" ")}}, text)
}

// trimBlanks leaves out the blanks at both ends, and the end of the line of the last span.
func trimBlanks(content []*paperdoc.Span) []*paperdoc.Span {
	blank := func(span *paperdoc.Span) bool {
		return span.Type == "text" && span.Text != nil && strings.TrimSpace(*span.Text) == ""
	}
	for len(content) > 0 && blank(content[0]) {
		content = content[1:]
	}
	for len(content) > 0 && blank(content[len(content)-1]) {
		content = content[:len(content)-1]
	}
	if len(content) == 0 || !content[len(content)-1].LineBreak {
		return slices.Clone(content)
	}
	last := *content[len(content)-1]
	last.LineBreak = false
	return append(slices.Clone(content[:len(content)-1]), &last)
}

// moveBefore puts one block of an order before another one.
func moveBefore(order *[]string, id, other string) {
	from, to := slices.Index(*order, id), slices.Index(*order, other)
	if from > to && to >= 0 {
		*order = slices.Insert(slices.Delete(*order, from, from+1), to, id)
	}
}
