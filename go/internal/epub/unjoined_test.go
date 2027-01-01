package epub

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// The pieces of a citation link's run are read as the block's spans, also inside a nowrap wrapper.
func TestUnjoinedFlattensCitationRuns(t *testing.T) {
	page := pagetree.Parse(`<p id="p"><span data-kind="text">a</span><span data-join><a data-citation-run>` +
		`<span data-kind="text">b</span><span data-kind="math">c</span></a><span data-kind="text">d</span></span></p>`)
	var block *pagetree.Node
	page.Walk(func(n *pagetree.Node) {
		if n.Name == "p" {
			block = n
		}
	})
	got := []string{}
	for _, span := range unjoined(block.Children) {
		got = append(got, span.TextContent())
	}
	if strings.Join(got, "|") != "a|b|c|d" {
		t.Errorf("unjoined spans = %v", got)
	}
}
