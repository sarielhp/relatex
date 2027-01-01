package epub

import (
	"strings"
	"testing"
)

const pagedPage = `<html lang="en"><head><title>Paged</title></head><body><main><div id="root" data-structure="document">` +
	`<p id="front">Title</p>` +
	`<section id="s1"><h2 id="h1">One</h2><p id="p1">First.</p><ol><li><p id="item">Item</p></li></ol></section>` +
	`<section id="s2"><h2 id="h2">Two</h2><div id="d1" class="display_math"><math><mi>x</mi></math></div>` +
	`<table><tbody><tr><td><p id="cell">c</p></td></tr></tbody></table>` +
	`<figure id="f"><figcaption>Caption</figcaption><p id="infig">drawn</p></figure></section>` +
	`</div></main></body></html>`

func TestPageMarkersAndPageList(t *testing.T) {
	p := preparePage(pagedPage)
	documents, reason := splitPage(p, nil)
	if reason != "" {
		t.Fatalf("page stays whole: %s", reason)
	}
	marks := []PageMark{{Page: 1, Label: "i", Node: "front"}, {Page: 2, Label: "1", Node: "h1"}, {Page: 3, Label: "2", Node: "item"}, {Page: 4, Label: "3", Node: "d1"}, {Page: 5, Label: "4", Node: "cell"}, {Page: 6, Label: "5", Node: "infig"},
		{Page: 7, Label: "6", Node: "missing"}, {Page: 8, Node: "infig"}, {Page: 9, Label: "7"}}
	pages, _ := markPages(documents, marks)
	// Every mark is listed (decision 130): the absent block's goes with the next mark, the page
	// after the text at its end.
	if len(pages) != 9 {
		t.Fatalf("listed %d pages, want 9: %v", len(pages), pages)
	}
	if pages[0] != (pageEntry{"i", "index.xhtml#page-1"}) || pages[1] != (pageEntry{"1", "section-1.xhtml#page-2"}) ||
		pages[6] != (pageEntry{"6", "section-2.xhtml#page-7"}) || pages[7] != (pageEntry{"8", "section-2.xhtml#page-8"}) ||
		pages[8] != (pageEntry{"7", "section-2.xhtml#page-9"}) {
		t.Errorf("entries %v", pages)
	}
	var text []string
	for _, document := range documents {
		text = append(text, p.xhtml(document))
	}
	marker := func(page, label string) string {
		return `<span id="page-` + page + `" epub:type="pagebreak" role="doc-pagebreak" aria-label="` + label + `"></span>`
	}
	for _, want := range []string{
		marker("1", "i") + `<p id="front">`,                     // a paragraph of the document element
		marker("2", "1") + `<h1 id="h1" data-split-levels="1">`, // before a heading, never inside it
		`<li>` + marker("3", "2") + `<p id="item">`,             // inside a list item, not between list items
		marker("4", "3") + `<div id="d1"`,                       // before a display
		`<td>` + marker("5", "4") + `<p id="cell">`,
		marker("6", "5") + marker("7", "6") + marker("8", "8") + `<figure id="f">`, // before the figure, whose caption stays first
		`</figure>` + marker("9", "7") + `</section>`,                              // after the text
	} {
		if !strings.Contains(strings.Join(text, "\n"), want) {
			t.Errorf("missing %q in\n%s", want, strings.Join(text, "\n"))
		}
	}
	for index, document := range text {
		wellFormed(t, documents[index].name, document)
	}
	nav := navigation(p, documents, pages, p.title())
	wellFormed(t, "nav", nav)
	if !strings.Contains(nav, `<nav epub:type="page-list" role="doc-pagelist" id="page-list" hidden="hidden"><h2>Pages</h2><ol>`+
		`<li><a href="index.xhtml#page-1">i</a></li><li><a href="section-1.xhtml#page-2">1</a></li>`) {
		t.Errorf("page list:\n%s", nav)
	}
	if strings.Contains(navigation(p, documents, nil, p.title()), "page-list") {
		t.Error("a page list without marks")
	}
}

