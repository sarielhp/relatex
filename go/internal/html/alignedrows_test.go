package html

import (
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestWidthsOfRow(t *testing.T) {
	const right, centre, left = `<mtd columnalign="right"><mi>𝑎</mi></mtd>`, `<mtd columnalign="center"><mo lspace="0.278em" rspace="0.278em">=</mo></mtd>`, `<mtd columnalign="left"><mi>𝑏</mi></mtd>`
	const number = `<mtd intent=":equation-label"><mtext>1</mtext></mtd>`
	for name, test := range map[string]struct {
		formula string
		want    rowWidths
		ok      bool
	}{
		"align":                       {`<mtable><mtr>` + right + left + `</mtr></mtable>`, rowWidths{beside: 800, left: 550, right: 450}, true},
		"eqnarray, a number":          {`<semantics><mrow><mtable><mtr>` + number + right + centre + left + `</mtr></mtable></mrow><annotation>x</annotation></semantics>`, rowWidths{centred: true, beside: 800, left: 550, relation: 800, right: 450, number: 500}, true},
		"an empty relation":           {`<mtable><mtr>` + right + `<mtd columnalign="center"/>` + left + `</mtr></mtable>`, rowWidths{centred: true, beside: 800, left: 550, right: 450}, true},
		"the widest row":              {`<mtable><mtr>` + right + left + `</mtr><mtr><mtd columnalign="right"/><mtd columnalign="left"><mi>𝑎</mi><mi>𝑎</mi></mtd></mtr></mtable>`, rowWidths{beside: 800, left: 550, right: 1100}, true},
		"a formula beyond its column": {`<mtable><mtr><mtd columnalign="right"><mpadded width="0pt"><mi>𝑎</mi><mi>𝑎</mi><mi>𝑎</mi></mpadded></mtd>` + centre + left + `</mtr></mtable>`, rowWidths{centred: true, beside: 800, relation: 800, right: 850}, true},
		"two alignments":              {`<mtable><mtr>` + right + left + right + left + `</mtr></mtable>`, rowWidths{beside: 800, left: 550, right: 450, further: [maxColumns - 2]int{550, 450}, columns: 4}, true},
		"lines, no alignment":         {`<mtable><mtr><mtd><mi>𝑎</mi></mtd></mtr></mtable>`, rowWidths{}, false},
		"more than a table":           {`<mtable><mtr>` + right + left + `</mtr></mtable><mi>𝑎</mi>`, rowWidths{}, false},
		"no table":                    {`<mi>𝑎</mi>`, rowWidths{}, false},
	} {
		got, ok := widthsOfRow(pagetree.Parse(`<math display="block">` + test.formula + `</math>`))
		if ok != test.ok || ok && got != test.want {
			t.Errorf("%s: %v %v, want %v %v", name, got, ok, test.want, test.ok)
		}
	}
}

// A number, one word, may stand before the formula or behind it; other words make the display no row of an equation.
func TestTheNumberOfARow(t *testing.T) {
	formula := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi></math>`
	paper := testPaper(nil, map[string]any{"m": map[string]any{"id": "m", "type": "math", "mathml": formula, "children": []any{}},
		"a": map[string]any{"id": "a", "type": "math", "mathml": strings.Replace(formula, "<mi>x</mi>", "<mtable><mtr><mtd intent=\":equation-label\"><mtext></mtext></mtd></mtr></mtable>", 1), "children": []any{}}})
	node, apart, number, words := "m", "a", "(2.5)", "and also"
	unnumbered, link := &paperdoc.Span{Type: "math", Node: &apart}, &paperdoc.Span{Type: "reference", Text: &number}
	math := &paperdoc.Span{Type: "math", Node: &node}
	text := func(words *string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: words} }
	for name, test := range map[string]struct {
		content            []*paperdoc.Span
		row, before, after bool
	}{
		"alone":                   {[]*paperdoc.Span{math}, true, false, false},
		"number behind":           {[]*paperdoc.Span{math, text(&number)}, true, false, true},
		"number before":           {[]*paperdoc.Span{text(&number), math}, true, true, false},
		"words and a link behind": {[]*paperdoc.Span{math, text(&words), link}, false, false, false},
		"a label of its own row":  {[]*paperdoc.Span{unnumbered, text(&words), link}, true, false, false},
		"words before":            {[]*paperdoc.Span{text(&words), math}, false, false, false},
	} {
		got, before, after := paper.formulaAndNumber(test.content)
		if (got != nil) != test.row || before != test.before || after != test.after {
			t.Errorf("%s: row %v, number before %v, behind %v", name, got != nil, before, after)
		}
	}
}

// The columns of several groups have places where the line holds them; TeX gives the margins and the gaps between the groups equal parts
// of what they leave (papers6/0058).
func TestTheColumnsOfSeveralGroups(t *testing.T) {
	widths := rowWidths{beside: 800, left: 700, right: 7000, further: [maxColumns - 2]int{1400, 2100}, columns: 4}
	em := func(width int) string { return strconv.Itoa(width) }
	if got, want := widths.groups(safe(widths.left)+alignedSlack, nil, em), "--left:1400;--least2:8000;--column2:19666;--least3:1600;--column3:1600;--row:26666"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
	for name, one := range map[string]struct {
		lines []int
		want  string
	}{
		"the gap of a narrow printed line":      {[]int{24400}, "--left:1400;--least2:8000;--column2:10400;--least3:1600;--column3:1600;--row:17400"},
		"a wide print shares the page's line":   {[]int{90000}, "--left:1400;--least2:8000;--column2:19666;--least3:1600;--column3:1600;--row:26666"},
		"wider than a column, in the page's":    {[]int{10000, 24400}, "--left:1400;--least2:8000;--column2:10400;--least3:1600;--column3:1600;--row:17400"},
		"no printed line holds it, so the page": {[]int{10000}, "--left:1400;--least2:8000;--column2:19666;--least3:1600;--column3:1600;--row:26666"},
	} {
		if got := widths.groups(safe(widths.left)+alignedSlack, one.lines, em); got != one.want {
			t.Errorf("%s: %s, want %s", name, got, one.want)
		}
	}
	numbered := widths
	for number, want := range map[int]int{2100: 4400, 2300: (24400 - 11200 - 2300) / 3, numberBeside: 4400} {
		numbered.number = number
		if got, known := numbered.printedGap([]int{24400}); !known || got != want {
			t.Errorf("a number of %d: a gap of %d, want %d", number, got, want)
		}
	}
	widths.adjacent = true
	if got, want := widths.groups(safe(widths.left)+alignedSlack, nil, em), "--left:1400;--least2:7000;--column2:7000;--least3:1400;--column3:1400;--between:0em;--row:15000"; got != want {
		t.Errorf("an alignat: %s, want %s", got, want)
	}
	wide := widths
	wide.right = 40000
	if !widths.groupsFit() || wide.groupsFit() {
		t.Error("groups of 15 em fit the line, groups of 54 em do not")
	}
}

// Consecutive rows of one display share tighter row spacing (first/middle/last), broken by \intertext or another display.
func TestDisplayRowSidesAndSpacing(t *testing.T) {
	order := []any{"a1", "a2", "a3", "inter", "a4", "g1", "g2", "solo"}
	nodes := map[string]any{
		"doc":   map[string]any{"id": "doc", "type": "document", "children": order},
		"inter": map[string]any{"id": "inter", "type": "paragraph", "semantics": map[string]any{"entity": int64(1)}, "content": []any{map[string]any{"type": "text", "text": "and"}}},
	}
	addRow := func(id, class, cells string, entity int64) {
		mathID := "m" + id
		nodes[id] = map[string]any{"id": id, "type": "display_math", "semantics": map[string]any{"entity": entity}, "content": []any{map[string]any{"type": "math", "node": mathID}}}
		nodes[mathID] = map[string]any{"id": mathID, "type": "math", "mathml": `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="` + class + `"><mtr>` + cells + `</mtr></mtable></math>`}
	}
	alignCells, gatherCells := `<mtd columnalign="right"><mi>a</mi></mtd><mtd columnalign="left"><mo>=</mo><mi>b</mi></mtd>`, `<mtd columnalign="center"><mi>a</mi><mo>=</mo><mi>b</mi></mtd>`
	for _, id := range []string{"a1", "a2", "a3", "a4"} {
		addRow(id, "align", alignCells, 1)
	}
	addRow("g1", "gather", gatherCells, 2)
	addRow("g2", "gather", gatherCells, 2)
	addRow("solo", "gather", gatherCells, 3)
	paper := testPaper(map[string]any{"root": "doc", "main_block_order": order}, nodes)
	for id, want := range map[string]string{"a1": `data-display-row="first"`, "a2": `data-display-row="middle"`, "a3": `data-display-row="last"`, "a4": "", "g1": `data-display-row="first"`, "g2": `data-display-row="last"`, "solo": ""} {
		if rendered := paper.RenderNode(id); (want == "" && strings.Contains(rendered, "data-display-row")) || (want != "" && !strings.Contains(rendered, want)) {
			t.Errorf("%s: got %s, want %q", id, rendered, want)
		}
	}
	if got := paper.RenderNode("a4"); !strings.Contains(got, "data-aligned-row") {
		t.Errorf("a4 lost data-aligned-row: %s", got)
	}
	if !strings.Contains(paper.stylesheet(), `[data-display-row="first"], [data-display-row="middle"] { margin-bottom: -.7em; padding-bottom: calc(var(--row-gap, .35em) + .5em); }`) {
		t.Error("stylesheet missing display-row spacing rules")
	}
	normal, single, double := int64(655360), int64(786432), int64(1310720)
	if got := rowGapCSS(&paperdoc.Document{PageGeometry: &paperdoc.PageGeometry{BaselineSkipSP: &single, NormalSizeSP: &normal}}); got != "" {
		t.Errorf("single-spaced got %q, want empty", got)
	}
	if got := rowGapCSS(&paperdoc.Document{PageGeometry: &paperdoc.PageGeometry{BaselineSkipSP: &double, NormalSizeSP: &normal}}); got != ":root { --row-gap: 0.550em; }\n" {
		t.Errorf("double-spaced got %q", got)
	}
}
