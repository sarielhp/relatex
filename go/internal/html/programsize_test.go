package html

import (
	"strings"
	"testing"
)

// A line that is one formula has the size of the algorithm's words, whatever the size of its number.
func TestAFormulaAloneInAnAlgorithmHasTheSizeOfItsWords(t *testing.T) {
	sized := func(text string, size int64) map[string]any {
		return map[string]any{"type": "text", "text": text, "style": map[string]any{"source": "nfss-font-id", "font_id": int64(1), "font_name": "ptmr8t",
			"encoding": "T1", "family": "ptm", "series": "m", "shape": "n", "generic": "serif", "size_sp": size}}
	}
	line := func() []any {
		return []any{map[string]any{"indent_sp": int64(testEm), "number_sp": int64(0), "number_length": int64(2)}}
	}
	formula := map[string]any{"type": "math", "node": "m"}
	for _, test := range []struct {
		words int64
		want  string
	}{{testEm * 8 / 10, `<span style="font-size:0.800000rem" data-kind="math">`}, {testEm, `<span data-kind="math">`}} {
		first := programParagraph("a", line(), sized("1: return the sum", test.words))
		second := programParagraph("b", line(), sized("2:", testEm/2), formula)
		paper := testPaper(map[string]any{"main_block_order": []any{"a", "b"}, "root": "r"}, map[string]any{
			"r": map[string]any{"id": "r", "type": "document", "children": []any{"a", "b"}}, "a": first, "b": second,
			"m": map[string]any{"id": "m", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi></math>`},
		})
		paper.base = testEm
		if html := paper.RenderNode("b"); !strings.Contains(html, test.want) {
			t.Errorf("%d: no %s in %s", test.words, test.want, html)
		}
	}
}
