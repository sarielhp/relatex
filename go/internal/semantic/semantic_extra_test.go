package semantic

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// testRoot is the checkout the profiles and layouts are read from.
const testRoot = "../../.."

// renderingDoc is a small paper exercising the blocks and inline items both writers share.
func renderingDoc() map[string]any {
	span := func(m map[string]any) map[string]any { return m }
	return map[string]any{
		"root":       "r",
		"note_order": []any{"n"},
		"math_macros": map[string]any{
			"mymacro": map[string]any{"parameters": int64(1), "body": "x"},
		},
		"nodes": map[string]any{
			"r": map[string]any{"id": "r", "type": "document", "children": []any{"h", "p", "ul", "dm", "pt"}},
			"h": map[string]any{"id": "h", "type": "heading", "children": []any{}, "content": []any{span(map[string]any{"type": "text", "text": "2.1Results"})}, "semantics": map[string]any{"printed_number": "2.1"}},
			"p": map[string]any{"id": "p", "type": "paragraph", "children": []any{}, "content": []any{
				span(map[string]any{"type": "text", "text": "Hello "}),
				span(map[string]any{"type": "text", "text": "bold", "style": map[string]any{"series": "bx", "shape": "m", "size_sp": int64(655360)}}),
				span(map[string]any{"type": "text", "text": "it", "style": map[string]any{"series": "m", "shape": "it", "size_sp": int64(655360)}}),
				span(map[string]any{"type": "text", "text": "sc", "style": map[string]any{"series": "m", "shape": "sc", "size_sp": int64(655360)}}),
				span(map[string]any{"type": "text", "text": "under", "decoration": "underline"}),
				span(map[string]any{"type": "text", "text": "struck", "decoration": "strike"}),
				span(map[string]any{"type": "text", "text": "raised", "script": "super"}),
				span(map[string]any{"type": "text", "text": "named", "glyph_name": "Tumbler"}),
				span(map[string]any{"type": "text", "text": " ", "line_break": true}),
				span(map[string]any{"type": "reference", "text": "Section 2", "target": "h"}),
				span(map[string]any{"type": "note_reference", "callsite": "call1", "target": "n", "text": "1"}),
				span(map[string]any{"type": "math", "node": "m1"}),
				span(map[string]any{"type": "symbol", "name": "qed_open_square"}),
				span(map[string]any{"type": "symbol", "name": "qed", "text": "∎"}),
				span(map[string]any{"type": "rule", "width_sp": int64(10), "height_sp": int64(1), "depth_sp": int64(0), "color": "red"}),
			}},
			"ul": map[string]any{"id": "ul", "type": "unordered_list", "children": []any{"li"}},
			"li": map[string]any{"id": "li", "type": "list_item", "children": []any{"ip"}},
			"ip": map[string]any{"id": "ip", "type": "paragraph", "children": []any{}, "content": []any{span(map[string]any{"type": "text", "text": "item"})}},
			"dm": map[string]any{"id": "dm", "type": "display_math", "children": []any{}, "content": []any{span(map[string]any{"type": "math", "node": "m1"})}},
			"m1": map[string]any{"id": "m1", "type": "math", "children": []any{},
				"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi></math>`,
				"tex":    map[string]any{"status": "verified", "form": "inline", "text": `\mymacro{y}`}},
			"pt": map[string]any{"id": "pt", "type": "document_page_total", "children": []any{}, "count": int64(9)},
			"n":  map[string]any{"id": "n", "type": "note", "children": []any{}, "labels": []any{map[string]any{"text": "1", "block": "p"}}, "callsites": []any{map[string]any{"id": "call1", "block": "p"}}},
		},
	}
}

