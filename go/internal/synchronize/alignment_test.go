package synchronize

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/sourcetext"
)

func alignOne(text string, chars []string) *placement {
	texts := omap.New[string, *sourcetext.Visible]()
	texts.Set("main.tex", sourcetext.New(text, nil))
	a := newAlignment(texts)
	items := []*item{{key: "w", file: "main.tex", before: 1, after: 1, chars: chars}}
	res, err := a.align(items)
	if err != nil {
		panic(err)
	}
	return res["w"]
}

// One dot of \ldots is not an exact placement: its span covers the whole macro, which the source
// map checks as an exact claim (synchronization.absent). It is a macro-level placement.
func TestOneDotOfEllipsisIsMacroPrecision(t *testing.T) {
	text := "one \\ldots two\n"
	found := alignOne(text, []string{"."})
	if found == nil || found.precision != "macro" {
		t.Fatalf("a dot of \\ldots placed as %+v, want macro precision", found)
	}
	if got := strings.TrimSpace(text[found.start:found.stop]); got != `\ldots` {
		t.Fatalf("macro span %q, want the whole macro", got)
	}
}

// A word that is the whole of its source stays exact.
func TestPlainWordStaysExact(t *testing.T) {
	found := alignOne("one two three\n", []string{"t", "w", "o"})
	if found == nil || found.precision != "exact" {
		t.Fatalf("plain word placed as %+v, want exact", found)
	}
}
