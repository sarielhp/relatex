package papersource

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// papers5/1441: {\bf 1 The model} and {\bf References}; nobody could move through the paper by headings.
func TestHeadingsSetByHand(t *testing.T) {
	long := setBlock("paragraph", setText(smallType, "R", strings.Repeat("Text of the paper. ", 10)))
	text := func() map[string]any { return map[string]any{"type": "paragraph", "content": long["content"]} }
	bold := func(words string) map[string]any { return boldLine("left", words) }
	small := func(words string) map[string]any { return setBlock("paragraph", setText(smallType, "R", words)) }
	for name, test := range map[string]struct {
		blocks []map[string]any
		want   []int // the level of each block, 0 for none
	}{
		"numbered sections":    {[]map[string]any{text(), bold("1 The model"), text(), bold("2 No catastrophes"), text(), bold("References"), small("[1] Ann.")}, []int{0, 1, 0, 1, 0, 1, 0}},
		"their parts":          {[]map[string]any{bold("1. Results"), bold("1.1. First"), text(), bold("1.2. Second"), text(), bold("2. Proofs"), text()}, []int{1, 2, 0, 2, 0, 1, 0}},
		"a list of contents":   {[]map[string]any{bold("1 Introduction 1"), small("1.1 Aim 2"), bold("2 The model 3"), bold("3 Proofs 9"), text()}, []int{0, 0, 0, 0, 0}},
		"contents before them": {[]map[string]any{bold("1 Aim 1"), bold("2 Model 3"), text(), bold("1 Aim"), text(), bold("2 Model"), text()}, []int{0, 0, 0, 1, 0, 1, 0}},
		"a list between them":  {[]map[string]any{bold("1 The model"), setBlock("list_item"), bold("2 Discussion"), text()}, []int{1, 0, 1, 0}},
		"a heading between":    {[]map[string]any{bold("1 The model"), text(), setBlock("heading"), text(), bold("2 Discussion"), text()}, []int{0, 0, 0, 0, 0, 0}},
		"one number":           {[]map[string]any{bold("1 The model"), text(), text()}, []int{0, 0, 0}},
		"a gap":                {[]map[string]any{bold("1 The model"), text(), bold("3 Discussion"), text()}, []int{0, 0, 0, 0}},
		"not from one":         {[]map[string]any{bold("3 The model"), text(), bold("4 Discussion"), text()}, []int{0, 0, 0, 0}},
		"in the text's type":   {[]map[string]any{small("1 The model"), text(), small("2 Discussion"), text(), small("References"), text()}, []int{0, 0, 0, 0, 0, 0}},
		"sizes unknown":        {[]map[string]any{setBlock("paragraph", setText(0, "R", "References")), text()}, []int{0, 0}},
		"sentences":            {[]map[string]any{bold("1 This is so."), text(), bold("2 That is so."), text()}, []int{0, 0, 0, 0}},
		"a part in the centre": {[]map[string]any{text(), {"type": "paragraph", "align": "center", "content": small("REFERENCES")["content"]}, text()}, []int{0, 1, 0}},
		"a part at the end":    {[]map[string]any{text(), text(), bold("Appendix")}, []int{0, 0, 0}},
		"a part in a sentence": {[]map[string]any{bold("References to Ann"), text()}, []int{0, 0}},
	} {
		document := handSet(test.blocks...)
		if name == "a part at the end" { // handSet ends with a paragraph of text
			document.MainBlockOrder = document.MainBlockOrder[:len(test.blocks)]
		}
		got := make([]int, len(test.want))
		for _, heading := range headingsByHand(document) {
			got[slices.Index(document.MainBlockOrder, heading.Block)] = heading.Level
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

// A line in a list or a box is none; in a section it stands below that section's heading, but the name of a part does not.
func TestHeadingsSetByHandByTheirPlace(t *testing.T) {
	place := func(kind string) []paperdoc.InferredHeading {
		document := handSet(setBlock("heading", setText(smallType, "B", "4 Cases")), boldLine("left", "1. First case"), lines(strings.Repeat("words of it ", 12)),
			boldLine("left", "2. Second case"), lines(strings.Repeat("words of it ", 12)), boldLine("left", "References"))
		root := document.Nodes[document.Root]
		document.Nodes["part"] = &paperdoc.Node{ID: "part", Type: kind, Children: root.Children}
		root.Children = []string{"part"}
		return headingsByHand(document)
	}
	want := []paperdoc.InferredHeading{{Block: "b1", Level: 2}, {Block: "b3", Level: 2}, {Block: "b5", Level: 1}}
	if got := place("section"); !slices.Equal(got, want) {
		t.Errorf("in a section: %v", got)
	}
	if got := place("list_item"); len(got) != 0 {
		t.Errorf("in a list: %v", got)
	}
}

func TestInferredHeadingsAreRecordedAndDeclared(t *testing.T) {
	document := handSet(boldLine("left", "References"), lines("[1] Ann."))
	(&Source{}).inferHeadings(document)
	if got := document.InferredHeadingLevels(); len(got) != 1 || got["b0"] != 1 {
		t.Errorf("recorded: %v", got)
	}
	again := paperdoc.FromMap(document.Map())
	if got := again.InferredHeadingLevels(); got["b0"] != 1 {
		t.Errorf("read back: %v", got)
	}
}
