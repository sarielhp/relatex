package typstsource

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/bibstyle"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Tests of the styled bibliography (decision 172): the entries Pergamon prints with sariel_biblatex.typ
// for testdata/four.bib, against a model that printed them so (styled) or otherwise
// (literal, with the differing entry).

const mathK = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝑘</mi></math>`

const mathEpsilon = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝜀</mi></math>`

func italicText(value string) map[string]any {
	return map[string]any{"type": "text", "text": value, "style": map[string]any{"shape": "it", "series": "m"}}
}

// threeEntries are the paper's entries as biblatex printed them with sariel_biblatex.
func threeEntries(year string) []map[string]any {
	return []map[string]any{
		{"id": "e0", "type": "paragraph", "content": []any{
			text("[AH05] P. K. Agarwal and S. Har-Peled. Approximating "), map[string]any{"type": "math", "node": "m2"},
			text("-nets of points."), italicText(" Discrete Comput. Geom."), text(", 33: 1–15, 2005.")}},
		{"id": "e1", "type": "paragraph", "content": []any{
			text("[AHV04] P. K. Agarwal, S. Har-Peled, and K. R. Varadarajan. Approximating extent measures of points."),
			italicText(" J. Assoc. Comput. Mach."), text(", 51(4): 606–635, 2004.")}},
		{"id": "e2", "type": "paragraph", "content": []any{
			text("[Dey98] T. K. Dey. Improved bounds for planar "), map[string]any{"type": "math", "node": "m1"},
			text("-sets and related problems."), italicText(" Discrete Comput. Geom."), text(", 19(3): 373–382, 1998.")}},
		{"id": "e3", "type": "paragraph", "content": []any{
			text("[Ede87] H. Edelsbrunner."), italicText(" Algorithms in Combinatorial Geometry"), text(". " + year + ".")}},
	}
}

func threeDocument(year string) map[string]any {
	cite := map[string]any{"id": "p1", "type": "paragraph", "content": []any{text("See "),
		map[string]any{"type": "text", "text": "[AHV04, Dey98]", "citation": int64(1)}, text(".")}}
	top := append([]map[string]any{cite}, threeEntries(year)...)
	document := testDocument(top, []map[string]any{{"id": "m1", "type": "math", "mathml": mathK}, {"id": "m2", "type": "math", "mathml": mathEpsilon}}, nil)
	document["citations"] = map[string]any{"calls": []any{map[string]any{"id": int64(1), "keys": []any{"a1", "c3"}}},
		"entries": []any{
			map[string]any{"id": int64(4), "key": "d4", "number": "AH05", "blocks": []any{"e0"}},
			map[string]any{"id": int64(1), "key": "a1", "number": "AHV04", "blocks": []any{"e1"}},
			map[string]any{"id": int64(2), "key": "c3", "number": "Dey98", "blocks": []any{"e2"}},
			map[string]any{"id": int64(3), "key": "b2", "number": "Ede87", "blocks": []any{"e3"}},
		}}
	return document
}

func threeBibliography(t *testing.T) *Bibliography {
	t.Helper()
	typst, err := exec.LookPath("typst")
	if err != nil {
		t.Skip("typst is not on PATH")
	}
	root := setTestRoots(t)
	style, path, ok := bibstyle.Search{Root: root}.Find([]string{"sariel_biblatex"})
	if !ok {
		t.Fatal("the library has no sariel_biblatex.typ")
	}
	return &Bibliography{Processor: bibstyle.Biber, Names: []string{"sariel_biblatex"}, Style: &style, Path: path,
		Databases: []string{filepath.Join("testdata", "four.bib")}, Typst: typst, Root: root}
}

func styledExport(t *testing.T, document map[string]any, b *Bibliography) (*exporter, string) {
	t.Helper()
	doc := paperdoc.FromMap(document)
	e := &exporter{document: doc, rawDoc: document, nodes: doc.Nodes, directory: t.TempDir(), root: testRoot, math: &mathWriter{}}
	e.index()
	e.styleBibliography(b)
	return e, e.render()
}

