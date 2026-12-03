package typstsource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The heading-number switch: a heading whose number the collector saw print is numbered by it when its text opens
// with that number, even where the legacy reading refuses it ("A Survey": a letter without a period or a label); an
// observed unnumbered heading has no number, even when its title opens with one ("3 Tools" typed in \section*); a text
// opening with another number, or with a form a numbering cannot say ("1)"), has none.
func TestPrintedHeadNumber(t *testing.T) {
	for _, test := range []struct {
		printed, text, want string
	}{
		{"A", "A Survey of Methods", "A"},
		{"2.1", "2.1 Setting", "2.1"},
		{"IV", "IV. Results", "IV"},
		{"", "3 Tools", ""},
		{"2", "3 Results", ""},
		{"1)", "1) Introduction", ""},
	} {
		match, matched := matchHead(test.text, 0)
		got := ""
		if number := printedHeadNumber(test.printed, match, matched); number != nil {
			got = *number
		}
		if got != test.want {
			t.Errorf("printed %q, text %q: number %q, want %q", test.printed, test.text, got, test.want)
		}
	}
}

// The printed number is the heading's or the section's it opens; a heading without one is read from its text.
func TestPrintedHeadingNumberIsTheHeadingsOrItsSections(t *testing.T) {
	e := &exporter{nodes: map[string]*paperdoc.Node{"s": {Type: "section", Children: []string{"h"},
		Semantics: &paperdoc.Semantics{Kind: new("heading"), PrintedNumber: new("4")}}}, parents: map[string]string{"h": "s"}}
	heading := &paperdoc.Node{ID: "h", Type: "heading"}
	if number, observed := e.printedHeadingNumber(heading); !observed || number != "4" {
		t.Errorf("section's number %q, %v", number, observed)
	}
	heading.Semantics = &paperdoc.Semantics{Kind: new("heading"), PrintedNumber: new("")}
	if number, observed := e.printedHeadingNumber(heading); !observed || number != "" {
		t.Errorf("heading's own observation %q, %v", number, observed)
	}
	orphan := &exporter{nodes: map[string]*paperdoc.Node{}, parents: map[string]string{}}
	if _, observed := orphan.printedHeadingNumber(&paperdoc.Node{ID: "x", Type: "heading"}); observed {
		t.Error("a heading without a printed number is not observed")
	}
}
