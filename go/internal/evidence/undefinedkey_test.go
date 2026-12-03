package evidence

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// A cited key with no bibliography item and no link is undefined (TeX printed «?», papers6/0912); a key
// with an item, or one a citation link names, is not, and keeps its strict target lookup.
func TestUndefinedCitationKey(t *testing.T) {
	c := &citationEvidence{
		byKey: map[string]bibTarget{"carlini2017towards": {entry: 1}},
		links: omap.New[int64, CitationEvent](),
	}
	c.links.Set(3, CitationEvent{Key: "linked"})
	if !c.undefinedKey("liu2016delving") {
		t.Error("a key with no item and no link is not undefined")
	}
	for _, key := range []string{"carlini2017towards", "linked"} {
		if c.undefinedKey(key) {
			t.Errorf("%s read as undefined", key)
		}
	}
}
