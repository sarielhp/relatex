package epub

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestConformAddsPopupFootnoteSemanticsAndStripsDebugAttrs(t *testing.T) {
	source := `<html><head><title>t</title></head><body><main>` +
		`<div id="root" data-structure="document">` +
		`<section id="s1"><h2>One</h2><p>Text<a id="ref1" data-kind="note_reference" href="#fn1" data-text-style="{&quot;font&quot;:&quot;x&quot;}">1</a>` +
		`<span data-width-sp="100" data-height-sp="200" data-depth-sp="50" data-placement="{}" data-rich-rule="{}">r</span></p>` +
		`<table data-grid-meta="{}"><tbody><tr><td data-cell-meta="{}">c</td></tr></tbody></table></section>` +
		`<section id="bib" role="doc-bibliography"><h2>References</h2><p>Entry.</p></section>` +
		`</div>` +
		`<aside id="fn1" role="doc-footnote" aria-label="Footnote 1"><p>Note. <a data-note-backref="" href="#ref1">↩</a></p></aside>` +
		`<aside id="mp1" data-note="marginpar" role="note" aria-label="Margin note"><p>Margin.</p></aside>` +
		`</main></body></html>`
	p := preparePage(source)
	out := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
	wellFormed(t, "compat", out)
	for _, want := range []string{
		`epub:type="noteref"`, `role="doc-noteref"`,
		`epub:type="footnote"`, `role="doc-footnote"`,
		`epub:type="backlink"`, `role="doc-backlink"`,
		`epub:type="bibliography"`,
		`<aside id="mp1" data-note="marginpar" role="note" aria-label="Margin note">`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	for _, unwanted := range []string{
		"data-text-style", "data-grid-meta", "data-cell-meta", "data-rich-rule",
		"data-width-sp", "data-height-sp", "data-depth-sp", "data-placement",
	} {
		if strings.Contains(out, unwanted) {
			t.Errorf("debug attribute %q was not stripped:\n%s", unwanted, out)
		}
	}
	if strings.Contains(out, `id="mp1" data-note="marginpar" role="note" aria-label="Margin note" epub:type="footnote"`) {
		t.Errorf("marginpar was mislabelled as footnote:\n%s", out)
	}
}

func TestEPUBStylesheetRespectsReaderThemes(t *testing.T) {
	css := `:root { color-scheme: dark; --bg: #1b1d22; --ink: #e9e6df; --link: #8ab4f8; --theorem: #5b8def; --theorem-bg: #202836; --proof: #6fae5c; --proof-bg: #1f2a21; --figure-bg: #fff; --muted: #a8a59e; --card: #262a31; --target: #3b3310; --focus: #8ab4f8; --ink-ff0000: #ff2b1f; font-family: Georgia, serif; color: var(--ink); background: var(--bg); }
:root[data-theme="light"] { color-scheme: light; --bg: #faf9f6; --ink: rgb(0, 0, 0); --link: #174f86; --theorem: #2f6fd6; --theorem-bg: #eef3fb; --proof: #4f9a3c; --proof-bg: #eef7ea; --figure-bg: transparent; --muted: #5c5f66; --card: #fff; --target: #fff1bd; --focus: #174f86; }
@media (prefers-color-scheme: light) { :root:not([data-theme="dark"]) { color-scheme: light; --bg: #faf9f6; --ink: rgb(0, 0, 0); } }
body { max-width: 110ch; margin: 1rem auto; padding: 0 1rem 2rem; line-height: 1.65; }
.theorem, .proof { border-left: .4rem solid var(--theorem); background: var(--theorem-bg); }
.proof { border-left-color: var(--proof); background: var(--proof-bg); }
p > span { color: red; }
.display_math { min-width: 100%; max-width: calc(100% + max(0px, 50vw - 26.5rem)); }
[data-area-fill] { color: var(--area-dark); }
:root[data-theme="light"] [data-area-fill] { color: var(--area-light); }
@media (prefers-color-scheme: light) { :root:not([data-theme="dark"]) [data-area-fill] { color: var(--area-light); } }
@media print { [data-area-fill] { color: var(--area-light); } }
:root { --ink-ff0000: #ff2b1f; }
:root[data-theme="light"] { --ink-ff0000: #e80000; }`
	got := epubStylesheet(css)
	for _, want := range []string{
		"--bg: transparent;",
		"--ink: inherit;",
		"--link: currentColor;",
		"--muted: currentColor;",
		"--focus: currentColor;",
		"--card: transparent;",
		"--target: transparent;",
		"--theorem: #2f6fd6;",
		"--theorem-bg: transparent;",
		"--proof: #4f9a3c;",
		"--proof-bg: transparent;",
		"--figure-bg: #fff;",
		"color: inherit;",
		"background: transparent;",
		"margin: 0;",
		"line-height: 1.65;",
		".theorem, .proof { border-left: .4rem solid var(--theorem); background: var(--theorem-bg); }",
		".proof { border-left-color: var(--proof); background: var(--proof-bg); }",
		"p > span { color: red; }",
		".display_math { min-width: 100%; max-width: 100%; }",
		"[data-area-fill] { color: var(--area-light) !important; }",
		":target { outline: 2px dashed currentColor;",
		".skip-link, .preview-card { background: Canvas; color: CanvasText; }",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{
		"color-scheme",
		`:root[data-theme="light"]`,
		`prefers-color-scheme: light`,
		"--area-dark",
		`max-width: 110ch`,
		"#1b1d22", "#faf9f6", "#202836", "#1f2a21", "#eef3fb", "#eef7ea",
		"#8ab4f8", "#174f86", "#a8a59e", "#5c5f66", "#3b3310", "#fff1bd", "#262a31",
	} {
		if strings.Contains(got, unwanted) {
			t.Errorf("unexpected %q in:\n%s", unwanted, got)
		}
	}
}

func TestSectionSplitAssignsLocalFootnotes(t *testing.T) {
	source := `<html><head><title>Paper</title></head><body><main>` +
		`<div id="root" data-structure="document">` +
		`<section id="s1"><h2>First</h2><p>See<a id="c1" data-kind="note_reference" href="#n1">1</a>.</p></section>` +
		`<section id="s2"><h2>Second</h2><p>No notes here.</p></section>` +
		`</div>` +
		`<aside id="n1" role="doc-footnote" aria-label="Footnote 1"><p>First note. <a data-note-backref="" href="#c1">↩</a></p></aside>` +
		`</main></body></html>`
	p := preparePage(source)
	docs, reason := splitPage(p, nil)
	if reason != "" || len(docs) != 2 {
		t.Fatalf("split into %d (%q)", len(docs), reason)
	}
	first, second := p.xhtml(docs[0]), p.xhtml(docs[1])
	if !strings.Contains(first, `<aside id="n1"`) || strings.Contains(second, `<aside id="n1"`) {
		t.Errorf("footnote was not placed in its citing section:\nfirst=%s\nsecond=%s", first, second)
	}
}

func TestPublicationMetadataIncludesAbstractDescription(t *testing.T) {
	doc := paperdoc.FromMap(map[string]any{"frontmatter": map[string]any{
		"title":    "Paper",
		"abstract": "  A concise\n  summary.  ",
		"authors":  []any{map[string]any{"name": "Ada Lovelace"}},
	}})
	p := preparePage(`<html><head><title>Paper</title></head><body><p>Body.</p></body></html>`)
	meta := publicationMetadata(doc, p, Options{})
	if meta.Description != "A concise summary." {
		t.Fatalf("Description = %q, want %q", meta.Description, "A concise summary.")
	}
}

func TestEntryHeaderRejectsOversizedName(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected entryHeader to reject filename longer than uint16")
		}
	}()
	entryHeader(entry{name: strings.Repeat("a", maxZIP16+1), data: []byte("x")}, methodStore, []byte("x"))
}

