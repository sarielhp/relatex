package papersource

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/notes"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// testAreas are the readers a Source needs, with a page that joins no words.
func testAreas() reading.Areas {
	return reading.Areas{Notes: notes.NewTyped,
		WordInks: func(_ string, colors []mathml.Ink, _ int64) ([]mathml.Ink, bool) { return colors, false }}
}

func TestSourceNeedsTheWordInks(t *testing.T) {
	s, _ := pageCountSource(t)
	if _, err := New(s.Root, s.directory, Options{Areas: reading.Areas{Notes: notes.NewTyped}}, nil); err == nil || !strings.Contains(err.Error(), "WordInks") {
		t.Errorf("a source without the reader: %v", err)
	}
}

func TestWordsOfSeveralColoursAreDeclared(t *testing.T) {
	formula := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>a</mi><mi>b</mi></math>`
	ink := []mathml.Ink{{Path: "/math/mi[1]", Color: "#ff0000"}}
	for _, mixed := range []bool{true, false} {
		diags := testDiagnostics(t, "../../..")
		source := &Source{diagnostics: diags, areas: reading.Areas{WordInks: func(_ string, colors []mathml.Ink, _ int64) ([]mathml.Ink, bool) {
			if mixed {
				return nil, true
			}
			return colors, false
		}}}
		node := &paperdoc.Node{Type: "math", MathML: &formula, MathColors: slices.Clone(ink)}
		source.oneInkPerWord(&paperdoc.Document{Nodes: map[string]*paperdoc.Node{"m": node}})
		if declared := len(diags.Entries()) == 1; declared != mixed || (node.MathColors == nil) != mixed {
			t.Errorf("mixed %v: colours %v, declared %v", mixed, node.MathColors, declared)
		}
	}
}