func TestMatchingEntriesShipAStyledBibliography(t *testing.T) {
	e, output := styledExport(t, threeDocument("1987"), threeBibliography(t))
	if e.bibReport.Status != statusStyled {
		t.Fatalf("report %+v", e.bibReport)
	}
	for _, want := range []string{`#ltd-bibliography()`, `#pergamon.citen("a1");`, `#pergamon.citen("c3");`,
		`#show: pergamon.refsection.with(style: ltd-bib-style)`} {
		if !strings.Contains(output, want) {
			t.Errorf("main.typ lacks %s:\n%s", want, output)
		}
	}
	if strings.Contains(output, "#bibitem(") {
		t.Errorf("literal entries in a styled export:\n%s", output)
	}
	references, err := os.ReadFile(filepath.Join(e.directory, referencesFile))
	if err != nil || !strings.Contains(string(references), "Planar $k$-Sets") {
		t.Errorf("references.bib does not hold the model's formula: %s %v", references, err)
	}
	for _, file := range []string{"support/" + styleFile, "support/" + bibliographyFile, "support/vendor/pergamon/lib.typ"} {
		if _, err := os.Stat(filepath.Join(e.directory, file)); err != nil {
			t.Errorf("missing %s", file)
		}
	}
	if strings.Contains(string(references), `\varepsilon`) {
		t.Errorf("references.bib keeps the TeX formula: %s", references)
	}
	wantPlaced(t, e.placed, map[string]string{"cite:d4": element, "cite:a1": element, "cite:b2": element, "cite:c3": element})
}

func TestDifferingEntryKeepsLiteralEntries(t *testing.T) {
	e, output := styledExport(t, threeDocument("1988"), threeBibliography(t))
	if e.bibReport.Status != statusLiteral || !strings.Contains(e.bibReport.Reason, "1 of 4 entries differ") {
		t.Fatalf("report %+v", e.bibReport)
	}
	differing := e.bibReport.Differing[0]
	if differing.Key != "b2" || differing.Field != "text" {
		t.Errorf("differing %+v", differing)
	}
	if !strings.Contains(output, `#bibitem("Ede87")`) || strings.Contains(output, "pergamon") {
		t.Errorf("literal export:\n%s", output)
	}
	for _, file := range []string{styleFile, bibliographyFile, referencesFile, "vendor"} {
		if _, err := os.Stat(filepath.Join(e.directory, file)); err == nil {
			t.Errorf("a literal export keeps %s", file)
		}
	}
}

// A selected title needs both the author's preamble and the second, model-backed math pass.
func TestDocumentMacroSurvivesBibliographyMathSubstitution(t *testing.T) {
	b := threeBibliography(t)
	data, err := os.ReadFile(b.Databases[0])
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	b.Databases = []string{filepath.Join(dir, "book.bib")}
	b.Document = map[string]string{"Topic": "Planar\\xspace"}
	if err = os.WriteFile(b.Databases[0], []byte(strings.Replace(string(data), "Planar $k$", `\Topic{} $k$`, 1)), 0600); err != nil {
		t.Fatal(err)
	}
	e, _ := styledExport(t, threeDocument("1987"), b)
	if e.bibReport.Status != statusStyled {
		t.Fatalf("bibliography stayed literal: %s", e.bibReport.Reason)
	}
	bib, err := os.ReadFile(filepath.Join(e.directory, referencesFile))
	if err != nil || !strings.Contains(string(bib), "Planar $k$-Sets") {
		t.Errorf("cleaned bibliography = %s, error = %v", bib, err)
	}
}

func TestMissingStyleIsLiteralWithItsReason(t *testing.T) {
	b := &Bibliography{Processor: bibstyle.BibTeX, Names: []string{"plain"}, Path: ".:texmf"}
	e, _ := styledExport(t, threeDocument("1987"), b)
	if e.bibReport.Status != statusLiteral || !strings.Contains(e.bibReport.Reason, "no Typst style plain.typ") {
		t.Errorf("report %+v", e.bibReport)
	}
}

func TestEntriesMustBeOneRun(t *testing.T) {
	document := threeDocument("1987")
	section := document["nodes"].(map[string]any)["section"].(map[string]any)
	section["children"] = []any{"e1", "p1", "e2", "e3"}
	doc := paperdoc.FromMap(document)
	e := &exporter{document: doc, rawDoc: document, nodes: doc.Nodes, directory: t.TempDir(), math: &mathWriter{}}
	e.index()
	if _, reason := e.bibliographyEntries(); !strings.Contains(reason, "one run") {
		t.Errorf("reason %q", reason)
	}
}

