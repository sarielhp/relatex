package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/htmlkit"
)

// headingPaper is a document with a title, a section holding a subsection, and a subsection
// directly under the document (a level the source skips).
func headingPaper() *Paper {
	text := func(value string) []any { return []any{map[string]any{"type": "text", "text": value}} }
	nodes := map[string]any{
		"root":  map[string]any{"id": "root", "type": "document", "children": []any{"t", "s1", "s2"}},
		"t":     map[string]any{"id": "t", "type": "paragraph", "content": text("A  Title∗")},
		"s1":    map[string]any{"id": "s1", "type": "section", "children": []any{"h1", "s1a"}},
		"h1":    map[string]any{"id": "h1", "type": "heading", "content": text("1 Intro"), "semantics": map[string]any{"level": int64(1)}},
		"s1a":   map[string]any{"id": "s1a", "type": "section", "children": []any{"h1a"}},
		"h1a":   map[string]any{"id": "h1a", "type": "heading", "content": text("1.1 More"), "semantics": map[string]any{"level": int64(2)}},
		"s2":    map[string]any{"id": "s2", "type": "section", "children": []any{"h2"}},
		"h2":    map[string]any{"id": "h2", "type": "heading", "content": text("Orphan"), "semantics": map[string]any{"level": int64(2)}},
		"after": map[string]any{"id": "after", "type": "paragraph", "content": text("A Title")},
	}
	document := map[string]any{"root": "root", "nodes": nodes, "frontmatter": map[string]any{"title": "A Title"},
		"main_block_order": []any{"t", "h1", "h1a", "h2", "after"}}
	return testPaper(document, nodes)
}

// Heading levels follow the sections' nesting from h2, so they never skip; the title is the h1.
func TestHeadingLevelsFollowTheNesting(t *testing.T) {
	paper := headingPaper()
	for id, want := range map[string]string{"h1": "h2", "h1a": "h3", "h2": "h2"} {
		if got := paper.headingTag(id); got != want {
			t.Errorf("%s: %s, want %s", id, got, want)
		}
	}
	page := paper.RenderNode("root")
	if !strings.Contains(page, `<h1 id="t" data-block="paragraph" class="paragraph title">`) ||
		!strings.HasPrefix(paper.RenderNode("after"), `<p id="after" data-block="paragraph" class="paragraph">`) {
		t.Errorf("title block: %s", page)
	}
	if !strings.Contains(page, `<h3 id="h1a" data-block="heading" class="heading" tabindex="-1">`) {
		t.Errorf("subsection: %s", page)
	}
}

func TestHeadingDepthIsCappedAtSix(t *testing.T) {
	nodes := map[string]any{"root": map[string]any{"id": "root", "type": "document", "children": []any{"s0"}}}
	parent := "s0"
	for depth := range 7 {
		child := "s" + string(rune('1'+depth))
		nodes[parent] = map[string]any{"id": parent, "type": "section", "children": []any{child}}
		parent = child
	}
	nodes[parent] = map[string]any{"id": parent, "type": "heading"}
	paper := testPaper(map[string]any{"root": "root"}, nodes)
	if got := paper.headingTag(parent); got != "h6" {
		t.Errorf("deep heading %s", got)
	}
}

func TestNoTitleWithoutAMatchingParagraph(t *testing.T) {
	paper := headingPaper()
	asMap(paper.doc.Extra["frontmatter"])["title"] = "Another"
	if paper.titleBlock() != "" {
		t.Errorf("title block %q", paper.titleBlock())
	}
	if TitleText(" A  Title*† ") != "A Title" {
		t.Errorf("title text %q", TitleText(" A  Title*† "))
	}
}

// The skip link is the body's first element and leads to main.
func TestSkipLinkLeadsToMain(t *testing.T) {
	if !strings.HasPrefix(SkipLink, `<a class="skip-link" href="#main">`) || htmlkit.MainID != "main" {
		t.Fatalf("skip link %s", SkipLink)
	}
	if !strings.Contains(pageStyle, ".skip-link:focus { top: .5rem; }") {
		t.Fatal("the skip link shows when focused")
	}
}

// Every HTML page opens with the skip link (WCAG 2.4.1); only an accessibility conversion's page
// carries the status notice, and both keep main.
func TestSkipLinkAndNoticeOnlyOnAnAccessiblePage(t *testing.T) {
	paper := landmarkPaper()
	standard := paper.Render()
	for _, absent := range []string{`role="status"`, "reading copy", "Reading copy."} {
		if strings.Contains(standard, absent) {
			t.Errorf("standard page carries %q", absent)
		}
	}
	if !strings.Contains(standard, "<body>"+SkipLink+`<header><p class="page-links">`) || !strings.Contains(standard, `<main id="main" tabindex="-1">`) {
		t.Errorf("standard page opens with %.200s", standard[strings.Index(standard, "<body>"):])
	}
	paper.accessible = true
	accessible := paper.Render()
	if !strings.Contains(accessible, "<body>"+SkipLink+"<header>"+statusNotice) {
		t.Errorf("accessible page opens with %.200s", accessible[strings.Index(accessible, "<body>"):])
	}
}

