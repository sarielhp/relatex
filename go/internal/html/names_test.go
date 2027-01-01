package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/htmlkit"
)

// An external link's name is the text its formula shows, else its target as written; an e-mail
// address drops its scheme.
func TestLinkNameIsTheShownTextOrTheTarget(t *testing.T) {
	empty := `<span data-kind="math"><math id='m'></math></span>`
	for href, want := range map[string]string{"mailto:a@b.org": "a@b.org", "https://doi.org/10.1/x": "https://doi.org/10.1/x"} {
		if got := linkName(empty, href); got != want {
			t.Errorf("%s: %s, want %s", href, got, want)
		}
	}
	shown := `<span data-kind="math"><math id='m'><mi mathvariant='normal'>a</mi><mo>&lt;</mo>` + "\n" + `<mi>b</mi></math></span>`
	if got := linkName(shown, "https://x.org"); got != "a< b" {
		t.Errorf("shown formula named %q", got)
	}
}

// A link made of a formula or of spaces has no name of its own; text has one.
func TestNamelessSpans(t *testing.T) {
	for _, row := range []struct {
		span map[string]any
		want bool
	}{{map[string]any{"type": "math"}, true}, {map[string]any{"type": "text", "text": "  "}, true},
		{map[string]any{"type": "text", "text": "Smith"}, false}, {map[string]any{"type": "reference", "text": ""}, false}} {
		if got := nameless(testSpan(row.span)); got != row.want {
			t.Errorf("%v: %v", row.span, got)
		}
	}
}

