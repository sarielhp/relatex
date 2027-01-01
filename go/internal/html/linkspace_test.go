package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestTrimLinkSpacesOnReferenceCitationAndExternalLinks(t *testing.T) {
	refPaper := referencePaper("en")
	ref := refPaper.renderSpan(testSpan(referenceSpan(" 3.2", "head")))
	wantRef := `<a data-link-trim data-kind="reference" data-label="head" aria-label="Section 3.2" href="#head"> <span data-link-text>3.2</span></a>`
	if ref != wantRef || !refPaper.trimmedLinks {
		t.Fatalf("reference link = %s (trimmedLinks=%v), want %s", ref, refPaper.trimmedLinks, wantRef)
	}

	nbspRef := refPaper.renderSpan(testSpan(referenceSpan("\u00a03.2 ", "head")))
	wantNBSP := `<a data-link-trim data-kind="reference" data-label="head" aria-label="Section 3.2" href="#head">` + "\u00a0" + `<span data-link-text>3.2</span> </a>`
	if nbspRef != wantNBSP {
		t.Fatalf("nbsp reference link = %q, want %q", nbspRef, wantNBSP)
	}

	const url = "https://example.org"
	extPaper := textLinkPaper(
		map[string]any{"type": "text", "text": " example page", "external_link": "e1"},
		map[string]any{"block": "b", "span": int64(0), "start": int64(0), "text": " example page", "id": "l1", "href": url},
	)
	ext := extPaper.renderSpan(extPaper.doc.Nodes["b"].Content[0])
	wantExt := `<span data-external-link-id="e1" data-kind="text"><a data-link-trim data-external-link="l1" href="` + url + `" rel="noopener noreferrer"> <span data-link-text>example page</span></a></span>`
	if ext != wantExt || !extPaper.trimmedLinks {
		t.Fatalf("external link = %s (trimmedLinks=%v), want %s", ext, extPaper.trimmedLinks, wantExt)
	}

	citePaper := citationPaper("A book.")
	cite := citePaper.renderSpan(testSpan(map[string]any{"type": "text", "text": " 1", "citation": int64(1), "citation_link": int64(3)}))
	if !strings.Contains(cite, `<a data-link-trim `) || !strings.Contains(cite, `> <span data-link-text>1</span></a>`) || !citePaper.trimmedLinks {
		t.Fatalf("citation link = %s (trimmedLinks=%v)", cite, citePaper.trimmedLinks)
	}

	// Decorated links keep text-decoration on the element carrying data-decoration.
	decPaper := referencePaper("en")
	decSpan := referenceSpan(" 3.2", "head")
	decSpan["decoration"] = "underline"
	dec := decPaper.renderSpan(testSpan(decSpan))
	if strings.Contains(dec, "data-link-trim") || decPaper.trimmedLinks {
		t.Fatalf("decorated link was trimmed: %s", dec)
	}
}

func TestTrimRunLinkPreservesDirectChildrenAndMiddleSpaces(t *testing.T) {
	p := citationPaper("Dauxois et al. (2018)")
	spans := []*paperdoc.Span{runPiece("text", " Dauxois ", 3), runPiece("text", " et al.", 3), runPiece("text", " (2018) ", 3)}
	inBlocks(p, spans)
	pieces := []string{
		`<span data-kind="text"> Dauxois </span>`,
		`<span data-kind="text"> et al.</span>`,
		`<span data-kind="text"> (2018) </span>`,
	}
	got := p.citationRunLink(spans, pieces)
	want := `<a data-citation-run data-link-trim data-citation-link="3" href="#b" id="cite-3">` +
		`<span data-link-edge data-kind="text"> <span data-link-text>Dauxois </span></span>` +
		`<span data-kind="text"> et al.</span>` +
		`<span data-link-edge data-kind="text"><span data-link-text> (2018)</span> </span></a>`
	if got != want || !p.trimmedLinks {
		t.Fatalf("citation run:\n got %s\nwant %s\ntrimmedLinks=%v", got, want, p.trimmedLinks)
	}

	rp := referencePaper("en")
	label := "head"
	target := "head"
	t1, t2 := " 5.1", "a "
	refSpans := []*paperdoc.Span{
		{Type: "reference", Label: &label, Target: &target, Text: &t1},
		{Type: "reference", Label: &label, Target: &target, Text: &t2},
	}
	refGot := rp.referenceRunLink(refSpans, []string{
		`<span data-kind="reference" data-label="head"> 5.1</span>`,
		`<span data-kind="reference" data-label="head">a </span>`,
	}, "in ")
	if !strings.Contains(refGot, `<a data-link-trim data-reference-run `) ||
		!strings.Contains(refGot, `<span data-link-edge data-kind="reference" data-label="head"> <span data-link-text>5.1</span></span>`) ||
		!strings.Contains(refGot, `<span data-link-edge data-kind="reference" data-label="head"><span data-link-text>a</span> </span>`) {
		t.Fatalf("reference run = %s", refGot)
	}
}

func TestLinkSpaceCSSOnlyWhenNeeded(t *testing.T) {
	p := citationPaper("entry")
	page := "<style>a{color:blue}</style>"
	if got := p.withCitationRunCSS(page); got != page {
		t.Fatalf("stylesheet changed without trimmed links: %s", got)
	}
	p.trimmedLinks = true
	got := p.withCitationRunCSS(page)
	for _, want := range []string{
		"a[data-link-trim] { text-decoration: none; }",
		":hover [data-link-text]",
		":focus [data-link-text]",
		"(forced-colors: active)",
		"@media print",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}

func TestTrimRunLinkLeadingBlankPiece(t *testing.T) {
	p := citationPaper("entry")
	pieces, trim := p.trimRunLink([]string{
		`<span data-kind="text"> </span>`,
		`<span data-kind="text"> Smith</span>`,
	})
	if trim != "data-link-trim" || !p.trimmedLinks {
		t.Fatalf("trim=%q trimmedLinks=%v", trim, p.trimmedLinks)
	}
	if pieces[0] != `<span data-link-edge data-kind="text"> </span>` ||
		pieces[1] != `<span data-link-edge data-kind="text"> <span data-link-text>Smith</span></span>` {
		t.Fatalf("unexpected pieces: %#v", pieces)
	}
}
