package html

import "testing"

// linesPaper has one display for each formula in a row under "s"; "|" ends a formula with the number of its line.
func linesPaper(formulas ...string) *Paper {
	nodes, children := map[string]any{}, []any{}
	for i, formula := range formulas {
		id := "d" + itoa(i)
		children = append(children, id)
		nodes[id] = map[string]any{"type": "display_math", "content": []any{map[string]any{"type": "math", "node": "f" + itoa(i)}}}
		nodes["f"+itoa(i)] = map[string]any{"type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mtable><mtr>` + formula + `</mtr></mtable></math>`}
	}
	nodes["s"] = map[string]any{"type": "section", "children": children}
	return testPaper(map[string]any{}, nodes)
}

func TestLinesOfAnEquation(t *testing.T) {
	const number = `<mtd intent=":equation-label"><mtext>(3)</mtext></mtd>`
	const first, equals = `<mtd><mi>x</mi></mtd>`, `<mtd><mo>=</mo><mi>y</mi></mtd>`
	const left, right = `<mtd columnalign="right"><mtext></mtext></mtd>`, `<mtd columnalign="left"><mi>y</mi></mtd>`
	const leftX, rightEquals = `<mtd columnalign="right"><mi>x</mi></mtd>`, `<mtd columnalign="left"><mo>=</mo><mi>y</mi></mtd>`
	for name, row := range map[string]struct {
		formulas []string
		lines    int
	}{
		"the number on the last line":  {[]string{first, equals, number + equals}, 3},
		"the number on the first line": {[]string{number + first, equals}, 2},
		"two numbers":                  {[]string{number + first, number + equals}, 0},
		"no number":                    {[]string{first, equals}, 0},
		"two formulas":                 {[]string{first, number + first}, 0},
		"a negative term":              {[]string{first, number + `<mtd><mo>−</mo><mi>y</mi></mtd>`}, 0},
		"a conclusion":                 {[]string{first, number + `<mtd><mo>⇒</mo><mi>y</mi></mtd>`}, 0},
		"rows behind the point":        {[]string{left + right, left + rightEquals, number + left + rightEquals}, 3},
		"formulas behind the point":    {[]string{left + right, number + left + right}, 0},
		"a row without a left side":    {[]string{leftX + rightEquals, number + left + right}, 2},
	} {
		lines := linesPaper(row.formulas...).equationLines()
		if len(lines) != row.lines {
			t.Errorf("%s: %v", name, lines)
		}
		for _, line := range lines {
			if line.of != row.lines || line.number != "(3)" {
				t.Errorf("%s: %v", name, line)
			}
		}
	}
}