func TestConformTableScrollFocusable(t *testing.T) {
	p := preparePage(`<html><head><title>t</title></head><body><main><div class="table-scroll"><table aria-label="Results"><tr><td>1</td></tr></table></div></main></body></html>`)
	rendered := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
	wellFormed(t, "table-scroll", rendered)
	if !strings.Contains(rendered, `tabindex="0"`) || !strings.Contains(rendered, `role="group"`) || !strings.Contains(rendered, `aria-label="Results, scrollable"`) {
		t.Fatalf("expected focusable scrollable table wrapper:\n%s", rendered)
	}
}

func TestScrollFocusRespectsHiddenAncestors(t *testing.T) {
	const scroll = `<div class="table-scroll"><table><tr><td>1</td></tr></table></div>` +
		`<div class="display_math"><math><mtext>12345678901234567890123456789012345678901234567890</mtext></math></div>`
	source := `<html><head><title>t</title></head><body><main>` +
		`<div aria-hidden="true"><div aria-hidden="false">` + scroll + `</div></div>` +
		`<div hidden="">` + scroll + `</div><div aria-hidden="false">` + scroll + `</div></main></body></html>`
	p := preparePage(source)
	out := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
	wellFormed(t, "hidden scroll wrappers", out)
	hidden, visible, found := strings.Cut(out, `</div><div aria-hidden="false">`)
	if !found || strings.Contains(hidden, "tabindex") || strings.Contains(hidden, "scrollable") ||
		strings.Count(visible, `tabindex="0"`) != 2 || strings.Count(out, "<table>") != 3 {
		t.Fatalf("expected scroll controls only in the exposed sibling:\n%s", out)
	}
}

