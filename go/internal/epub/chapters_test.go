package epub

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A book is packaged as its split (decision 081): the front matter, then one document per chapter
// named as the chapter file is; --split none keeps the division by top-level sections.
func TestSplitBookByChapters(t *testing.T) {
	document := paperdoc.FromMap(map[string]any{"main_block_order": []any{"h1", "h2"}, "nodes": map[string]any{
		"h1": map[string]any{"type": "heading", "semantics": map[string]any{"counter": "chapter"}},
		"h2": map[string]any{"type": "heading", "semantics": map[string]any{"counter": "chapter"}}}})
	const external = `<a href="https://example.org/guide.xhtml#contents">Other book</a>`
	const relative = `<a href="manual.xhtml#contents">Manual</a>`
	p := preparePage(strings.Replace(samplePage, "See ", external+relative+"See ", 1))
	documents, reason, chapters := splitBookPage(p, document, "chapters")
	names := []string{}
	for _, d := range documents {
		names = append(names, d.name)
	}
	if !chapters || reason != "" || strings.Join(names, " ") != "index.xhtml one.xhtml y.xhtml" {
		t.Fatalf("documents %v, reason %q, chapters %v", names, reason, chapters)
	}
	text := p.xhtml(documents[1])
	wellFormed(t, documents[1].name, text)
	for _, want := range []string{external, relative, `<title>One — A &amp; B</title>`, `<h1 id="h1" data-split-levels="1">One</h1>`,
		`<a href="y.xhtml#p2">two</a>`, `data-split-continued="root"`} {
		if !strings.Contains(text, want) {
			t.Errorf("chapter lacks %q:\n%s", want, text)
		}
	}
	last := p.xhtml(documents[2])
	if !strings.Contains(p.xhtml(documents[0]), `<aside id="note"`) || strings.Contains(last, `<nav id="contents"`) {
		t.Errorf("expected local note in front doc and no duplicate contents nav in last doc:\n%s", last)
	}
	if !strings.Contains(last, `<title>y — A &amp; B</title>`) || !strings.Contains(last, `<h1 id="h2" data-split-levels="1">`) {
		t.Errorf("last chapter lacks promoted title/h1:\n%s", last)
	}
	if !strings.Contains(p.xhtml(documents[0]), `href="nav.xhtml#toc"`) {
		t.Errorf("contents link was not redirected to nav.xhtml#toc:\n%s", p.xhtml(documents[0]))
	}
	// Each chapter file holds its own pages' markers; the page list links across the files, and the
	// page after the text ends the last chapter (decision 130).
	pages, _ := markPages(documents, []PageMark{{Page: 1, Label: "i", Node: "front"}, {Page: 2, Label: "1", Node: "p1"}, {Page: 3, Label: "2", Node: "p2"}, {Page: 4, Label: "3"}})
	hrefs := []string{}
	for _, entry := range pages {
		hrefs = append(hrefs, entry.href)
	}
	if strings.Join(hrefs, " ") != "index.xhtml#page-1 one.xhtml#page-2 y.xhtml#page-3 y.xhtml#page-4" {
		t.Errorf("page list %v", hrefs)
	}
	for index, want := range []string{`aria-label="i"></span><p id="front">`, `aria-label="1"></span><p id="p1">`, `aria-label="3"></span>`} {
		if !strings.Contains(p.xhtml(documents[index]), want) {
			t.Errorf("%s lacks %q:\n%s", documents[index].name, want, p.xhtml(documents[index]))
		}
	}
	documents, _, chapters = splitBookPage(preparePage(samplePage), document, "none")
	if chapters || documents[1].name != "section-1.xhtml" {
		t.Errorf("--split none packaged chapters")
	}
}

func TestJoinedHeadingDestination(t *testing.T) {
	const external = `<a href="other.xhtml#h1">Elsewhere</a>`
	input := strings.NewReplacer(
		`<h2 id="h1">One</h2>`, `<h2 id="h1">1</h2> <hr role="doc-pagebreak"/><h2 id="name" tabindex="-1">Maps</h2>`,
		`href="#h1">One`, `href="#h1">1 Maps`,
		`See `, external+`<a href="#h1">Here</a> See `,
		`Back to `, `<a href="#h1">Earlier</a> Back to `,
	).Replace(samplePage)
	p := preparePage(input)
	docs, reason := splitPage(p, nil)
	if reason != "" || len(docs) != 3 {
		t.Fatalf("documents %d, reason %q", len(docs), reason)
	}
	nav := navigation(p, docs, nil, p.title())
	first, second := p.xhtml(docs[1]), p.xhtml(docs[2])
	for _, check := range []struct{ page, want string }{
		{nav, `id="toc" tabindex="-1"`},
		{nav, `href="section-1.xhtml#name">1 Maps</a>`},
		{first, `id="h1" aria-hidden="true" data-split-number=""`},
		{first, `id="name" tabindex="-1" aria-label="1 Maps"`},
		{first, `href="#name">Here</a>`},
		{first, external},
		{second, `href="section-1.xhtml#name">Earlier</a>`},
	} {
		if !strings.Contains(check.page, check.want) {
			t.Errorf("missing %s", check.want)
		}
	}
}
