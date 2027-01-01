// suite: unit
package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestALabelThatFillsItsLineIsCentredWithItsSisters(t *testing.T) {
	columns := []reading.Extent{{Left: 0, Right: 240}}
	for _, test := range []struct {
		name          string
		second, third []reading.Extent
		want          bool
	}{
		{"beside centred ones", []reading.Extent{{Left: 2, Right: 238}}, nil, true},
		{"of two lines", []reading.Extent{{Left: 0, Right: 240}, {Left: 0, Right: 90}}, nil, false},
		{"beside a line at the left", []reading.Extent{{Left: 2, Right: 238}}, []reading.Extent{{Left: 0, Right: 90}}, false},
	} {
		centred := reading.Centred
		document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
			"f": {ID: "f", Type: "figure_float", Children: []string{"a", "b", "c", "k"}},
			"a": {ID: "a", Type: "paragraph", Align: &centred}, "b": {ID: "b", Type: "paragraph"}, "c": {ID: "c", Type: "paragraph"},
			"k": {ID: "k", Type: "float_caption", Children: []string{"t"}}, "t": {ID: "t", Type: "paragraph"},
		}}
		lines := map[string][]reading.Extent{"a": {{Left: 60, Right: 180}}, "b": test.second, "c": test.third, "t": {{Left: 0, Right: 239}}}
		centreSisters(document, lines, columns)
		if got := document.Nodes["b"].Align != nil; got != test.want {
			t.Errorf("a label %s: centred %v", test.name, got)
		}
		if document.Nodes["t"].Align != nil {
			t.Error("the caption is centred")
		}
	}
}
