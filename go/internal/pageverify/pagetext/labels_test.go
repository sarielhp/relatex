package pagetext

import (
	"strings"
	"testing"
)

func TestLabelsPrintedBehindTheirText(t *testing.T) {
	word := func(text string, x, y float64) PrintedWord { return PrintedWord{Text: text, Page: 1, X: x, Y: y} }
	for _, one := range []struct {
		name, want string
		words      []PrintedWord
	}{
		{"two items beside each other", "Solve a) first b) second", []PrintedWord{word("Solve", 72, 80), word("first", 102, 100), word("a)", 87, 100), word("second", 336, 100), word("b)", 321, 100)}},
		{"two lines", "c) one two d)", []PrintedWord{word("one", 102, 100), word("two", 101, 112), word("c)", 87, 100), word("d)", 87, 130)}},
		{"items of an item", "a) Find 1) this 2) that", []PrintedWord{word("Find", 102, 100), word("1)", 102, 112), word("this", 115, 112), word("2)", 314, 112), word("that", 330, 112), word("a)", 87, 100)}},
		{"in front", "a) first b) second", []PrintedWord{word("a)", 87, 100), word("first", 102, 100), word("b)", 87, 120), word("second", 102, 120)}},
		{"no label", "first margin", []PrintedWord{word("first", 102, 100), word("margin", 20, 100)}},
	} {
		var got []string
		for _, own := range labelsFirst(one.words) {
			got = append(got, own.Text)
		}
		if strings.Join(got, " ") != one.want {
			t.Errorf("%s: %q", one.name, got)
		}
	}
}
