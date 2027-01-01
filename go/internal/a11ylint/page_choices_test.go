package a11ylint

import (
	"strings"
	"testing"
)

// TestWriteItemRowAccessibleControls distinguishes suggestions at the same printed location.
func TestWriteItemRowAccessibleControls(t *testing.T) {
	const name = "a&b\".tex"
	file := newFile(name, "Text\n")
	// patchable in patch.go also requires PlaceAfter or PlaceInstead.
	item := Item{Kind: "table", File: name, Line: 1, NoteLine: 1, Place: PlaceAfter, Suggestion: "A < B"}
	var out strings.Builder
	writeItemRow(&out, pageItem{Index: 0, Item: item}, file, nil)
	item.Suggestion = "A & B"
	writeItemRow(&out, pageItem{Index: 4, Item: item}, file, nil)
	page := out.String()
	for _, want := range []string{
		`id="suggestion-1">A &lt; B</pre>`,
		`aria-label="Apply this suggestion for Table at a&amp;b&#34;.tex:1 (item 1)" aria-describedby="suggestion-1"`,
		`id="suggestion-5">A &amp; B</pre>`,
		`aria-label="Apply this suggestion for Table at a&amp;b&#34;.tex:1 (item 5)" aria-describedby="suggestion-5"`,
	} {
		if strings.Count(page, want) != 1 {
			t.Errorf("want exactly one %q in %s", want, page)
		}
	}
	if got := len(pageCheckbox.FindAllString(page, -1)); got != 2 {
		t.Errorf("got %d decision id and sha pairs, want 2", got)
	}
}
