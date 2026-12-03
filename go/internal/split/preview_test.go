package split

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// TestAHeadingPreviewEndsBeforeASection: a heading's preview shows at most the two elements after it
// and ends before a section of its own: a part's preview shows its opening paragraph, never its
// chapters (books/0007's introduction copied Parts I and II whole through its links to them).
func TestAHeadingPreviewEndsBeforeASection(t *testing.T) {
	page, err := readPage(bookPage)
	if err != nil {
		t.Fatal(err)
	}
	elements := page.elements()
	shown := func(id string) []string {
		names := []string{}
		for _, node := range previewTargets(elements[id].element, elements[id].parent) {
			name, _ := node.Attr("id")
			names = append(names, name)
		}
		return names
	}
	for id, want := range map[string]string{"h1": "h1 p1", "h2b": "h2b p2 q2", "h3b": "h3b p3", "p2": "p2"} {
		if got := shown(id); strings.Join(got, " ") != want {
			t.Errorf("the preview of #%s shows %v, want %s", id, got, want)
		}
	}
	section := pagetree.Parse(`<section><p>x</p><div><h3>y</h3></div></section>`)
	if !holdsHeading(section) || holdsHeading(pagetree.Parse(`<p>x</p>`)) {
		t.Error("holdsHeading misreads a section or a paragraph")
	}
}
