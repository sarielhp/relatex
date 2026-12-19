package typstsource

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/front"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// elsarticle (test/cases/20261217-m1-author-marks, papers2/0389): the model records the letter
// marks as small text spans with no script, and the corresponding star as math; the page-1
// layout prints each mark fused after its name as raised glyphs ("Changa,b,∗,"), and each
// affiliation's label fused before its text ("aSchool"). The marks print as superscripts
// beside their names, all of them ("a,b" and a star, "b" and a dagger), and the labels on
// their affiliation lines; an author the layout prints without marks stays bare.
func TestFusedLetterMarksPrintOnTheAuthorLine(t *testing.T) {
	document, words := fusedLetterDocument(t)
	output := renderWithWords(t, document, words)
	for _, want := range []string{
		`Yunlong Zhu#super(typographic: false)[a], Zuling Chang#super(typographic: false)[a,b,$""^(ast.op)$], ` +
			`Qiang Wang#super(typographic: false)[b,$""^(dagger)$], Bo Han]`,
		"#super(typographic: false)[a] School A, Zhengzhou", "#super(typographic: false)[b] School B, Ottawa",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("want %q in:\n%s", want, output)
		}
	}
}

// fusedLetterDocument: the elsarticle front matter and its page-1 layout words.
func fusedLetterDocument(t *testing.T) (map[string]any, []pagesetup.LayoutWord) {
	t.Helper()
	names := []string{"Yunlong Zhu", "Zuling Chang", "Qiang Wang", "Bo Han"}
	affiliations := [][]any{{"School A, Zhengzhou"}, {"School A, Zhengzhou", "School B, Ottawa"}, {"School B, Ottawa"}, {"School B, Ottawa"}}
	authors := []any{}
	for index, name := range names {
		authors = append(authors, map[string]any{"name": name, "affiliations": affiliations[index], "emails": []any{}})
	}
	line := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Yunlong Zhu"), text("a"), text(", Zuling Chang"), text("a,b,"), mathSpan("star"),
		text(", Qiang Wang"), text("b"), mathSpan("dagger"), text(", Bo Han"),
	}}
	affA := map[string]any{"id": "affa", "type": "paragraph", "content": []any{text("a"), text("School A, Zhengzhou")}}
	affB := map[string]any{"id": "affb", "type": "paragraph", "content": []any{text("b"), text("School B, Ottawa")}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), line, affA, affB},
		[]map[string]any{markMo("star", "∗"), markMo("dagger", "†")}, map[string]any{"title": "A Study", "authors": authors})
	words := fusedWords(t, []fusedWord{
		{"Yunlong", 100, 100, nil}, {"Zhua,", 140, 100, []int{3}}, {"Zuling", 170, 100, nil},
		{"Changa,b,∗,", 205, 100, []int{5, 6, 7, 8, 9}}, {"Qiang", 265, 100, nil}, {"Wangb†,", 295, 100, []int{4, 5}},
		{"Bo", 335, 100, nil}, {"Han", 350, 100, nil},
		{"aSchool", 120, 120, []int{0}}, {"A,", 160, 120, nil}, {"Zhengzhou", 175, 120, nil},
		{"bSchool", 120, 132, []int{0}}, {"B,", 160, 132, nil}, {"Ottawa", 175, 132, nil},
	})
	return document, words
}