// TestRenderBothWritersWalkTheDocument: one document through both writers, every block and inline
// item written in the format's own way.
func TestRenderBothWritersWalkTheDocument(t *testing.T) {
	doc := paperdoc.FromMap(renderingDoc())
	md := &markdown{}
	md.export = &export{root: testRoot, w: md, doc: doc, losses: []any{}, representations: ojson.Object{}, format: "markdown"}
	markdownText := closeInlineMath(md.export.render())
	for _, want := range []string{`<a id="h"></a>`, "## 2.1 Results", "<strong>bold</strong>", "<em>it</em>", `>sc<`, `text-decoration:underline`, `text-decoration:line-through`,
		"<sup>raised</sup>", `\[Tumbler\]`, "[Section 2](#h)", `<a id="call1" href="#n"><sup>1</sup></a>`, "□", "∎", "<span style=", "<aside id=\"n\">", "Source PDF: 9 pages."} {
		if !strings.Contains(markdownText, want) {
			t.Errorf("Markdown output missing %q", want)
		}
	}
	ty := &typst{}
	ty.export = &export{root: testRoot, w: ty, doc: doc, losses: []any{}, representations: ojson.Object{}, format: "typst"}
	typstText := ty.export.render()
	for _, want := range []string{"#heading(level: 2)", "#strong[", "#emph[", "#underline[", "#strike[", "#super[", "#link(<h>)", `#text("□")`} {
		if !strings.Contains(typstText, want) {
			t.Errorf("Typst output missing %q", want)
		}
	}
}

// pngAsset is a media-1 asset with one PNG representation for every writer's format.
func pngAsset() map[string]any {
	item := mediamodel.Encoded([]byte("\x89PNG\r\n\x1a\nfigure"), "image/png")
	return map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": item["sha256"],
		"representations": map[string]any{"original": item, "markdown": item, "typst": item}}
}

func figureDoc(content []any) *paperdoc.Document {
	return paperdoc.FromMap(map[string]any{
		"root":   "r",
		"assets": map[string]any{"items": map[string]any{"a1": pngAsset()}},
		"nodes": map[string]any{
			"r": map[string]any{"id": "r", "type": "document", "children": []any{"p"}},
			"p": map[string]any{"id": "p", "type": "paragraph", "children": []any{}, "content": content},
		},
	})
}

// TestFiguresAreMaterializedAndReferenced: an image is a file in the export directory, referenced
// with its alternative text and, in Typst, its size and a baseline box when it has depth.
func TestFiguresAreMaterializedAndReferenced(t *testing.T) {
	dir := t.TempDir()
	doc := figureDoc([]any{
		map[string]any{"type": "image", "asset": "a1", "alt": "A plot.", "width_sp": int64(10), "height_sp": int64(10), "depth_sp": int64(2)},
		map[string]any{"type": "image", "asset": "a1", "alt": "Gone.", "decorative": true, "width_sp": int64(10), "height_sp": int64(10)},
		map[string]any{"type": "symbol", "name": "qed", "image": map[string]any{"type": "image", "asset": "a1", "alt": "Mark", "width_sp": int64(5), "height_sp": int64(5)}},
		map[string]any{"type": "symbol", "name": "qed"},
	})
	md := &markdown{}
	md.export = &export{root: testRoot, w: md, doc: doc, directory: dir, losses: []any{}, representations: ojson.Object{}, format: "markdown"}
	text := md.export.render()
	if !strings.Contains(text, "![A plot.](") || !strings.Contains(text, "![](") {
		t.Errorf("Markdown figures = %q", text)
	}
	ty := &typst{}
	ty.export = &export{root: testRoot, w: ty, doc: doc, directory: dir, losses: []any{}, representations: ojson.Object{}, format: "typst"}
	output := ty.export.render()
	for _, want := range []string{"#image(", `alt: "A plot."`, "#box(baseline:"} {
		if !strings.Contains(output, want) {
			t.Errorf("Typst output missing %q", want)
		}
	}
}

