package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func labelFlow(group string, isLabel bool, items ...*reading.FlowItem) *reading.FlowCandidate {
	return &reading.FlowCandidate{Entity: int64(7), Role: "list_item", Group: group, ItemLabel: isLabel, Items: items}
}

func flowLetters(text string) (items []*reading.FlowItem) {
	for _, letter := range text {
		items = append(items, &reading.FlowItem{Type: "text", Text: string(letter)})
	}
	return items
}

// The label of an item is the box \item packs for it (after the formulas in it), as the item's first line prints it.
func TestItemLabelsFromTheBoxesOfItem(t *testing.T) {
	formula := func(id int64) *reading.FlowItem { return &reading.FlowItem{Type: "math", Formula: id} }
	join := func(parts ...[]*reading.FlowItem) (all []*reading.FlowItem) {
		for _, part := range parts {
			all = append(all, part...)
		}
		return all
	}
	one := func(item *reading.FlowItem) []*reading.FlowItem { return []*reading.FlowItem{item} }
	for name, test := range map[string]struct {
		flows []*reading.FlowCandidate
		want  string
	}{
		"words": {[]*reading.FlowCandidate{labelFlow("hbox", true, flowLetters("(a)")...), labelFlow("paragraph", false, flowLetters("(a) Text")...)}, "(a)"},
		"a formula and words": {[]*reading.FlowCandidate{labelFlow("math", true, formula(2)), labelFlow("hbox", true, flowLetters("sum")...),
			labelFlow("paragraph", false, join(one(formula(2)), one(formula(2)), flowLetters("sum of"))...)}, "\uFFFCsum"},
		"a box of the text measured first (papers5/1187)": {[]*reading.FlowCandidate{labelFlow("hbox", true, flowLetters("•")...),
			labelFlow("hbox", true, flowLetters("St")...), labelFlow("paragraph", false, flowLetters("St")...),
			labelFlow("paragraph", false, flowLetters("• Standard")...)}, "•"},
		"a folio set before the label (papers2/1182)": {[]*reading.FlowCandidate{labelFlow("hbox", true, flowLetters("9")...),
			labelFlow("math", true, formula(2)), labelFlow("hbox", true, flowLetters(":")...),
			labelFlow("paragraph", false, join(one(formula(2)), flowLetters(": The"))...)}, "\uFFFC:"},
		"scripts of a formula of the text (papers3/0790)": {[]*reading.FlowCandidate{labelFlow("hbox", true, flowLetters("•")...),
			labelFlow("math", true, formula(3)), labelFlow("paragraph", false, join(flowLetters("• If"), one(formula(4)))...)}, "•"},
		"a formula and the text measured first (papers/1174)": {[]*reading.FlowCandidate{labelFlow("math", true, formula(2)),
			labelFlow("hbox", true, flowLetters("We")...), labelFlow("paragraph", false, flowLetters("We")...),
			labelFlow("paragraph", false, join(one(formula(2)), flowLetters(" We present"))...)}, "\uFFFC"},
		"a ligature of the text measured first (papers/0051)": {[]*reading.FlowCandidate{labelFlow("math", true, formula(2)),
			labelFlow("hbox", true, flowLetters("f")...), labelFlow("hbox", true, flowLetters("fi")...), labelFlow("paragraph", false, flowLetters("fi")...),
			labelFlow("paragraph", false, join(one(formula(2)), flowLetters(" fields"))...)}, "\uFFFC"},
		"a label like the text measured first": {[]*reading.FlowCandidate{labelFlow("hbox", true, flowLetters("a")...),
			labelFlow("hbox", true, flowLetters("an")...), labelFlow("paragraph", false, flowLetters("an")...),
			labelFlow("paragraph", false, flowLetters("a an")...)}, "a"},
		"a label with a display behind it": {[]*reading.FlowCandidate{labelFlow("hbox", true, flowLetters("1.")...),
			labelFlow("paragraph", false, flowLetters("1.")...), labelFlow("paragraph", false, flowLetters("where")...)}, "1."},
		"the head of a page before the line (papers/1174)": {[]*reading.FlowCandidate{labelFlow("paragraph", false, flowLetters("Head")...),
			labelFlow("hbox", false, flowLetters("4.")...), labelFlow("hbox", false, flowLetters("It")...),
			labelFlow("paragraph", false, flowLetters("It")...), labelFlow("paragraph", false, flowLetters("4. Iteration")...)}, "4."},
		"a page's foot before a line of formulas (books/0014)": {[]*reading.FlowCandidate{labelFlow("paragraph", false, flowLetters("1")...),
			labelFlow("math", false, formula(2)), labelFlow("math", false, formula(3)),
			labelFlow("paragraph", false, formula(2), formula(3))}, "\uFFFC"},
		"a page's foot before a formula without a label": {[]*reading.FlowCandidate{labelFlow("paragraph", false, flowLetters("1")...),
			labelFlow("math", false, formula(3)), labelFlow("paragraph", false, formula(3))}, ""},
		"a box in the text of an item": {[]*reading.FlowCandidate{labelFlow("hbox", false, flowLetters("Te")...),
			labelFlow("paragraph", false, flowLetters("Text")...)}, ""},
		"no label": {[]*reading.FlowCandidate{labelFlow("paragraph", false, flowLetters("Text")...)}, ""},
		"a picture": {[]*reading.FlowCandidate{labelFlow("hbox", true, &reading.FlowItem{Type: "image"}),
			labelFlow("paragraph", false, flowLetters("Text")...)}, ""},
	} {
		s := &Source{}
		s.bindItemLabels(&reading.StreamInput{FlowCandidates: test.flows})
		if got := s.itemLabels[7]; got != test.want {
			t.Errorf("%s: label %q, want %q", name, got, test.want)
		}
	}
}

func TestLabelEndInTheSpans(t *testing.T) {
	text := func(value string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: new(value)} }
	math := &paperdoc.Span{Type: "math", Node: new("m")}
	reference := &paperdoc.Span{Type: "reference", Text: new("(P1)")}
	for _, test := range []struct {
		content []*paperdoc.Span
		label   string
		want    *paperdoc.ItemLabel
	}{
		{[]*paperdoc.Span{text("(a) Text")}, "(a)", &paperdoc.ItemLabel{Characters: 3}},
		{[]*paperdoc.Span{text("A long term"), text(" text")}, "Alongterm", &paperdoc.ItemLabel{Spans: 1}},
		{[]*paperdoc.Span{math, text(" sum of")}, "\uFFFCsum", &paperdoc.ItemLabel{Spans: 1, Characters: 4}},
		{[]*paperdoc.Span{text("See "), reference, text(" a")}, "See(P1)", &paperdoc.ItemLabel{Spans: 2}},
		{[]*paperdoc.Span{text("Text")}, "(a)", nil},
		{[]*paperdoc.Span{text("(a")}, "(a)", nil},
		{[]*paperdoc.Span{text("Text")}, "", nil},
	} {
		got := labelEnd(test.content, test.label)
		if (got == nil) != (test.want == nil) || got != nil && *got != *test.want {
			t.Errorf("%q ends at %v, want %v", test.label, got, test.want)
		}
	}
}
