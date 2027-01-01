package html

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestARaisedMarkBehindANameIsSetApart(t *testing.T) {
	t.Parallel()
	super, sub, kind := "super", "sub", `<span data-script="super" data-kind="text">x</span>`
	text := func(words string, script *string) *paperdoc.Span {
		return &paperdoc.Span{Type: "text", Text: &words, Script: script}
	}
	for name, one := range map[string]struct {
		before, mark *paperdoc.Span
		html         string
		apart        bool
	}{
		"behind a name":       {text("Sixia Yu", nil), text("1", &super), kind, true},
		"several marks":       {text("C.H. Oh", nil), text("1, 2,∗", &super), kind, true},
		"a no-break space":    {text("C.H. Oh", nil), text("1,\u00a02", &super), kind, true},
		"behind a short name": {text("Smith Jr.", nil), text("†", &super), kind, true},
		"letters":             {text("Rossi", nil), text("a,b", &super), kind, true},
		"letters, a comma":    {text("Qing Liu", nil), text("a,b,", &super), kind, true},
		"a Roman ordinal":     {text("XVI", nil), text("e", &super), kind, false},
		"an ordinal":          {text("the 19", nil), text("th", &super), kind, false},
		"a trade mark":        {text("Python", nil), text("TM", &super), kind, false},
		"behind a digit":      {text("10", nil), text("5", &super), kind, false},
		"behind a space":      {text("see ", nil), text("5", &super), kind, false},
		"a lowered number":    {text("N", nil), text("2", &sub), kind, false},
		"behind another mark": {text("a", &super), text("2", &super), kind, false},
		"a link":              {text("Yu", nil), text("1", &super), `<a href="#r1">` + kind + `</a>`, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := setApart(one.html, []*paperdoc.Span{one.before, one.mark}, 1)
			want := one.html
			if one.apart {
				want = `<span data-mark-apart data-script="super" data-kind="text">x</span>`
			}
			if got != want {
				t.Errorf("got %s, want %s", got, want)
			}
		})
	}
}
