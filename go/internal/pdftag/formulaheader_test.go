package pdftag

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
)

// A header cell of formulas alone is a TH with the formula's alternative text as its own /Alt (decision
// 095, amendment 2), as the page's <th> carries it as aria-label.
func TestFormulaHeaderCellHasAlt(t *testing.T) {
	grid := headerFixture(t, "inferred_formulas_over_numbers")
	doc := &document{Nodes: map[string]node{}}
	for _, name := range []string{"n-fixture-0-0", "n-fixture-0-1", "n-fixture-0-2"} {
		doc.Nodes[name] = node{ID: name, Type: "math",
			MathML: `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>x</mi><mn>1</mn></msub></math>`}
	}
	b := newBuilder(doc)
	b.root = filepath.Join("..", "..", "..")
	table := b.table(grid)
	head := table.kids[0].kids
	if len(head) != 3 {
		t.Fatalf("head cells %d, want 3", len(head))
	}
	for _, cell := range head {
		if cell.role != "TH" || cell.scope != "/Column" || cell.alt != "x_1" {
			t.Errorf("head cell %s scope %q alt %q, want a TH /Column named x_1", cell.role, cell.scope, cell.alt)
		}
	}
}

// An English header has its formulas' words as their /Alt and its own, as the page names it; a formula beside
// text gets the words and the cell no /Alt, which would replace the text (decision 095, amendment 6).
func TestEnglishHeaderFormulaAlt(t *testing.T) {
	doc := &document{Nodes: map[string]node{
		"m": {ID: "m", Type: "math", MathML: `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>𝜆</mi><mn>2</mn></msub></math>`},
		"u": {ID: "u", Type: "math", MathML: `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi><mo>⪯</mo><mi>y</mi></math>`},
	}}
	doc.Nodes["s"] = node{ID: "s", Type: "math", MathML: `<math xmlns="http://www.w3.org/1998/Math/MathML"><mfrac linethickness="0pt"><mi>n</mi><mi>k</mi></mfrac></math>`}
	formula, order, stack := contentItem{Type: "math", Node: "m"}, contentItem{Type: "math", Node: "u"}, contentItem{Type: "math", Node: "s"}
	for _, test := range []struct {
		tag, source string
		content     []contentItem
		cell        string
		formulas    []string
	}{
		{"en", "babel", []contentItem{formula}, "lambda sub 2", []string{"lambda sub 2"}},
		{"en", "default", []contentItem{formula}, "λ_2", []string{"λ_2"}},
		{"de", "babel", []contentItem{formula}, "λ_2", []string{"λ_2"}},
		{"en", "babel", []contentItem{formula, order}, "λ_2 x⪯y", []string{"λ_2", "x⪯y"}},
		{"en", "babel", []contentItem{{Type: "text", Text: "Heat "}, formula}, "", []string{"lambda sub 2"}},
		{"en", "babel", []contentItem{stack}, "n over k", []string{"n over k"}},
		{"en", "babel", []contentItem{{Type: "text", Text: "Count "}, stack}, "", []string{"n over k"}},
		{"de", "babel", []contentItem{stack}, "n¦k", []string{"n¦k"}},
	} {
		doc.Language.Tag, doc.Language.Source = test.tag, test.source
		b := newBuilder(doc)
		b.root = filepath.Join("..", "..", "..")
		cell := &selem{role: "TH"}
		for _, item := range test.content {
			if item.Type == "math" {
				cell.kids = append(cell.kids, b.formula(item.Node))
			}
		}
		b.nameHeader(cell, test.content)
		if cell.alt != test.cell {
			t.Errorf("%s/%s: cell %q, want %q", test.tag, test.source, cell.alt, test.cell)
		}
		for index, want := range test.formulas {
			if got := cell.kids[index].alt; got != want {
				t.Errorf("%s/%s: formula %q, want %q", test.tag, test.source, got, want)
			}
		}
	}
}

// Formulas in a grid nested in a header (\makecell, \shortstack) are named as the page names them: the header of
// formulas alone by them all, a header with text beside them by none, and each formula by its words.
func TestNestedHeaderFormulaAlt(t *testing.T) {
	doc := &document{Nodes: map[string]node{
		"m": {ID: "m", Type: "math", MathML: `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>𝑐</mi><mi>𝑝</mi></msub></math>`},
		"n": {ID: "n", Type: "math", MathML: `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>𝑥</mi><mn>2</mn></msup></math>`},
		"u": {ID: "u", Type: "math", MathML: `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi><mo>⪯</mo><mi>y</mi></math>`},
	}}
	doc.Language.Tag, doc.Language.Source = "en", "babel"
	formula := func(id string) string { return `{"type":"math","node":"` + id + `"}` }
	text := func(words string) string { return `{"type":"text","text":"` + words + `"}` }
	for _, test := range []struct {
		upper, lower, cell string
		formulas           []string
	}{
		{formula("m"), formula("n"), "c sub p, x superscript 2", []string{"c sub p", "x superscript 2"}},
		{formula("m"), formula("u"), "c_p x⪯y", []string{"c_p", "x⪯y"}},
		{text("Heat"), formula("m"), "", []string{"c sub p"}},
		{text("Heat"), formula("u"), "", []string{"x⪯y"}},
	} {
		var content []contentItem
		if err := json.Unmarshal([]byte(`[{"type":"table_grid","grid":{"rules":[],"cells":[`+
			`{"id":"a","row":0,"column":0,"rowspan":1,"colspan":1,"content":[`+test.upper+`]},`+
			`{"id":"b","row":1,"column":0,"rowspan":1,"colspan":1,"content":[`+test.lower+`]}]}}]`), &content); err != nil {
			t.Fatal(err)
		}
		b := newBuilder(doc)
		b.root = filepath.Join("..", "..", "..")
		cell := b.inline(&selem{role: "TH"}, content)
		b.nameHeader(cell, content)
		if cell.alt != test.cell {
			t.Errorf("cell %q, want %q", cell.alt, test.cell)
		}
		var names []string
		var collect func(*selem)
		collect = func(element *selem) {
			for _, kid := range element.kids {
				if kid.role == "Formula" {
					names = append(names, kid.alt)
				}
				collect(kid)
			}
		}
		collect(cell)
		if !slices.Equal(names, test.formulas) {
			t.Errorf("formulas %q, want %q", names, test.formulas)
		}
	}
}

// A formula that cannot be read keeps its characters as its name, and the report says so.
func TestUnreadHeaderFormulaIsReported(t *testing.T) {
	doc := &document{Nodes: map[string]node{"m": {ID: "m", Type: "math", MathML: "<math><mi>x</mi>"}}}
	doc.Language.Tag, doc.Language.Source = "en", "babel"
	b := newBuilder(doc)
	content := []contentItem{{Type: "math", Node: "m"}}
	b.nameHeader(b.inline(&selem{role: "TH"}, content), content)
	if !slices.Equal(b.unread, []string{"m"}) {
		t.Errorf("unread %q, want the formula m", b.unread)
	}
}
