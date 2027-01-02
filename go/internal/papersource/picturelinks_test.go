package papersource

import (
	"maps"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// A link in a picture leads to the block of the label whose destination it names, and nowhere when two blocks share the destination.
func TestPrintedLinksNameTheBlockOfALabel(t *testing.T) {
	anchors := labelAnchors([]*reading.LabelRecord{
		{Name: "ch:two", Anchor: "chapter.2"}, {Name: "ch:two:again", Anchor: "chapter.2"}, {Name: "a", Anchor: "section.1"},
		{Name: "b", Anchor: "section.1"}, {Name: "none"}, {Name: "unknown", Anchor: "chapter.3"}})
	document := &paperdoc.Document{Labels: map[string]*paperdoc.Label{"ch:two": {Target: "n-2"}, "ch:two:again": {Target: "n-2"},
		"a": {Target: "n-a"}, "b": {Target: "n-b"}, "none": {Target: "n-0"}}}
	got := (&Source{}).printedLinks(document, anchors).Labels
	if want := map[string]string{"chapter.2": "n-2"}; !maps.Equal(got, want) {
		t.Errorf("printed links = %v, want %v", got, want)
	}
}
