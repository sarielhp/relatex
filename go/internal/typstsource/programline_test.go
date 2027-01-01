package typstsource

import (
	"strings"
	"testing"
)

// The lines of an algorithm stand where LaTeX set them (case 20261225-algorithm-lines-indented): the number in a box as
// wide as its column, a line's words at the indentation of their block and what does not fit in the line under them.
func TestAlgorithmLinesStandAtTheirPlaces(t *testing.T) {
	line := func(id string, place map[string]any, spans ...any) map[string]any {
		return map[string]any{"id": id, "type": "paragraph", "content": spans, "program_lines": []any{place}}
	}
	numbered := func(indent, number int64) map[string]any {
		return map[string]any{"indent_sp": indent * 65536, "number_sp": number * 65536, "number_length": int64(2)}
	}
	float := map[string]any{"id": "f", "type": "figure_float", "children": []any{"cap", "l1", "l2", "l3"}}
	caption := map[string]any{"id": "cap", "type": "float_caption", "children": []any{"capp"},
		"semantics": map[string]any{"printed_head": "Algorithm 5", "kind": "caption"}}
	capp := map[string]any{"id": "capp", "type": "paragraph", "content": []any{boldText("Algorithm 5"), text(" AL")}}
	bare := line("b", map[string]any{"indent_sp": int64(20 * 65536)}, text(" "), text(" stop"))
	out, _ := renderTest(t, testDocument([]map[string]any{float, bare}, []map[string]any{
		caption, capp,
		line("l1", numbered(15, 3), text(" 1:"), text(" "), boldText("while"), text(" more")),
		line("l2", numbered(30, 3), text(" 2: go on")),
		line("l3", map[string]any{"indent_sp": int64(0)}, boldText("Output:"), text(" none"), ruleSpan(16577003, 52429, 0)),
	}, nil))
	const frame = "#context block(above: par.leading, below: par.leading, inset: (left: "
	for _, want := range []string{
		frame + "3pt))[#set par(hanging-indent: 12pt, first-line-indent: 0pt)\n#parbreak()#box(width: 12pt)[1:~]#strong[while] more]\n",
		frame + "3pt))[#set par(hanging-indent: 27pt, first-line-indent: 0pt)\n#parbreak()#box(width: 27pt)[2:~]go on]\n",
		frame + "0pt))[#set par(hanging-indent: 0pt, first-line-indent: 0pt)\n#parbreak()#strong[Output:] none]\n#line(length: 100%, stroke: 0.8pt)",
		frame + "20pt))[#set par(hanging-indent: 0pt, first-line-indent: 0pt)\n#parbreak()stop]",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}