// TestTableGridIsWrittenByBothWriters: the Markdown carries the page's HTML table (borrowed), the
// Typst draws the table model's own table with its cells, captions and rules.
func TestTableGridIsWrittenByBothWriters(t *testing.T) {
	grid := tablefixture.Grid([][]tablefixture.Cell{{{Text: "a"}, {Math: true}}, {{Text: "b"}, {Text: "c"}}}, nil)
	doc := paperdoc.FromMap(map[string]any{
		"root": "r",
		"nodes": map[string]any{
			"r":             map[string]any{"id": "r", "type": "document", "children": []any{"p"}},
			"p":             map[string]any{"id": "p", "type": "paragraph", "children": []any{}, "content": []any{tablefixture.Span("tbl", grid)}},
			"n-fixture-0-1": map[string]any{"id": "n-fixture-0-1", "type": "math", "children": []any{}, "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>y</mi></math>`},
		},
	})
	borrowed := Borrowed{TableHTMLSpan: func(*paperdoc.Document, func(*paperdoc.Span) string) func(*paperdoc.Span) string {
		return func(*paperdoc.Span) string { return "<table>page</table>" }
	}}
	md := &markdown{}
	md.export = &export{root: testRoot, w: md, doc: doc, losses: []any{}, representations: ojson.Object{}, format: "markdown", borrowed: borrowed}
	if text := md.export.render(); !strings.Contains(text, "<table>page</table>") || len(md.representations) != 1 {
		t.Errorf("Markdown table = %q (%d representations)", text, len(md.representations))
	}
	legacy := &markdown{}
	legacy.export = &export{root: testRoot, w: legacy, doc: doc, losses: []any{}, representations: ojson.Object{}, format: "markdown",
		borrowed: Borrowed{TableHTML: func(map[string]any, func(*paperdoc.Span) string) func(map[string]any) string {
			return func(map[string]any) string { return "<table>legacy</table>" }
		}}}
	span := doc.Nodes["p"].Content[0]
	if got := legacy.tableGridHTML(span); got != "<table>legacy</table>" {
		t.Errorf("legacy table HTML = %q", got)
	}
	ty := &typst{}
	ty.export = &export{root: testRoot, w: ty, doc: doc, losses: []any{}, representations: ojson.Object{}, format: "typst", borrowed: borrowed}
	if output := ty.export.render(); !strings.Contains(output, "#l2d-table(") || !strings.Contains(output, `body: [`) {
		t.Errorf("Typst table = %q", output)
	}
}

// TestFrontLinksSplitTheText: a front-matter link covers part of one text span; the writer keeps
// the text around it and escapes the link's parentheses in Markdown.
func TestFrontLinksSplitTheText(t *testing.T) {
	doc := paperdoc.FromMap(map[string]any{
		"root": "r",
		"nodes": map[string]any{
			"r": map[string]any{"id": "r", "type": "document", "children": []any{"p"}},
			"p": map[string]any{"id": "p", "type": "paragraph", "children": []any{}, "content": []any{
				map[string]any{"type": "text", "text": "See here now"},
			}},
		},
	})
	links := []any{map[string]any{"block": "p", "span": int64(0), "start": int64(4), "text": "here", "href": "http://x/(y)"}}
	md := &markdown{}
	md.export = &export{root: testRoot, w: md, doc: doc, frontLinks: links, losses: []any{}, representations: ojson.Object{}, format: "markdown"}
	if got := md.export.render(); !strings.Contains(got, "See [here](http://x/%28y%29) now") {
		t.Errorf("Markdown front link = %q", got)
	}
	ty := &typst{}
	ty.export = &export{root: testRoot, w: ty, doc: doc, frontLinks: links, losses: []any{}, representations: ojson.Object{}, format: "typst"}
	if got := ty.export.render(); !strings.Contains(got, `#link("http://x/(y)")[#text("here")]`) {
		t.Errorf("Typst front link = %q", got)
	}
}

// TestMathFallbacks: Markdown projects native MathML when the TeX conversion fails; Typst with
// allow_fallback image takes the borrowed rendering and records the loss.
func TestMathFallbacks(t *testing.T) {
	doc := paperdoc.FromMap(map[string]any{
		"root": "r",
		"nodes": map[string]any{
			"r":  map[string]any{"id": "r", "type": "document", "children": []any{"p"}},
			"p":  map[string]any{"id": "p", "type": "paragraph", "children": []any{}, "content": []any{map[string]any{"type": "math", "node": "m2"}}},
			"m2": map[string]any{"id": "m2", "type": "math", "children": []any{}, "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mprescripts/></math>`},
		},
	})
	md := &markdown{}
	md.export = &export{root: testRoot, w: md, doc: doc, losses: []any{}, representations: ojson.Object{}, format: "markdown"}
	if got := md.export.render(); !strings.Contains(got, "<math id='m2'") {
		t.Errorf("Markdown native MathML = %q", got)
	}
	borrowed := Borrowed{MathImages: func(map[string]any, string) func(string) (map[string]any, error) {
		return func(string) (map[string]any, error) { return map[string]any{"path": "m2.png"}, nil }
	}}
	ty := &typst{}
	ty.export = &export{root: testRoot, w: ty, doc: doc, allowFallback: "image", borrowed: borrowed, losses: []any{}, representations: ojson.Object{}, format: "typst"}
	if got := ty.export.render(); !strings.Contains(got, `#image("m2.png")`) || len(ty.losses) != 1 {
		t.Errorf("Typst fallback = %q (%d losses)", got, len(ty.losses))
	}
	if got := md.fallbackImage("f.png", "id"); got != "![Formula rendered from retained MathML](f.png)" {
		t.Errorf("Markdown fallback image = %q", got)
	}
}

// TestProjectionRescuesAFailure: withoutProjection turns a stage failure into "no native MathML"
// and lets a lookup failure through.
func TestProjectionRescuesAFailure(t *testing.T) {
	result, ok := "kept", true
	func() {
		defer withoutProjection(&result, &ok)
		panic(stagefail.Failure{Message: "no projection"})
	}()
	if result != "" || ok {
		t.Errorf("withoutProjection = (%q, %v), want (\"\", false)", result, ok)
	}
	defer func() {
		if recovered, _ := recover().(stagefail.Failure); !recovered.Lookup {
			t.Errorf("a lookup failure was not re-raised: %v", recovered)
		}
	}()
	func() {
		defer withoutProjection(&result, &ok)
		panic(stagefail.Failure{Message: "missing", Lookup: true})
	}()
}

// TestTextHelpers: the small conversions both writers share keep their documented edges.
func TestTextHelpers(t *testing.T) {
	if got := closeInlineMath("plain text"); got != "plain text" {
		t.Errorf("closeInlineMath without math = %q", got)
	}
	if got := withoutBlankLines("a\n   \nb"); got != "a\nb" {
		t.Errorf("withoutBlankLines = %q", got)
	}
	if got := unnumbered("a\\nonumber\nb"); got != "a\nb" {
		t.Errorf("unnumbered = %q", got)
	}
	if got := removeWordMatches("a\\nonumberx", numbering); got != "a\\nonumberx" {
		t.Errorf("removeWordMatches kept a word = %q", got)
	}
	if text, ok := singleEnvironment(map[string]any{"environment": "equation"}, "x"); !ok || text != "x" {
		t.Errorf("singleEnvironment single = (%q, %v)", text, ok)
	}
	if text, ok := singleEnvironment(map[string]any{"environment": "align*"}, "a &= b"); !ok || !strings.Contains(text, "\\begin{aligned}") {
		t.Errorf("singleEnvironment inner = (%q, %v)", text, ok)
	}
	if _, ok := singleEnvironment(map[string]any{"environment": "unknown"}, "x"); ok {
		t.Error("singleEnvironment accepted an unknown environment")
	}
	if _, ok := singleEnvironment(map[string]any{"environment": "align"}, "x \\tag{1}"); ok {
		t.Error("singleEnvironment accepted a tagged row")
	}
}

// TestFindID: the citation graph's row by id, and the failure when the row is absent.
func TestFindID(t *testing.T) {
	rows := []any{map[string]any{"id": int64(1), "entry": int64(2)}}
	if got := findID(rows, int64(1)); got["entry"] != int64(2) {
		t.Errorf("findID = %v", got)
	}
	defer func() {
		if recover() == nil {
			t.Error("findID did not fail on a missing id")
		}
	}()
	findID(rows, int64(9))
}