func TestNestedTableScrollKeepsCellContentsAsName(t *testing.T) {
	source := `<html><head><title>t</title></head><body><main><div class="table-scroll"><table><tr><td>` +
		`<div class="table-scroll"><table role="presentation"><tr><td>See <a href="#ref">12</a></td></tr></table></div>` +
		`</td></tr></table></div><p id="ref">Reference</p></main></body></html>`
	p := preparePage(source)
	out := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
	wellFormed(t, "nested table", out)
	if strings.Count(out, `tabindex="0"`) != 2 || strings.Count(out, `aria-label="Table, scrollable"`) != 1 ||
		!strings.Contains(out, `<td><div class="table-scroll" tabindex="0"><table`) {
		t.Fatalf("nested wrapper should scroll without renaming the cell:\n%s", out)
	}
}

// A repeated row's copy of a nested table adds no tab stop, in a cell or outside one.
func TestTableCopyScrollAddsNoTabStop(t *testing.T) {
	nested := func(identity string) string {
		return `<div class="table-scroll"><table ` + identity + `><tr><td>1</td></tr></table></div>`
	}
	source := `<html><head><title>t</title></head><body><main><div class="table-scroll"><table><tr><td>` +
		nested(`id="n"`) + `</td></tr><tr><td>` + nested(`data-repeat-of="n"`) + `</td></tr></table></div></main></body></html>`
	p := preparePage(source)
	out := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
	wellFormed(t, "table copy", out)
	if strings.Count(out, `tabindex="0"`) != 2 || !strings.Contains(out, `<td><div class="table-scroll"><table`) {
		t.Fatalf("a table copy took a tab stop:\n%s", out)
	}
}

func TestPositionedDisplayUsesPhysicalWidth(t *testing.T) {
	for _, tc := range []struct {
		width string
		focus bool
	}{
		{"674.802823pt", true},
		{"240pt", true},
		{"45.5pt", false},
		{"0pt", false},
		{"100%", false},
	} {
		p := preparePage(`<html><head><title>t</title></head><body><div class="display_math">` +
			`<span data-kind="math"><math display="block"><mpadded width="` + tc.width + `"><mi>x</mi></mpadded></math></span>` +
			`<span data-kind="text">(7)</span></div></body></html>`)
		out := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
		if strings.Contains(out, `tabindex="0"`) != tc.focus || strings.Contains(out, `aria-label="Equation (7)"`) != tc.focus {
			t.Errorf("unexpected scroll control for width %s: %s", tc.width, out)
		}
	}
}

func TestSpanningRowHeadersRemainLinkedInEPUB(t *testing.T) {
	source := `<html><head><title>t</title></head><body><main><div id="root" data-structure="document">` +
		`<div class="table-scroll"><table><thead><tr><th scope="col">Group</th><th id="label" scope="col">Value</th></tr></thead>` +
		`<tbody><tr><th id="group-a" rowspan="2" scope="row">A</th><td headers="label group-a">p</td></tr>` +
		`<tr><td headers="label group-a">q</td></tr><tr><th id="group-b" rowspan="2" scope="row">B</th>` +
		`<td headers="label group-b">r</td></tr><tr><td headers="label group-b">s</td></tr></tbody></table></div></div></main></body></html>`
	p := preparePage(source)
	out := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
	wellFormed(t, "spanning row headers", out)
	for _, id := range []string{"label", "group-a", "group-b"} {
		if strings.Count(out, `id="`+id+`"`) != 1 {
			t.Errorf("missing or repeated %s: %s", id, out)
		}
	}
	for _, id := range []string{"group-a", "group-b"} {
		if strings.Count(out, `headers="label `+id+`"`) != 2 {
			t.Errorf("wrong associations: %s", out)
		}
	}
}

