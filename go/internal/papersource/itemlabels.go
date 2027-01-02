package papersource

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// The labels of list items (decision 214). \item sets its label in boxes of their own, which the collector marks (item_label), and the
// item's first line prints them again before the text. The document records where the label ends in the item's first block, so that no
// writer has to guess it from the words.

// labelFormula stands for a formula in the text of a label.
const labelFormula = '\uFFFC'

// itemBoxes are the boxes TeX set for an item before its line, as far as the flows are read.
type itemBoxes struct {
	marked      []*reading.FlowCandidate
	interrupted bool // the head or the foot of a page came between \item and its line, which ends the collector's marks
	measured    bool // a line of the last box alone came: the box holds the first letters of the text, if another line follows
	found       bool // the line of the item was read
}

// bindItemLabels keeps what TeX set as the label of each list item, by the item's entity: its characters without the spaces, and a sign for
// each formula. An item without a label, or with a box or a picture in it, has none.
func (s *Source) bindItemLabels(input *reading.StreamInput) {
	s.itemLabels = map[int64]string{}
	items := map[int64]*itemBoxes{}
	for _, flow := range input.FlowCandidates {
		entity, ok := flow.Entity.(int64)
		if !ok || flow.Role != "list_item" {
			continue
		}
		item := items[entity]
		if item == nil {
			item = &itemBoxes{interrupted: flow.Group == "paragraph" && !flow.ItemLabel}
			items[entity] = item
		}
		if label := item.read(flow); label != "" {
			s.itemLabels[entity] = label
		}
	}
}

// read takes the item's next flow, and returns the label when the flow is a line that opens with one. A line of the label alone is that of
// an item with a display behind it, or the first letters of the text that a package set to measure them (papers/1174): then the line of the
// item follows.
func (item *itemBoxes) read(flow *reading.FlowCandidate) string {
	switch {
	case item.found:
		return ""
	case flow.ItemLabel || item.interrupted && flow.Group != "paragraph":
		item.marked = append(item.marked, flow)
		return ""
	case flow.Group != "paragraph":
		return ""
	}
	if item.measured {
		item.marked, item.measured = withoutMeasured(item.marked), false
	}
	label := labelOfLine(item.marked, flow.Items)
	alone := labelOnLine(flow.Items, flow.Items)
	if item.interrupted && label == alone && onlyFormulas(item.marked) {
		label = firstFormula(label)
	}
	item.measured = label != "" && label == alone && labelOnLine(item.marked[len(item.marked)-1].Items, flow.Items) == alone
	item.found = label != "" && label != alone
	return label
}

func onlyFormulas(marked []*reading.FlowCandidate) bool {
	return !slices.ContainsFunc(marked, func(box *reading.FlowCandidate) bool { return box.Group != "math" })
}

// firstFormula is the label of an item whose marks a page's end cut off and whose line has formulas alone: the first of them ("∴" before
// "T(c) ∧ K(c)", books/0014), as nothing says which are the label's. A single one is the item's text.
func firstFormula(label string) string {
	if first := string(labelFormula); label != first {
		return label[:min(len(label), len(first))]
	}
	return ""
}

// withoutMeasured leaves out the boxes at the end that hold the first letters of the text: two where they begin with a ligature, "fi" and "fil"
// (papers/0051). The first box is the label's.
func withoutMeasured(marked []*reading.FlowCandidate) []*reading.FlowCandidate {
	letters := boxLetters(marked[len(marked)-1])
	marked = marked[:len(marked)-1]
	for len(marked) > 1 {
		last := marked[len(marked)-1]
		if opening := boxLetters(last); last.Group != "hbox" || opening == "" || !strings.HasPrefix(letters, opening) {
			break
		}
		marked = marked[:len(marked)-1]
	}
	return marked
}

func boxLetters(box *reading.FlowCandidate) string {
	var letters strings.Builder
	for _, item := range box.Items {
		if item.Type != "text" {
			return ""
		}
		letters.WriteString(withoutSpaces(item.Text))
	}
	return letters.String()
}