// A mark that begins inside a paragraph's text stands inline before that word (decision 094
// item 1 as amended 2026-12-10); a mark whose word is not there, or stands in a link or a
// heading, keeps the block marker before the element.
func TestPageMarkerInlineAtTheWord(t *testing.T) {
	p := preparePage(`<html><head><title>t</title></head><body>` +
		`<h2 id="head">Head word</h2>` +
		`<p id="para">Alpha beta <em>gamma delta</em> epsilon zeta.</p>` +
		`<p id="linkpara">one <a href="#x">two three</a> four.</p>` +
		`<p id="mark">structures<a href="#n"> 15</a>.</p>` +
		`<p id="sign">before <em>it</em>, (<b>a</b>) after</p></body></html>`)
	documents := []contentDocument{{name: FirstDocument, body: p.body.Children}}
	marks := []PageMark{
		{Page: 2, Label: "2", Node: "para", TextOffset: 17, Word: "delta"},
		{Page: 3, Label: "3", Node: "linkpara", TextOffset: 8, Word: "three"},
		{Page: 4, Label: "4", Node: "para", TextOffset: 17, Word: "omega"},
		{Page: 5, Label: "5", Node: "head", TextOffset: 5, Word: "word"},
		{Page: 6, Label: "6", Node: "mark", TextOffset: 11, Word: "15."},
		{Page: 7, Label: "7", Node: "sign", TextOffset: 7, Word: "it,"},
		{Page: 8, Label: "8", Node: "sign", TextOffset: 11, Word: "(a)"},
	}
	pages, _ := markPages(documents, marks)
	if len(pages) != 7 {
		t.Fatalf("entries %v", pages)
	}
	text := p.xhtml(documents[0])
	span := func(page string) string {
		return `<span id="page-` + page + `" epub:type="pagebreak" role="doc-pagebreak" aria-label="` + page + `"></span>`
	}
	for _, want := range []string{
		`<em>gamma ` + span("2") + `delta</em>`,            // inline before the word, in its emphasis
		span("3") + `<p id="linkpara">`,                    // inside a link: the block marker instead
		span("4") + `<p id="para">`,                        // the word is not at the offset: the block marker
		span("5") + `<h2 id="head">`,                       // a heading keeps the block marker
		`structures` + span("6") + `<a href="#n"> 15</a>`,  // a link that begins the page: before it
		`<em>` + span("7") + `it</em>, `,                   // the comma after it is part of the word
		span("8") + `(<b>a</b>) after`,                     // a word of three elements
		`Alpha beta <em>gamma ` + span("2") + `delta</em>`, // the text itself is unchanged
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	wellFormed(t, documents[0].name, text)
}

// Several pages begin in one paragraph (papers5/1402): page 2 inline at its word, page 3 at
// the formula in it (Before names the formula's element; the following word is recorded too),
// page 4 inline again at the word after the formula. Each marker stands where its page begins,
// in page order — page 3's immediately before the formula, not before the paragraph (ahead of
// page 2) and not at its end (after page 3's own words).
func TestPageMarkerOrderInOneBlock(t *testing.T) {
	p := preparePage(`<html><head><title>t</title></head><body>` +
		`<p id="para">Alpha beta <math id="f1"><mi>x</mi></math> gamma delta epsilon.</p></body></html>`)
	documents := []contentDocument{{name: FirstDocument, body: p.body.Children}}
	marks := []PageMark{
		{Page: 1, Label: "1", Node: "para"},
		{Page: 2, Label: "2", Node: "para", TextOffset: 6, Word: "beta"},
		{Page: 3, Label: "3", Node: "para", TextOffset: 12, Word: "gamma", Before: "f1"},
		{Page: 4, Label: "4", Node: "para", TextOffset: 18, Word: "delta"},
	}
	pages, _ := markPages(documents, marks)
	if len(pages) != 4 {
		t.Fatalf("entries %v", pages)
	}
	text := p.xhtml(documents[0])
	span := func(page string) string {
		return `<span id="page-` + page + `" epub:type="pagebreak" role="doc-pagebreak" aria-label="` + page + `"></span>`
	}
	for _, want := range []string{
		span("1") + `<p id="para">Alpha ` + span("2") + `beta ` + span("3") + `<math id="f1" xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi></math> gamma ` + span("4") + `delta epsilon.</p>`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	at := []int{}
	for _, page := range []string{"1", "2", "3", "4"} {
		at = append(at, strings.Index(text, `id="page-`+page+`"`))
	}
	for index := 1; index < len(at); index++ {
		if at[index] <= at[index-1] {
			t.Errorf("markers out of order at %v in\n%s", at, text)
		}
	}
	wellFormed(t, documents[0].name, text)
}

// A page of floats is declared where the paragraph that runs over it goes on ahead of its marker, not where the float stands in the section
// before the paragraph: the page list is in order there (papers5/1553).
func TestAPageOfFloatsIsDeclaredOnlyOutOfOrder(t *testing.T) {
	const paragraph, float = `<p id="para">Alpha beta gamma.</p>`, `<figure id="float"><img alt="a" src="a.png"/></figure>`
	for body, want := range map[string]int{paragraph + float: 1, float + paragraph: 0} {
		p := preparePage(`<html><head><title>t</title></head><body>` + body + `</body></html>`)
		_, declared := markPages([]contentDocument{{name: FirstDocument, body: p.body.Children}}, []PageMark{
			{Page: 1, Label: "1", Node: "para"},
			{Page: 2, Label: "2", Node: "float", Float: true},
			{Page: 3, Label: "3", Node: "para", TextOffset: 6, Word: "beta", Inside: "para"},
		})
		if len(declared) != want {
			t.Errorf("%s: declared %v", body, declared)
		}
	}
}

// A page beginning at a descendant element that is not in its block (no such element) has no
// established place: it keeps the block marker before the block, ahead of an earlier page's
// inline marker — an inversion the page-list check reports — and is never moved to the block's
// end, after its own page's words.
func TestPageMarkerBeforeUnknownElementKeepsBlockMarker(t *testing.T) {
	p := preparePage(`<html><head><title>t</title></head><body>` +
		`<p id="para">Alpha beta gamma delta epsilon.</p></body></html>`)
	documents := []contentDocument{{name: FirstDocument, body: p.body.Children}}
	marks := []PageMark{
		{Page: 1, Label: "1", Node: "para", TextOffset: 6, Word: "beta"},
		{Page: 2, Label: "2", Node: "para", TextOffset: 17, Word: "delta", Before: "missing"},
	}
	pages, _ := markPages(documents, marks)
	if len(pages) != 2 {
		t.Fatalf("entries %v", pages)
	}
	text := p.xhtml(documents[0])
	span := func(page string) string {
		return `<span id="page-` + page + `" epub:type="pagebreak" role="doc-pagebreak" aria-label="` + page + `"></span>`
	}
	for _, want := range []string{
		span("2") + `<p id="para">Alpha ` + span("1") + `beta gamma delta epsilon.</p>`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, `epsilon.`+span("2")) {
		t.Errorf("marker moved to the block's end:\n%s", text)
	}
	wellFormed(t, documents[0].name, text)
}

func TestMarkerIDsAvoidTheDocumentsIDs(t *testing.T) {
	p := preparePage(`<html><head><title>t</title></head><body><p id="page-1">a</p><p id="b">b</p></body></html>`)
	documents := []contentDocument{{name: FirstDocument, body: p.body.Children}}
	pages, _ := markPages(documents, []PageMark{{Page: 1, Label: "1", Node: "b"}})
	if len(pages) != 1 || pages[0].href != "index.xhtml#page-1-2" {
		t.Errorf("entries %v", pages)
	}
}