// The marks print as LaTeX sets them: the star formula at the letter mark's script size and
// raised baseline, not at the text size on the line (Typst's super leaves an equation alone).
// Compiled with Typst and read back with mutool: each glyph's size and baseline.
func TestMarkFormulaTakesTheLetterMarksScript(t *testing.T) {
	typst, errTypst := exec.LookPath("typst")
	mutool, errMutool := exec.LookPath("mutool")
	if errTypst != nil || errMutool != nil {
		t.Skip("typst or mutool is not installed")
	}
	document, words := fusedLetterDocument(t)
	output := renderWithWords(t, document, words)
	line := regexp.MustCompile(`(?m)^#align\(center\)\[Yunlong.*$`).FindString(output)
	directory := t.TempDir()
	main := filepath.Join(directory, "main.typ")
	if err := os.WriteFile(main, []byte("#set text(size: 10pt)\n"+line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(typst, "compile", "--ignore-system-fonts", main).CombinedOutput(); err != nil {
		t.Fatalf("typst compile: %v\n%s\n%s", err, out, line)
	}
	trace, err := exec.Command(mutool, "draw", "-F", "stext", "-o", "-", filepath.Join(directory, "main.pdf")).Output()
	if err != nil {
		t.Fatal(err)
	}
	glyphs := stextGlyphs(string(trace))
	name, mark, star := glyphs["C"], glyphs["b"], glyphs["∗"]
	if name[0] == 0 || mark[0] == 0 || star[0] == 0 {
		t.Fatalf("glyphs not read (C %v, b %v, ∗ %v) from:\n%s", name, mark, star, line)
	}
	for symbol, glyph := range map[string][2]float64{"b": mark, "∗": star} {
		if glyph[0] >= name[0] || glyph[1] >= name[1] {
			t.Errorf("%s at size %.2f baseline %.2f, want smaller and raised beside the name's %.2f at %.2f",
				symbol, glyph[0], glyph[1], name[0], name[1])
		}
	}
	if star[0] < mark[0]*0.8 || star[0] > mark[0]*1.4 {
		t.Errorf("∗ size %.2f, want about the letter mark's %.2f", star[0], mark[0])
	}
}

// stextGlyphs: each character's first (size, baseline y) in a mutool stext trace.
func stextGlyphs(trace string) map[string][2]float64 {
	glyphs := map[string][2]float64{}
	size := 0.0
	fontPattern := regexp.MustCompile(`<font name="[^"]*" size="([0-9.]+)"`)
	// mutool orders a char's attributes by version (1.23: quad, x, y, color, c; 1.28: c first).
	charPattern := regexp.MustCompile(`<char [^>]*`)
	yPattern := regexp.MustCompile(` y="([0-9.]+)"`)
	cPattern := regexp.MustCompile(` c="([^"]*)"`)
	for _, row := range strings.Split(trace, "\n") {
		if match := fontPattern.FindStringSubmatch(row); match != nil {
			size, _ = strconv.ParseFloat(match[1], 64)
		}
		element := charPattern.FindString(row)
		yMatch, cMatch := yPattern.FindStringSubmatch(element), cPattern.FindStringSubmatch(element)
		if yMatch != nil && cMatch != nil {
			match := []string{element, yMatch[1], cMatch[1]}
			char := match[2]
			if char == "&#x2217;" {
				char = "∗"
			}
			if _, seen := glyphs[char]; !seen {
				y, _ := strconv.ParseFloat(match[1], 64)
				glyphs[char] = [2]float64{size, y}
			}
		}
	}
	return glyphs
}

// A letter after a name is a mark only where the layout prints it raised after that very
// name: "Li" prints its "a" at full size, "Lin" fused and raised, so only Lin carries it; and
// "Li" is never read inside "Lina" (whole runs only), which would take Lin's mark from it.
func TestLetterMarkIsReadAtItsOwnName(t *testing.T) {
	authors := []any{
		map[string]any{"name": "Wei Li", "affiliations": []any{}, "emails": []any{}},
		map[string]any{"name": "Yu Lin", "affiliations": []any{}, "emails": []any{}},
	}
	line := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Wei Li"), text("a"), text(", Yu Lin"), text("a"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), line}, nil,
		map[string]any{"title": "A Study", "authors": authors})
	words := fusedWords(t, []fusedWord{
		{"Wei", 100, 100, nil}, {"Li", 120, 100, nil}, {"a,", 132, 100, nil},
		{"Yu", 150, 100, nil}, {"Lina", 165, 100, []int{3}},
	})
	output := renderWithWords(t, document, words)
	if !strings.Contains(output, "Wei Li, Yu Lin#super(typographic: false)[a]") {
		t.Errorf("only Lin's raised a is a mark:\n%s", output)
	}
}

// Two authors share a surname: the first prints no fused mark ("Wang" whole), the second does
// ("Wanga"); the second's raised a is read only after the whole name "Zeren Wang", so the first
// never takes it.
func TestSharedSurnameKeepsItsOwnMark(t *testing.T) {
	authors := []any{
		map[string]any{"name": "Lei Wang", "affiliations": []any{}, "emails": []any{}},
		map[string]any{"name": "Zeren Wang", "affiliations": []any{}, "emails": []any{}},
	}
	line := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Lei Wang"), text("a"), text(", Zeren Wang"), text("a"),
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), line}, nil,
		map[string]any{"title": "A Study", "authors": authors})
	words := fusedWords(t, []fusedWord{
		{"Lei", 100, 100, nil}, {"Wang", 120, 100, nil}, {"a,", 142, 100, nil},
		{"Zeren", 160, 100, nil}, {"Wanga", 190, 100, []int{4}},
	})
	output := renderWithWords(t, document, words)
	if !strings.Contains(output, "Lei Wang, Zeren Wang#super(typographic: false)[a]") {
		t.Errorf("the raised a is Zeren Wang's only:\n%s", output)
	}
}

