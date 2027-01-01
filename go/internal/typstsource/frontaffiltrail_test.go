package typstsource

import (
	"strings"
	"testing"
)

func starNode(id, value string) map[string]any {
	return map[string]any{"id": id, "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>` + value + `</mo></math>`}
}

func trailingDocument(lastAffiliation []any) map[string]any {
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab, London"}, "emails": []any{}},
		map[string]any{"name": "Alan Turing", "affiliations": []any{"College, Cambridge"}, "emails": []any{}},
	}}
	authorLine := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), mathSpan("n1"), text(", Alan Turing"), mathSpan("n2"),
	}}
	last := map[string]any{"id": "aff2", "type": "paragraph", "content": lastAffiliation}
	return frontDocument([]map[string]any{paragraphOf("title", "A Study"), authorLine,
		paragraphOf("aff1", "1 Engine Lab, London"), last},
		[]map[string]any{markNode("n1", "1"), markNode("n2", "2"), starNode("m1", "∗")}, authors)
}

// revtex (papers/0133): the \email mark LaTeX prints after the last affiliation ("…, Germany∗")
// prints after that affiliation, as the formula the model set it in.
func TestTrailingAffiliationMarkPrints(t *testing.T) {
	output, _ := renderTest(t, trailingDocument([]any{text("2 College, Cambridge"), mathSpan("m1")}))
	if !strings.Contains(output, `College, Cambridge$""^(ast.op)$`) {
		t.Errorf("want the trailing mark after the affiliation in:\n%s", output)
	}
	if strings.Contains(output, "Engine Lab, London#super[") {
		t.Errorf("an affiliation without a trailing mark gains none:\n%s", output)
	}
}

// A digit-only formula at an affiliation's end ("Cambridge $2$", "$100$") is no trailing mark:
// a run needs at least one mark symbol ("$^{*}$", "$\dagger$" are marks).
func TestDigitOnlyMathIsNoTrailingMark(t *testing.T) {
	digitNode := func(id, value string) map[string]any {
		return map[string]any{"id": id, "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>` + value + `</mn></math>`}
	}
	daggerNode := func(id string) map[string]any {
		return map[string]any{"id": id, "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mo>†</mo></msup></math>`}
	}
	for name, tc := range map[string]struct {
		node map[string]any
		want string // the trailing source after "Cambridge", "" when no mark prints
	}{
		"$2$":       {digitNode("dm", "2"), ""},
		"$100$":     {digitNode("dm", "100"), ""},
		"$^{*}$":    {starNode("dm", "∗"), `$""^(ast.op)$`},
		`$\dagger$`: {daggerNode("dm"), "$\"\"^(dagger)$"},
	} {
		document := trailingDocument([]any{text("2 College, Cambridge"), mathSpan("dm")})
		document["nodes"].(map[string]any)["dm"] = tc.node
		output, _ := renderTest(t, document)
		if !strings.Contains(output, "College, Cambridge"+tc.want) {
			t.Errorf("%s: want trailing %q in:\n%s", name, tc.want, output)
		}
		if tc.want == "" && strings.Contains(output, "Cambridge#super[") {
			t.Errorf("%s: no trailing mark wanted in:\n%s", name, output)
		}
	}
}

// A text span carrying line_break starts a new line: a mark after the break trails no
// affiliation from the line above, while a mark before the break still trails its line's end.
func TestTrailingAffiliationMarkStopsAtALineBreak(t *testing.T) {
	brk := map[string]any{"type": "text", "text": " ", "line_break": true}
	marked, _ := renderTest(t, trailingDocument([]any{text("2 College, Cambridge"), mathSpan("m1"), brk}))
	if !strings.Contains(marked, `College, Cambridge$""^(ast.op)$`) {
		t.Errorf("a mark before the line break must trail the affiliation:\n%s", marked)
	}
	unmarked, _ := renderTest(t, trailingDocument([]any{text("2 College, Cambridge"), brk, mathSpan("m1")}))
	if strings.Contains(unmarked, "Cambridge#super[") {
		t.Errorf("a mark after the line break must not trail the line above:\n%s", unmarked)
	}
}

// A mark followed by text on its line is no trailing mark (it labels what follows), and an
// affiliation the line does not end with takes none.
func TestTrailingAffiliationMarkNeedsLineEnd(t *testing.T) {
	cases := map[string][]any{
		"followed by text": {text("2 College, Cambridge"), mathSpan("m1"), text(" now at Oxford")},
		"not an ending":    {text("2 College"), mathSpan("m1"), text(", Cambridge")},
		"a formula":        {text("2 College, Cambridge"), mathSpan("x")},
	}
	for name, content := range cases {
		document := trailingDocument(content)
		document["nodes"].(map[string]any)["x"] = map[string]any{"id": "x", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi><mo>+</mo><mi>y</mi></math>`}
		output, _ := renderTest(t, document)
		if !strings.Contains(output, "Engine Lab, London") || strings.Contains(output, "Cambridge#super[") {
			t.Errorf("%s: no trailing mark wanted in:\n%s", name, output)
		}
	}
}

// papers3/0669: a sign between two words of an affiliation, set as a formula, prints as that formula, where the
// collector's stamp on it (role_mark) made it a raised author's mark: in the affiliation line the writer makes, and in
// the one it prints as recorded where the author's affiliation reads otherwise.
func TestFormulaInsideAnAffiliation(t *testing.T) {
	for affiliation, want := range map[string]string{
		"College | Harvard, Cambridge": "College $|$ Harvard, Cambridge",
		"College, Cambridge":           "2 College $|$ Harvard, Cambridge",
	} {
		document := trailingDocument([]any{text("2 College "), mathSpan("m1"), text(" Harvard, Cambridge")})
		bar := starNode("m1", "|")
		bar["role_mark"] = true
		document["nodes"].(map[string]any)["m1"] = bar
		authors := document["frontmatter"].(map[string]any)["authors"].([]any)
		authors[1].(map[string]any)["affiliations"] = []any{affiliation}
		output, _ := renderTest(t, document)
		if !strings.Contains(output, want) || strings.Contains(output, `^(|)`) {
			t.Errorf("%s: want %q in:\n%s", affiliation, want, output)
		}
	}
}

// A plus on an author line is a mark, as the collector stamps it: it stays raised.
func TestAPlusStaysAnAuthorsMark(t *testing.T) {
	document := trailingDocument([]any{text("2 College, Cambridge")})
	plus := starNode("n2", "+")
	plus["role_mark"] = true
	document["nodes"].(map[string]any)["n2"] = plus
	output, _ := renderTest(t, document)
	if !strings.Contains(output, `Alan Turing$""^(+)$`) {
		t.Errorf("want the plus raised in:\n%s", output)
	}
}