func TestScrollGroupUsesTableCaption(t *testing.T) {
	for _, tc := range []struct{ attr, name string }{
		{`aria-labelledby="c"`, "Table 2. Costs &amp; time"},
		{`aria-label="Durations"`, "Durations"},
		{`aria-labelledby="absent"`, "Table"},
		{`aria-labelledby="c d"`, "Table"},
		{`aria-labelledby="blank"`, "Table"},
	} {
		p := preparePage(`<html><head><title>t</title></head><body><div class="table-scroll"><table ` + tc.attr +
			`><tr><td>A</td></tr></table></div><p id="c">Table 2.   <em>Costs</em> &amp; time</p>` +
			`<p id="d">Second</p><p id="blank"> </p></body></html>`)
		out := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
		wellFormed(t, "table scroll", out)
		if !strings.Contains(out, `role="group" aria-label="`+tc.name+`, scrollable"`) {
			t.Errorf("table %s should announce %q: %s", tc.attr, tc.name, out)
		}
	}
}

func TestScrollGroupRecognizesJoinedEquationNumber(t *testing.T) {
	for text, name := range map[string]string{"(1)": "Equation (1)", "(A.3)": "Equation (A.3)", ".": "Display formula", "and": "Display formula"} {
		p := preparePage(`<html><head><title>t</title></head><body><div class="display_math"><span data-join>` +
			`<span data-kind="math"><math><mpadded width="340pt"><mi>x</mi></mpadded></math></span>` +
			`<span data-kind="text">` + text + `</span></span></div></body></html>`)
		out := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
		if !strings.Contains(out, `role="group" aria-label="`+name+`"`) {
			t.Errorf("expected %q in %s", name, out)
		}
	}
}

func TestScrollGroupUsesSingleEquationLabel(t *testing.T) {
	const label = `<mtd intent=":equation-label"><mtext>(2b)</mtext></mtd>`
	for _, tc := range []struct{ cells, separate, name string }{
		{label, "", "Equation (2b)"},
		{label, `<span data-kind="text">(4)</span>`, "Equation (4)"},
		{label + label, "", "Display formula"},
		{`<mtd intent=":equation-label"><mtext> </mtext></mtd>`, "", "Display formula"},
		{`<mtd><mtext>(5)</mtext></mtd>`, "", "Display formula"},
	} {
		p := preparePage(`<html><head><title>t</title></head><body><div class="display_math"><span data-kind="math">` +
			`<math><mtable><mtr><mtd columnspan="4"><mi>` + strings.Repeat("x", 40) + `</mi></mtd>` + tc.cells +
			`</mtr></mtable></math></span>` + tc.separate + `</div></body></html>`)
		out := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
		if !strings.Contains(out, `role="group" aria-label="`+tc.name+`"`) {
			t.Errorf("expected %q in %s", tc.name, out)
		}
	}
}

func TestEndnoteRemainsDistinctFromFootnote(t *testing.T) {
	p := preparePage(`<html><head><title>t</title></head><body><main>` +
		`<a id="call" data-kind="note_reference" href="#end" aria-label="Endnote 7">7</a>` +
		`<aside id="end" data-note="7" data-note-kind="endnote" role="note" aria-label="Endnote 7" tabindex="-1">` +
		`<p>Comment.</p><a data-note-backref href="#call">Back</a></aside></main></body></html>`)
	out := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
	wellFormed(t, "endnote", out)
	for _, want := range []string{`epub:type="endnote"`, `epub:type="noteref"`, `epub:type="backlink"`, `aria-label="Endnote 7"`} {
		if !strings.Contains(out, want) || strings.Contains(out, "footnote") {
			t.Errorf("wanted %s for an endnote: %s", want, out)
		}
	}
}

// A citation back link is a doc-backlink backlink, like a note's.
func TestConformMarksCitationBackLinksAsBacklinks(t *testing.T) {
	source := `<html><head><title>t</title></head><body><main>` +
		`<div id="root" data-structure="document">` +
		`<p id="cite-1"><a data-citation-link="1" href="#e1">1</a></p>` +
		`<section id="bib" role="doc-bibliography"><h2>References</h2>` +
		`<p>Entry.<span data-citation-backlinks><a data-citation-backref="" role="doc-backlink" href="#cite-1" aria-label="Back to citation">↩</a></span></p>` +
		`</section></div></main></body></html>`
	p := preparePage(source)
	out := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
	wellFormed(t, "citation-backref", out)
	if !strings.Contains(out, `data-citation-backref="" role="doc-backlink" href="#cite-1" aria-label="Back to citation" epub:type="backlink"`) {
		t.Errorf("citation back link without epub:type=backlink:\n%s", out)
	}
}
