// suite: unit
package html

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A thin space has three bytes and ends no line: "$5$\,s$^{-1}$".
func TestThinSpaceStaysWithItsUnit(t *testing.T) {
	text := func(own string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &own} }
	for own, want := range map[string]string{
		"of 100\u2009km\u2009s": `of <span data-join>100` + "\u2009km\u2009s",
		"of\u20035":             "of\u2003<span data-join>5",
	} {
		run := &joinRun{}
		got, joined := run.text([]*paperdoc.Span{text(own), {Type: "math"}}, 0, func(piece string, _ bool) string { return piece })
		if !joined || !utf8.ValidString(got) || strings.TrimSpace(got) != want {
			t.Errorf("%q: %q, want %q", own, got, want)
		}
	}
}

// A word with a thin space inside stays on one line wherever it stands: "3\,049".
func TestANumberWithAThinSpaceIsNotDivided(t *testing.T) {
	const open, closing = "<span data-join>", "</span>"
	for own, want := range map[string]string{
		"of 3\u2009049 and 1\u2009000\u2009000 of them": "<t>of </t>" + open + "<c>3\u2009049</c>" + closing + "<c> and </c>" + open + "<c>1\u2009000\u2009000</c>" + closing + "<c> of them</c>",
		"3\u2009049": open + "<t>3\u2009049</t>" + closing,
		"and  x":     "<t>and </t>" + open + "<c> x</c>" + closing,
		"3 049":      "<t>3 049</t>",
	} {
		if got := joinedHTML(joinSpans(own)); got != want {
			t.Errorf("%q: %q, want %q", own, got, want)
		}
	}
}
