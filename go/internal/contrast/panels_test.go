package contrast

import (
	"maps"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The ground of a box is behind all that its blocks hold, and behind nothing else.
func TestPanelGrounds(t *testing.T) {
	doc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"d":     {Children: []string{"title", "list", "after"}},
		"title": {Panel: &paperdoc.Panel{Number: 1, Fill: "#800000", Title: true}},
		"list":  {Panel: &paperdoc.Panel{Number: 1, Fill: "#ffffe6"}, Children: []string{"item"}},
		"item":  {}, "after": {}, "frame": {Panel: &paperdoc.Panel{Number: 2, Line: "#000000", LinePt: 1}},
	}}
	if got, want := PanelGrounds(doc), map[string]string{"title": "#800000", "list": "#ffffe6", "item": "#ffffe6"}; !maps.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