func citationPaper(entryText string) *Paper {
	document := map[string]any{
		"citations": map[string]any{
			"calls":   []any{map[string]any{"id": int64(1), "keys": []any{"k"}, "targets": []any{int64(2)}}},
			"links":   []any{map[string]any{"id": int64(3), "entry": int64(2)}},
			"entries": []any{map[string]any{"id": int64(2), "key": "k", "blocks": []any{"b"}}},
		},
	}
	nodes := map[string]any{"b": map[string]any{"content": []any{map[string]any{"type": "text", "text": entryText}, map[string]any{"type": "math", "node": "m"}}},
		"m": map[string]any{"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow></mrow></math>`}}
	return testPaper(document, nodes)
}

// A citation link with no text of its own is named by its entry, cut at a word within 80
// characters; a link with text keeps its own name.
func TestNamelessCitationLinksNameTheirEntry(t *testing.T) {
	entry := "Smith,  J. On the proof of everything that   matters, with a title far longer than eighty characters."
	paper := citationPaper(entry)
	got := paper.citationSpan(`<span data-kind="text"> </span>`, testSpan(map[string]any{"type": "text", "text": " ", "citation": int64(1), "citation_link": int64(3)}))
	want := `aria-label="Reference: Smith, J. On the proof of everything that matters, with a title far longer than…"`
	if !strings.Contains(got, want) || !strings.HasPrefix(got, "<a ") {
		t.Errorf("nameless citation link %s", got)
	}
	named := paper.citationSpan(`<span data-kind="text">Smith</span>`, testSpan(map[string]any{"type": "text", "text": "Smith", "citation": int64(1), "citation_link": int64(3)}))
	if strings.Contains(named, "aria-label") {
		t.Errorf("named citation link %s", named)
	}
	formula := paper.citationSpan(`<span data-kind="math"><math id='m'><msup><mi></mi><mn>12</mn></msup></math></span>`,
		testSpan(map[string]any{"type": "math", "node": "m", "citation": int64(1), "citation_link": int64(3)}))
	if !strings.Contains(formula, `aria-label="12"`) {
		t.Errorf("citation formula link %s", formula)
	}
	if got := citationPaper("").entryName(map[string]any{"key": "k", "blocks": []any{"b"}}).name; got != "Reference k" {
		t.Errorf("entry without text: %s", got)
	}
}

// The raised number an entry opens with is no part of the name behind it.
func TestARaisedNumberIsNoPartOfTheName(t *testing.T) {
	document := map[string]any{"citations": map[string]any{"entries": []any{map[string]any{"id": int64(2), "key": "k", "blocks": []any{"b"}}}}}
	raised := map[string]any{"type": "text", "text": "27", "script": "super"}
	name := map[string]any{"type": "text", "text": "H. A. Haus, Fields."}
	paper := testPaper(document, map[string]any{"b": map[string]any{"content": []any{raised, name}}})
	entry := map[string]any{"key": "k", "blocks": []any{"b"}}
	if got := paper.labelledName(entry, "27").name; got != "Reference 27: H. A. Haus, Fields." {
		t.Errorf("raised number: %s", got)
	}
	paper.inHead = true
	if got := paper.labelledName(entry, "27"); got.name != "Reference 27" || got.excerpt {
		t.Errorf("in a head of a table: %v", got)
	}
	paper.inHead = false
	delete(raised, "script")
	paper = testPaper(document, map[string]any{"b": map[string]any{"content": []any{raised, name}}})
	if got := paper.entryText(entry); got != "27H. A. Haus, Fields." {
		t.Errorf("a number on the line: %s", got)
	}
}
func textLinkPaper(span map[string]any, links ...map[string]any) *Paper {
	document := map[string]any{
		"nodes":       map[string]any{"b": map[string]any{"content": []any{span}}},
		"block_order": []any{"b"},
	}
	p := testPaper(document, nil)
	p.descriptors, p.described = links, true
	return p
}

// A text link made of nothing but spaces has no accessible name (WCAG 2.4.4/4.1.2): the space
// past a formula is written as plain text; the neighbouring anchor with the same href is the
// named one. Text inside blank edges, and ordinary text, keep their anchor.
func TestBlankTextLinksAreNotAnchors(t *testing.T) {
	for _, row := range []struct {
		name     string
		text     string
		start    int64
		linkText string
		anchor   bool
	}{{"trailing space", "arXiv: 1101.0003 ", 16, " ", false},
		{"text", "here", 0, "here", true},
		{"blank edges", " x ", 0, " x ", true},
		{"silent fragment", "x\u200b\u0301", 1, "\u200b\u0301", false},
		{"visible with joiner", "می\u200cخواهم", 0, "می\u200cخواهم", true},
		{"no-break space", "\u00a0", 0, "\u00a0", false}} {
		span := map[string]any{"type": "text", "text": row.text}
		link := map[string]any{"id": "n-x", "href": "https://arxiv.org/abs/1101.0003", "text": row.linkText,
			"start": row.start, "block": "b", "span": int64(0)}
		p := textLinkPaper(span, link)
		got := p.textLinkSpan(p.doc.Nodes["b"].Content[0])
		if strings.Contains(got, "<a") != row.anchor {
			t.Errorf("%s: anchor %v: %s", row.name, row.anchor, got)
		}
		if !strings.Contains(got, htmlkit.Escape(row.text)) {
			t.Errorf("%s: text lost: %s", row.name, got)
		}
	}
}

// A math letter stands apart in a link's name: axe drops the letter from the visible text and
// compares the "1" of H₁ with the name's words.
func TestLinkNameSeparatesMathLetters(t *testing.T) {
	formula := "<math><semantics><mrow><msub><mi>𝐻</mi><mn>1</mn></msub></mrow><annotation encoding='application/x-tex'>H_1</annotation></semantics></math>"
	if got := linkName(formula, "#x"); got != "𝐻 1" {
		t.Errorf("link name %q, want %q", got, "𝐻 1")
	}
	if got := nameText("<mn>12</mn><mi>𝟏</mi>"); got != "12𝟏" {
		t.Errorf("digits stay joined: %q", got)
	}
}

// The page's formula sets a math letter apart as the name does: axe joins the link's text nodes, so
// a joined "𝓠1" would be one word that the name "𝓠 1" lacks.
func TestSpacedLettersMatchTheName(t *testing.T) {
	formula := "<math><msub><mpadded><mrow><mi>𝓠</mi></mrow></mpadded><mn>1</mn></msub><mi mathvariant='normal'>x</mi></math>"
	want := "<math><msub><mpadded><mrow> <mi>𝓠</mi> </mrow></mpadded><mn>1</mn></msub><mi mathvariant='normal'>x</mi></math>"
	if got := spacedLetters(formula); got != want {
		t.Errorf("spaced formula %q", got)
	}
	if got := nameText(formula); got != "𝓠 1x" || got != textContent(spacedLetters(formula)) {
		t.Errorf("name %q", got)
	}
}

// A formula's invisible operators stay in a link's name, so the name contains the page's text
// exactly (WCAG 2.5.3: axe compared "https" and "et al" as separate letters otherwise).
func TestLinkNameKeepsInvisibleOperators(t *testing.T) {
	formula := "<span data-kind=\"math\"><math id='m'><mi>e</mi><mo>\u2062</mo><mi>t</mi><mspace width='2pt'/><mi>a</mi></math></span>"
	want := "e\u2062ta"
	if got := linkName(formula, "https://x.org"); got != want {
		t.Errorf("link name %q, want %q", got, want)
	}
	if got := citationPaper("entry").citationName(formula, map[string]any{}).name; got != want {
		t.Errorf("citation name %q, want %q", got, want)
	}
	if got := visibleText(formula); got != "eta" {
		t.Errorf("visible text %q (headings and contents drop invisible operators)", got)
	}
}

// A citation link whose text is only its entry's label is named "Reference <label>: " and the
// entry without that label (decision 168); author-year text, a glyph and another language get none.
func TestBareLabelCitationLinksNameTheirEntry(t *testing.T) {
	paper := citationPaper("[12] Smith, J. On the proof of everything that matters, with a title far longer than eighty characters.")
	paper.doc.Citations["links"] = []any{map[string]any{"id": int64(3), "entry": int64(2), "number": "12"}}
	cite := func(text string) map[string]any {
		return map[string]any{"type": "text", "text": text, "citation": int64(1), "citation_link": int64(3)}
	}
	got := paper.citationSpan(`<span data-kind="text">12</span>`, testSpan(cite("12")))
	want := `aria-label="Reference 12: Smith, J. On the proof of everything that matters, with a title far longer than…"`
	if !strings.Contains(got, want) {
		t.Errorf("bare label %s", got)
	}
	glyph := cite("12")
	glyph["glyph_name"] = "Tumbler"
	for _, span := range []map[string]any{cite("Smith 2020"), cite("1"), glyph} {
		if got := paper.citationSpan(`<span data-kind="text">x</span>`, testSpan(span)); strings.Contains(got, "aria-label") {
			t.Errorf("%v named: %s", span, got)
		}
	}
	paper.doc.Language = map[string]any{"tag": "de"}
	if got := paper.citationSpan(`<span data-kind="text">12</span>`, testSpan(cite("12"))); strings.Contains(got, "aria-label") {
		t.Errorf("German page named %s", got)
	}
}

// The name says the label once: an entry opening with it drops it, an entry that is only the label
// leaves the name the label.
func TestWithoutLabel(t *testing.T) {
	for text, want := range map[string]string{
		"[12] Smith": "Smith", "(12) Smith": "Smith", "12. Smith": "Smith", "12 Smith": "Smith",
		"123 Smith": "123 Smith", "[12]": "", "Smith 12": "Smith 12",
	} {
		if got := withoutLabel(text, "12"); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// A linked image a table's run projection rebuilds (a new span, not the document's) still finds its link
// descriptor by the span's external link key.
func TestRebuiltLinkedImageFindsItsDescriptorByKey(t *testing.T) {
	original := map[string]any{"type": "image", "external_link": "x-1"}
	link := map[string]any{"id": "n-x", "href": "https://orcid.org/0000-0001-2345-6789", "text": "", "start": int64(0),
		"block": "b", "span": int64(0)}
	p := textLinkPaper(original, link)
	rebuilt := testSpan(map[string]any{"type": "image", "external_link": "x-1"})
	if got := p.imageExternalLinks(rebuilt); len(got) != 1 || got[0]["id"] != "n-x" {
		t.Errorf("rebuilt image links: %v", got)
	}
	if got := p.imageExternalLinks(testSpan(map[string]any{"type": "image"})); len(got) != 0 {
		t.Errorf("unlinked image has links: %v", got)
	}
}

// A control character cannot name a citation. Keep it in the rendered text while
// the link list receives either the bibliography entry or its key.
func TestInvisibleCitationUsesEntryOrKey(t *testing.T) {
	const silent = "\u200b"
	span := testSpan(map[string]any{"type": "text", "text": silent, "citation": int64(1), "citation_link": int64(3)})
	for _, test := range []struct{ entry, want string }{
		{"Smith & Lee", "Reference: Smith &amp; Lee"},
		{"\u2800", "Reference k"},
	} {
		got := citationPaper(test.entry).citationSpan(`<span data-kind="text">`+silent+`</span>`, span)
		if !strings.Contains(got, `aria-label="`+test.want+`"`) || !strings.Contains(got, silent+"</a>") {
			t.Errorf("citation with entry %q: %s", test.entry, got)
		}
	}
}