func TestNormalizedTextAndRuns(t *testing.T) {
	segments := []segment{{text: "[A]  \u201cOﬃce\u00A0"}, {text: "work", italic: true}, {text: " "}, {text: "plan", italic: true},
		{text: "\uE000x\uE000 it\uE001s "}, {text: foldMath("𝑘 − 1"), math: true}}
	runes := normalize(segments)
	if got := plainText(runes); got != "[A] “Office work plan”x” it’s -1k" {
		t.Errorf("text %q", got)
	}
	if got := runs(runes, italic); len(got) != 1 || got[0] != "work plan" {
		t.Errorf("italic runs %q", got)
	}
}

func TestPrintedEntrySegmentsAndPlaceholders(t *testing.T) {
	entry := printedEntry{Key: "k", Cells: [][][3]any{{{"[K]", false, false}},
		{{"A " + placeholder(1) + " and \uE002x\u2212y\uE003 " + placeholder(0), true, false}}}}
	if got := entry.placeholders(); len(got) != 2 || got[0] != 1 || got[1] != 0 {
		t.Errorf("placeholders %v", got)
	}
	segments := entry.segments()
	if !segments[len(segments)-2].math || segments[len(segments)-2].text != "-xy" {
		t.Errorf("segments %+v", segments)
	}
}

// A file in the sources is recorded by its path there, not by the run's work directory; a library
// style by its resource path.
func TestRecordedPathsNameTheSources(t *testing.T) {
	sources := t.TempDir()
	b := &Bibliography{Sources: sources, Databases: []string{filepath.Join(sources, "sub", "refs.bib")},
		Style: &bibstyle.Style{Name: "house", Path: "/elsewhere/house.typ", Origin: bibstyle.OriginLibrary}}
	if path := b.databaseRecords()[0].Path; path != "sub/refs.bib" {
		t.Errorf("database recorded as %v", path)
	}
	if path := b.styleRecord().Path; path != bibstyle.Library+"/house.typ" {
		t.Errorf("style recorded as %v", path)
	}
	if path := b.recorded("/outside/refs.bib"); path != "/outside/refs.bib" {
		t.Errorf("outside file recorded as %v", path)
	}
}

// Decision 173: an address url.sty set in math mode (an eprint inside its arXiv link, a URL) is the
// entry's text, not one of its formulas; a title's formula inside the title's DOI link stays a formula.
func TestURLSetInMathIsText(t *testing.T) {
	digits := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>2001.00001</mn></math>`
	address := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi mathvariant="normal">http://a.org/x</mi></math>`
	entry := map[string]any{"id": "e0", "type": "paragraph", "content": []any{
		text("[GSW20] A. Gee. On "), map[string]any{"type": "math", "node": "m1", "external_link": "l1"},
		text("-sets. arXiv: "), map[string]any{"type": "math", "node": "m2", "external_link": "l2"},
		text(". "), map[string]any{"type": "math", "node": "m3"}, text(".")}}
	document := testDocument([]map[string]any{entry}, []map[string]any{{"id": "m1", "type": "math", "mathml": mathK},
		{"id": "m2", "type": "math", "mathml": digits}, {"id": "m3", "type": "math", "mathml": address}}, nil)
	// The model's links, by id (paperdoc's "items").
	document["external_links"] = map[string]any{"items": map[string]any{"l1": map[string]any{"href": "https://doi.org/10.1/k"},
		"l2": map[string]any{"href": "https://arxiv.org/abs/2001.00001"}}}
	doc := paperdoc.FromMap(document)
	e := &exporter{document: doc, rawDoc: document, nodes: doc.Nodes, math: &mathWriter{}}
	entryNode := doc.Nodes["e0"]
	if formulas := e.entryFormulas(entryNode); len(formulas) != 1 || formulas[0].ID != "m1" {
		t.Errorf("formulas %v", formulas)
	}
	texts := e.modelTexts([]bibEntry{{key: "g20", node: entryNode}})
	if got := plainText(texts[0].text); got != "[GSW20] A. Gee. On k-sets. arXiv: 2001.00001. http://a.org/x." {
		t.Errorf("model text %q", got)
	}
}
