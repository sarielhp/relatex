package typstsource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// TestFramedRendersChildrenInTypstSource verifies framed container rendering through the role registry.
func TestFramedRendersChildrenInTypstSource(t *testing.T) {
	text := "Inside"
	e := &exporter{nodes: map[string]*paperdoc.Node{
		"f": {ID: "f", Type: "framed", Children: []string{"p"}},
		"p": {ID: "p", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{{Type: "text", Text: &text}}},
	}, labelsByTarget: map[string][]string{}, placed: map[string]string{}, consumed: map[string]bool{}}
	if got, want := e.renderNodeOnly("f"), "Inside"; got != want {
		t.Errorf("typstsource framed = %q, want %q", got, want)
	}
}