// labelOfLine is the label that opens the line, the longest of those the marked boxes give: the box of the label's words, with the
// formulas before it that are in the label. A folio set at that time and a box in the item's text are marked too.
func labelOfLine(marked []*reading.FlowCandidate, line []*reading.FlowItem) string {
	longest, boxes := "", []*reading.FlowItem{}
	for index, flow := range marked {
		boxes = append(boxes, flow.Items...)
		if flow.Group != "hbox" && index+1 < len(marked) {
			continue
		}
		if label := labelOnLine(boxes, line); len(label) > len(longest) {
			longest = label
		}
		boxes = nil
	}
	return longest
}

// labelOnLine reads the items that open the line and are those of the label's boxes: the words in their order, and the formulas, which TeX
// sets in boxes of their own. It is "" when the line does not open with the whole label.
func labelOnLine(boxes, line []*reading.FlowItem) string {
	words, formulas := []*reading.FlowItem{}, []any{}
	for _, item := range boxes {
		switch {
		case item.Type == "text":
			words = append(words, item)
		case item.Type == "math" && item.Formula != nil:
			formulas = append(formulas, item.Formula)
		default:
			return ""
		}
	}
	var label strings.Builder
	seen := []any{}
	for _, item := range line {
		switch {
		case item.Type == "math" && slices.Contains(formulas, item.Formula):
			if !slices.Contains(seen, item.Formula) {
				seen = append(seen, item.Formula)
				label.WriteRune(labelFormula)
			}
			continue
		case item.Type == "text" && len(words) > 0 && item.Text == words[0].Text:
			words = words[1:]
			label.WriteString(withoutSpaces(item.Text))
			continue
		}
		break
	}
	// TeX sets the scripts of a formula of the text in boxes of their own too, which are on no line.
	later := func(item *reading.FlowItem) bool {
		return item.Type == "math" && slices.Contains(formulas, item.Formula) && !slices.Contains(seen, item.Formula)
	}
	if len(words) > 0 || slices.ContainsFunc(line, later) {
		return ""
	}
	return label.String()
}

func withoutSpaces(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, text)
}

// recordItemLabels writes the end of each item's label into the document. It comes last: the passes before it cut and join the spans.
func (s *Source) recordItemLabels(document *paperdoc.Document) {
	s.leadHungLabels(document)
	for _, node := range document.Nodes {
		if node.Type != "list_item" || node.Marker != nil || len(node.Children) == 0 {
			continue
		}
		_, context, found := strings.Cut(nodeInspectionKey(node), "/structure:")
		entity, err := strconv.ParseInt(context, 10, 64)
		first := document.Nodes[node.Children[0]]
		if !found || err != nil || first == nil || first.Type != "paragraph" {
			continue
		}
		node.ItemLabel = labelEnd(first.Content, s.itemLabels[entity])
	}
}

// labelEnd is where the label ends that the spans open with, or nil when they open with something else.
func labelEnd(content []*paperdoc.Span, label string) *paperdoc.ItemLabel {
	left := []rune(label)
	for at, span := range content {
		if len(left) == 0 {
			break
		}
		if span.Text == nil || span.Type == "math" {
			if span.Type != "math" || left[0] != labelFormula {
				return nil
			}
			if left = left[1:]; len(left) == 0 {
				return &paperdoc.ItemLabel{Spans: int64(at + 1)}
			}
			continue
		}
		letters := []rune(*span.Text)
		rest, end := withoutOpening(left, letters)
		switch {
		case end < 0:
			return nil
		case len(rest) > 0:
			left = rest
			continue
		case end == len(letters):
			return &paperdoc.ItemLabel{Spans: int64(at + 1)}
		case span.Type != "text":
			return nil
		}
		return &paperdoc.ItemLabel{Spans: int64(at), Characters: int64(end)}
	}
	return nil
}

// withoutOpening is what is left of the label after the letters, spaces aside, and where among the letters the label ends; end is negative
// when the letters are others.
func withoutOpening(label, letters []rune) (rest []rune, end int) {
	for index, letter := range letters {
		if unicode.IsSpace(letter) {
			continue
		}
		if letter != label[0] {
			return label, -1
		}
		if label = label[1:]; len(label) == 0 {
			return nil, index + 1
		}
	}
	return label, len(letters)
}
