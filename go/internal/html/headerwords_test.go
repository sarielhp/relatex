package html

import (
	"strings"
	"testing"
)

// A table header names its formulas in English words where the document, or what the cell records, is known to be
// English, and hides the formula it names so that it is read once; elsewhere it keeps the linear form (decision 095,
// amendment 6).
func TestHeaderFormulaWords(t *testing.T) {
	hidden := `<span aria-hidden="true"><math`
	for _, test := range []struct {
		name, tag, source, lang string
		words                   bool
	}{
		{"english", "en", "babel", "", true},
		{"british", "en-GB", "detected", "", true},
		{"german", "de", "babel", "", false},
		{"unknown", "en", "default", "", false},
		{"no language", "", "", "", false},
		{"german cell", "en", "babel", "de", false},
		{"english cell", "de", "babel", "en", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			formula := func() map[string]any {
				span := map[string]any{"type": "math", "node": "m"}
				if test.lang != "" {
					span["lang"] = test.lang
				}
				return span
			}
			text := map[string]any{"type": "text", "text": "Heat "}
			if test.lang != "" {
				text["lang"] = test.lang
			}
			for _, content := range [][]any{{formula()}, {text, formula()}} {
				grid := testGrid(2, 2, []any{int64(0)}, nil)
				for _, raw := range grid["cells"].([]any) {
					if cell := raw.(map[string]any); fetchInt(cell, "row") == 0 && fetchInt(cell, "column") == 0 {
						cell["content"] = content
					}
				}
				nodes := map[string]any{"m": map[string]any{"id": "m", "type": "math", "children": []any{},
					"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>𝜆</mi><mn>2</mn></msub></math>`}}
				paper := testPaper(nil, nodes)
				paper.doc.Language = map[string]any{"tag": test.tag, "source": test.source}
				page := paper.richTableSpan(testSpan(tableSpan("t", grid)))
				mixed := len(content) == 2
				plain, words := `>λ_2</span>`, `>lambda sub 2</span>`
				if mixed {
					plain, words = `> λ_2</span>`, `> lambda sub 2</span>`
				}
				if strings.Contains(page, words) != test.words || strings.Contains(page, plain) == test.words {
					t.Errorf("words %v expected in %s", test.words, page)
				}
				// English words in another document say their language, or its voice would read them.
				if strings.Contains(page, `data-header-name lang="en"`) != (test.name == "english cell") {
					t.Errorf("%s: the language of the name in %s", test.name, page)
				}
				if strings.Contains(page, hidden) != (mixed && test.words) {
					t.Errorf("mixed %v: a formula is hidden only beside its words: %s", mixed, page)
				}
			}
		})
	}
}

// A formula beside text without words of its own (a relation with no name) stays exposed beside its linear form: a
// screen reader that moves between cells says the header's text only. The same holds in a language without words here.
func TestHeaderFormulaWithoutWordsKeepsItsMathMLAndAName(t *testing.T) {
	for _, tag := range []string{"en", "de"} {
		page := mixedHeader(tag, `<mi>𝑎</mi><mo>⪯</mo><mi>𝑏</mi>`, "Order ", "")
		if strings.Count(page, "> a⪯b</span></span>") != 1 || strings.Contains(page, `<span aria-hidden="true"><math`) {
			t.Errorf("%s: want the MathML and one name: %s", tag, page)
		}
	}
	stack := `<mfrac linethickness="0pt"><mi>n</mi><mi>k</mi></mfrac>`
	if page := mixedHeader("de", stack, "Zahl ", ""); !strings.Contains(page, "> n¦k</span>") {
		t.Errorf("a stack in a German header: %s", page)
	}
}

// The name repeats the spaces written beside the formula, for a browser drops a space alone in its span, and keeps a letter apart from its words.
func TestHeaderFormulaNameKeepsTheSpacesBesideIt(t *testing.T) {
	for _, test := range [][3]string{
		{"Heat ", "", " lambda"}, {"Heat", "", " lambda"}, {"(", ")", "lambda"}, {"", "2", "lambda "}, {"", " [K]", "lambda "}, {"", "[K]", "lambda"}, {"Heat\u00a0", " [K]", " lambda "},
	} {
		if page := mixedHeader("en", `<mi>𝜆</mi>`, test[0], test[1]); !strings.Contains(page, `white-space:pre">`+test[2]+`</span>`) {
			t.Errorf("%q and %q: want the name %q in %s", test[0], test[1], test[2], page)
		}
	}
}

// mixedHeader is a table whose first header cell holds a formula between texts, each written as a word and its space.
func mixedHeader(tag, formula, before, after string) string {
	grid := testGrid(2, 2, []any{int64(0)}, nil)
	content := []any{}
	for _, text := range []string{strings.TrimRight(before, " \u00a0"), strings.TrimPrefix(before, strings.TrimRight(before, " \u00a0"))} {
		if text != "" {
			content = append(content, map[string]any{"type": "text", "text": text})
		}
	}
	content = append(content, map[string]any{"type": "math", "node": "m"})
	if after != "" {
		content = append(content, map[string]any{"type": "text", "text": after})
	}
	for _, raw := range grid["cells"].([]any) {
		if cell := raw.(map[string]any); fetchInt(cell, "row") == 0 && fetchInt(cell, "column") == 0 {
			cell["content"] = content
		}
	}
	paper := testPaper(nil, map[string]any{"m": map[string]any{"id": "m", "type": "math", "children": []any{},
		"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML">` + formula + `</math>`}})
	paper.doc.Language = map[string]any{"tag": tag, "source": "babel"}
	return paper.richTableSpan(testSpan(tableSpan("t", grid)))
}