func TestAuthorMetaTagsAreCleanPerAuthor(t *testing.T) {
	paper := landmarkPaper()
	paper.doc.Extra = map[string]any{"frontmatter": map[string]any{
		"title": "Sample <Paper>",
		"authors": []any{
			map[string]any{"name": "Ada  Lovelace", "affiliations": []any{"London"}},
			map[string]any{"name": `Grace "Amazing" Hopper`},
			map[string]any{"name": "   "},
		},
		"abstract": "Short summary.",
	}}
	got := paper.Render()
	for _, want := range []string{
		`<title>Sample &lt;Paper&gt;</title>`,
		`<meta name="author" content="Ada Lovelace"/>`,
		`<meta name="author" content="Grace &quot;Amazing&quot; Hopper"/>`,
		`<meta name="description" content="Short summary."/>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in output", want)
		}
	}
	if strings.Contains(got, "affiliations") {
		t.Errorf("author meta leaked raw JSON")
	}
}

func TestPageStyleReflowTypographyAndPrint(t *testing.T) {
	for _, want := range []string{
		"body { max-width: 50rem;",
		".table-scroll { overflow-x: auto; max-width: 100%; padding-block: .25rem; }",
		// Stacked accents and deep fractions need vertical clearance inside the scroller.
		".display_math { margin: 1rem 0; overflow-x: auto; max-width: 100%; padding: .75rem .25rem; }",
		`munder[accentunder="true"] > mo:last-child { line-height: 0; }`,
		"mpadded:has(> mpadded > mrow > mo[minsize]) { transform: translateX(50%); }",
		"mpadded > mpadded > mrow:has(> mo[minsize]) { transform: translateX(-50%); }",
		`img, svg[data-kind="image"] { background: var(--figure-bg); max-width: 100%; }`,
		`@media (max-width: 720px) { img, svg[data-kind="image"] { height: auto !important; } }`,
		"h1.title { font-size: 1.85rem; font-weight: 700;",
		"h2 { font-size: 1.45rem; }",
		"h3 { font-size: 1.25rem; }",
		"h4 { font-size: 1.1rem; }",
		"h5, h6 { font-size: 1rem; }",
		"@media print {",
		".skip-link, .theme-toggle, .preview-card, .split-nav { display: none !important; }",
	} {
		if !strings.Contains(pageStyle, want) {
			t.Errorf("pageStyle missing %s", want)
		}
	}
}

func TestFootnoteRolesAndEscaping(t *testing.T) {
	paper := landmarkPaper()
	ref := paper.noteReferenceSpan(testSpan(map[string]any{
		"type": "note_reference", "callsite": `cs"1`, "target": `nt<1`, "text": "1",
	}))
	if !strings.Contains(ref, `role="doc-noteref"`) || !strings.Contains(ref, `id="cs&quot;1"`) || !strings.Contains(ref, `href="#nt&lt;1"`) {
		t.Errorf("noteReferenceSpan = %s", ref)
	}
	note := testNode(map[string]any{
		"type": "note", "number": "1",
		"callsites": []any{map[string]any{"id": `cs"1`}},
		"labels":    []any{map[string]any{"text": "1", "block": `b"1`, "math": `m<1`}},
	})
	rendered := paper.noteNode(`n"1`, note)
	for _, want := range []string{
		`id="n&quot;1"`,
		`data-block-target="b&quot;1"`,
		`id="m&lt;1"`,
		`<a data-note-backref role="doc-backlink" href="#cs&quot;1"`,
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("noteNode missing %s in %s", want, rendered)
		}
	}
}

func TestSpanStyleOmitsBodyDefaultsAndDuplicateFontFamily(t *testing.T) {
	styleMap := map[string]any{
		"source": "nfss-font-id", "font_id": int64(1), "font_name": "LMRoman10-Regular",
		"size_sp": int64(655_360), "encoding": "TU", "family": "lmr", "series": "m", "shape": "n", "generic": "serif",
	}
	doc := map[string]any{
		"fonts": map[string]any{"items": []any{
			map[string]any{"font_id": int64(1), "font_name": "LMRoman10-Regular", "families": []any{"LM Roman"}, "generic": "serif"},
		}},
	}
	paper := testPaper(doc, nil)
	paper.base = 655_360
	span := testSpan(map[string]any{"type": "text", "text": "Hello", "style": styleMap})
	body := paper.applySpanStyle(`<span data-kind="text">Hello</span>`, span, "", false, "")
	if strings.Contains(body, "font-family:serif;") || strings.Count(body, "font-family:") != 1 {
		t.Errorf("body span emitted duplicate font-family: %s", body)
	}
	for _, redundant := range []string{"font-weight:400", "font-style:normal", "font-variant-caps:normal", "font-size:1.000000rem"} {
		if strings.Contains(body, redundant) {
			t.Errorf("body span emitted redundant %s: %s", redundant, body)
		}
	}
	paper.inHeading = true
	heading := paper.applySpanStyle(`<span data-kind="text">Hello</span>`, span, "", false, "")
	if strings.Count(heading, "font-family:") != 1 || !strings.Contains(heading, "font-weight:400") {
		t.Errorf("heading span should keep explicit weight without duplicate font-family: %s", heading)
	}
}

func TestHeadingFocusSkipsDecorationAndSeparateNumber(t *testing.T) {
	p := testPaper(map[string]any{"root": "s"}, map[string]any{
		"s":      map[string]any{"type": "section", "children": []any{"number", "title", "rule"}},
		"number": headingNode("2", "chapter"),
		"title":  headingNode("Packing", "chapter"),
		"rule":   headingNode("", "chapter"),
	})
	for _, id := range []string{"number", "title", "rule"} {
		got := p.RenderNode(id)
		if strings.Contains(got, `tabindex="-1"`) != (id == "title") {
			t.Errorf("unexpected focus target %s: %s", id, got)
		}
	}
}
