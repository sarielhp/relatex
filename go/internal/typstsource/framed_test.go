package typstsource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// TestFramedRendersChildrenInTypstSource verifies framed container rendering through the role registry.
func TestFramedRendersChildrenInTypstSource(t *testing.T) {
	text := "Inside"
	e := hosted(core.DocFacts{Nodes: map[string]*paperdoc.Node{
		"f": {ID: "f", Type: "framed", Children: []string{"p"}},
		"p": {ID: "p", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{{Type: "text", Text: &text}}},
	}}, seeded(&testWriter{}, core.LabelState{ByTarget: map[string][]string{}, Placed: map[string]string{}}))
	if got, want := renderNodeOnly(e.ctx, core.Env{}, "f"), "Inside"; got != want {
		t.Errorf("typstsource framed = %q, want %q", got, want)
	}
}
