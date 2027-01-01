package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestAnAddressBreaksWhereItIsWiderThanItsCell(t *testing.T) {
	t.Parallel()
	const pt = 65536
	text, size := "see https://www.uscourts.gov/sites/default/files/rules.pdf", int64(10*pt)
	cell := &paperdoc.Cell{Content: []*paperdoc.Span{{Type: "text", Text: &text, Style: &paperdoc.Style{SizeSP: &size}}}}
	const markup = `<a data-external-link="n-1" href="x">y</a>`
	if got := brokenAddresses(markup, cell, 150*pt); !strings.HasPrefix(got, `<a style="overflow-wrap:anywhere" data-external-link="n-1"`) {
		t.Errorf("an address wider than its cell: %s", got)
	}
	if got := brokenAddresses(markup, cell, 300*pt); got != markup {
		t.Errorf("an address with room: %s", got)
	}
	if got := brokenAddresses("<b>y</b>", cell, 150*pt); got != "<b>y</b>" {
		t.Errorf("no address: %s", got)
	}
}
