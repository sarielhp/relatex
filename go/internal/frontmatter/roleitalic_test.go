package frontmatter

import (
	"slices"
	"testing"
)

// \twoauthors of ICASSP's spconf sets two blocks side by side (papers3/0559). The paragraph around them runs the end of the first into the
// second name, which a row prints alone: there the second author's lines begin.
func TestTwoAuthorsSideBySideArePartedByTheirFace(t *testing.T) {
	const upright, italic = 1, 2
	line := func(style int64, words ...string) (items []FlowItem) {
		for at, word := range words {
			space := " "
			if at == 0 {
				space = ""
			}
			items = append(items, FlowItem{Type: "text", Text: word, Space: space, Style: style})
		}
		return items
	}
	owners := map[int64][]FlowItem{
		1: line(italic, "Ann", "Alpha"), 2: line(upright, "First", "Institute"), 3: line(italic, "Bob", "Beta"), 4: line(upright, "Second", "Institute"),
		5: slices.Concat(line(italic, "Ann", "Alpha"), line(upright, "First", "Institute"), line(italic, "Bob", "Beta"), line(upright, "Second", "Institute")),
	}
	owners[5][4].Space = " "
	span := func(owner, first, last int64, text string) roleSpan {
		return roleSpan{owner: owner, first: first, last: last, inst: 1, text: text}
	}
	authors := []roleSpan{
		span(1, 1, 2, "Ann Alpha"), span(2, 1, 2, "First Institute"), span(3, 1, 2, "Bob Beta"), span(4, 1, 2, "Second Institute"),
		span(5, 1, 2, "Ann Alpha"), span(5, 3, 6, "First Institute Bob Beta"), span(5, 7, 8, "Second Institute"),
	}
	sizes := printing{italic: map[int64]bool{italic: true}}
	texts := func(spans []roleSpan) (out []string) {
		for _, one := range spans {
			out = append(out, string('0'+rune(one.inst))+" "+one.text)
		}
		return out
	}
	names, under := sizes.byFace(authors, nil, owners)
	if got := texts(names); !slices.Equal(got, []string{"1 Ann Alpha", "2 Bob Beta"}) {
		t.Errorf("names %q", got)
	}
	if got := texts(under); !slices.Equal(got, []string{"1 First Institute", "2 Second Institute"}) {
		t.Errorf("addresses %q", got)
	}
	// Words in italics that no row prints alone open no entry, and addresses of their own role leave the block as it is.
	if names, under := sizes.byFace(slices.Delete(slices.Clone(authors), 2, 3), nil, owners); len(names) != len(authors)-1 || under != nil {
		t.Errorf("without the second name's row: %q %q", texts(names), texts(under))
	}
	if names, _ := sizes.byFace(authors, []roleSpan{span(6, 1, 1, "Somewhere")}, owners); len(names) != len(authors) {
		t.Errorf("beside addresses: %q", texts(names))
	}
}
