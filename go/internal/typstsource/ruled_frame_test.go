package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// The frame a \framebox draws around code sets its lines from the left, without the document's paragraph indent,
// also in a centred figure.
func TestRuledFrameSetsItsLinesFromTheLeft(t *testing.T) {
	doc := paperdoc.FromMap(map[string]any{"nodes": map[string]any{"f": map[string]any{"id": "f", "type": "framed",
		"children": []any{}, "provenance": map[string]any{"inspection_key": "1/frame", "source_hint": "unavailable"}}}})
	e := hosted(core.DocFacts{Document: doc, Nodes: doc.Nodes, Directory: t.TempDir(), Root: testRoot}, &testWriter{})
	got := renderKind(e.ctx, core.Env{}, "f")
	if !strings.HasPrefix(got, "#block(stroke: 0.5pt, inset: 6pt)[\n#set align(left)\n#set par(first-line-indent: 0pt)\n") {
		t.Errorf("renderKind = %q", got)
	}
}
