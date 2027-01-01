package pagetext

import "testing"

// A notice at the foot of a column stands in the middle of the printed paragraph and behind it on the page; the same
// words printed in the paragraph's own column, or told behind another paragraph, are out of order.
func TestNoticeAtTheFootOfAColumn(t *testing.T) {
	const before, notice, after = "a long sentence runs down the first column", "Copyright of some example association", "and up in the second one where it ends well"
	const other = "another paragraph stands below that one there"
	printed := func(noticeY, afterX, afterY float64) []PrintedWord {
		words := printed(before + " " + notice + " " + after + " " + other)
		for at := range words {
			switch {
			case at < 8:
				words[at].X, words[at].Y = float64(at), 100
			case at < 13:
				words[at].X, words[at].Y = float64(at-8), noticeY
			default:
				words[at].X, words[at].Y = afterX+float64(at), afterY
			}
		}
		return words
	}
	told := func(texts ...string) Page {
		var found Page
		for block, text := range texts {
			for _, word := range shown(text).Words {
				word.Block = block
				found.Words = append(found.Words, word)
			}
		}
		return found
	}
	paragraph := before + " " + after
	for name, one := range map[string]struct {
		printed []PrintedWord
		page    Page
		kinds   string
	}{
		"behind its paragraph":  {printed(700, 300, 50), told(paragraph, notice, other), ""},
		"behind another one":    {printed(700, 300, 50), told(paragraph, other, notice), "order"},
		"printed in the column": {printed(110, 0, 120), told(paragraph, notice, other), "order"},
	} {
		if got := kinds(Compare(Print{Words: one.printed}, one.page)); got != one.kinds {
			t.Errorf("%s: kinds %q, want %q", name, got, one.kinds)
		}
	}
}
