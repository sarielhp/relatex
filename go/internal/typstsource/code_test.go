package typstsource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A listing is a raw block of its lines' printed text (decision 120).
func TestCodeIsARawBlock(t *testing.T) {
	line := func(id, value string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{{Type: "text", Text: &value}}}
	}
	e := &exporter{nodes: map[string]*paperdoc.Node{
		"c":  {ID: "c", Type: "code", Children: []string{"l1", "l2"}},
		"l1": line("l1", "struct customer {"),
		"l2": line("l2", "};"),
	}, labelsByTarget: map[string][]string{}, placed: map[string]string{}, consumed: map[string]bool{}}
	if got, want := e.renderNodeOnly("c"), `#raw(block: true, "struct customer {\n};")`; got != want {
		t.Errorf("code = %q, want %q", got, want)
	}
}