// A math mark inside a hyperref link keeps its link wrapper and still takes the script
// formula shape, so the linked formula raises and shrinks as the plain mark does.
func TestLinkedMathMarkFormulaStillRaises(t *testing.T) {
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
	}}
	linked := map[string]any{"type": "math", "node": "m1", "link_label": "eq:x", "link_target": "body"}
	authorLine := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), linked,
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), authorLine},
		[]map[string]any{markNode("m1", "1")}, authors)
	nodes := document["nodes"].(map[string]any)
	body := paragraphOf("body", "Body text.")
	body["children"] = []any{}
	nodes["body"] = body
	nodes["section"].(map[string]any)["children"] = []any{"body"}
	document["labels"] = map[string]any{"eq:x": map[string]any{"target": "body", "number": "1"}}
	output, _ := renderTest(t, document)
	want := `Ada Lovelace#super[#link(<eq:x>)[$""^(1)$]]`
	if !strings.Contains(output, want) {
		t.Errorf("want linked raised formula %q in:\n%s", want, output)
	}
	if strings.Contains(output, `#link(<eq:x>)[$1$]`) {
		t.Errorf("the linked formula must not keep its unraised body:\n%s", output)
	}
}

// A coloured math mark is wrapped in #text(...): the wrapper stays and the formula inside
// still takes the script shape.
func TestColouredMathMarkFormulaStillRaises(t *testing.T) {
	authors := map[string]any{"title": "A Study", "authors": []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
	}}
	coloured := map[string]any{"type": "math", "node": "m1", "color": "#ff0000"}
	authorLine := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), coloured,
	}}
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), authorLine,
		paragraphOf("aff", "Engine Lab")}, []map[string]any{markNode("m1", "1")}, authors)
	doc := paperdoc.FromMap(document)
	e := hosted(core.DocFacts{Document: doc, Nodes: doc.Nodes, Directory: t.TempDir(), Root: testRoot}, &testWriter{})
	indexDocument(e.ctx)
	output := front.Matter(e.ctx, core.Env{ColorText: true})
	want := `Ada Lovelace#super[#text(fill: rgb("#ff0000"))[$""^(1)$]]`
	if !strings.Contains(output, want) {
		t.Errorf("want coloured raised formula %q in:\n%s", want, output)
	}
	if strings.Contains(output, `#text(fill: rgb("#ff0000"))[$1$]`) {
		t.Errorf("the coloured formula must not keep its unraised body:\n%s", output)
	}
}

// elsarticle's \\ inside \address splits an affiliation over two paragraphs (papers2/0389): the
// label before the first labels the whole affiliation; where the first paragraph opens two
// affiliations alike, it labels neither.
func TestLabelOfASplitAffiliation(t *testing.T) {
	render := func(second string) string {
		affiliations := []any{"School B, Nanyang University, 21 Link, Singapore", second}
		authors := []any{map[string]any{"name": "Ada Lovelace", "affiliations": affiliations, "emails": []any{}}}
		line := map[string]any{"id": "names", "type": "paragraph", "content": []any{text("Ada Lovelace"), text("b,c")}}
		first := map[string]any{"id": "affb1", "type": "paragraph", "content": []any{text("b"), text("School B, Nanyang University,")}}
		third := map[string]any{"id": "affc", "type": "paragraph", "content": []any{text("c"), text(second)}}
		document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), line, first,
			paragraphOf("affb2", "21 Link, Singapore"), third}, nil, map[string]any{"title": "A Study", "authors": authors})
		words := fusedWords(t, []fusedWord{
			{"Ada", 100, 100, nil}, {"Lovelaceb,c", 125, 100, []int{8, 9, 10}},
			{"bSchool", 120, 120, []int{0}}, {"cSchool", 120, 144, []int{0}},
		})
		return renderWithWords(t, document, words)
	}
	output := render("School C, Ottawa")
	for _, want := range []string{"#super(typographic: false)[b] School B, Nanyang University, 21 Link, Singapore",
		"#super(typographic: false)[c] School C, Ottawa"} {
		if !strings.Contains(output, want) {
			t.Errorf("want %q in:\n%s", want, output)
		}
	}
	if output = render("School B, Nanyang University, 9 Road, Singapore"); strings.Contains(output, "[b] School B") {
		t.Errorf("a split opening two affiliations alike labels neither:\n%s", output)
	}
}
