package a11yreport

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/a11ylint"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/pdfua"
)

func reportDocument() map[string]any {
	grid := func(layout bool) map[string]any {
		return map[string]any{"type": "table_grid", "grid": map[string]any{"layout": layout, "cells": []any{}}}
	}
	return map[string]any{"language": map[string]any{"tag": "en", "source": "default"}, "frontmatter": map[string]any{"title": "Sums"},
		"assets": map[string]any{"items": map[string]any{}}, "block_order": []any{},
		"nodes": map[string]any{"t1": map[string]any{"type": "table", "content": []any{grid(false)}}, "t2": map[string]any{"type": "table",
			"content": []any{grid(false)}}, "t3": map[string]any{"type": "table", "content": []any{grid(true)}}}}
}

func openWeb() map[string]any {
	return map[string]any{"status": "measured", "claim": nil, "open_items": []any{
		map[string]any{"source": "structural", "id": "language_declared", "criterion": "3.1.1", "count": int64(1)},
		map[string]any{"source": "structural", "id": "table_headers", "criterion": "1.3.1", "count": int64(1)}},
		"structural": []any{map[string]any{"check": "table_headers", "status": "gap", "count": int64(1),
			"headers": map[string]any{"tagging": int64(1), "bold": int64(2), "layout_presumed": int64(3)}}}}
}

func taggedReport(status, pdfuaid string) ojson.Object {
	found := []pdfua.Diagnostic{{Code: "pdfua.undescribed", Message: "2 graphics", Magnitude: 2}}
	return ojson.Object{{"status", status}, {"file", "sums.pdf"}, {"diagnostics", pdfua.DiagnosticList(found)},
		{"identification", ojson.Object{{"pdfuaid", pdfuaid}}}}
}

func TestClaimsSayWhyNot(t *testing.T) {
	in := Inputs{Document: reportDocument(), Web: openWeb(), EPUB: true, Tagged: taggedReport("tagged", "withdrawn")}
	claims := Claims(in)
	for _, claim := range claims {
		if claim.Reached != "" || len(claim.Reasons) == 0 {
			t.Errorf("%s: claimed %q with reasons %v", claim.Output, claim.Reached, claim.Reasons)
		}
	}
	if reasons := strings.Join(claims[2].Reasons, "\n"); !strings.Contains(reasons, "pdfua.undescribed") {
		t.Errorf("tagged PDF reasons: %s", reasons)
	}
	in.Web = map[string]any{"status": "measured", "claim": htmlkit.WCAGClaim}
	in.Tagged = taggedReport("conforming", "kept")
	claims = Claims(in)
	if claims[0].Reached != htmlkit.WCAGClaim || claims[1].Reached != EPUBClaim || claims[2].Reached != "PDF/UA-2" {
		t.Errorf("earned claims: %+v", claims)
	}
	in.Tagged = taggedReport("conforming", "withdrawn")
	if alone := Claims(in)[2]; alone.Reached != "" || len(alone.Reasons) != 1 {
		t.Errorf("a conforming file whose identification was withdrawn: %+v", alone)
	}
	if missing := Claims(Inputs{Document: reportDocument()}); missing[0].Reached != "" || missing[2].File != "" {
		t.Errorf("nothing measured: %+v", missing)
	}
}

// A standard conversion (--accessible not given) withholds its claim in accessibility.json (author
// decision, 2026-12-12): the page says no conformance is claimed because the conversion was not run
// with --accessible, while an accessible conversion whose checks did not all run says that instead.
func TestClaimsSayNotRunWithAccessible(t *testing.T) {
	clean := map[string]any{"status": "measured", "claim": nil, "open_items": []any{}}
	standard := Claims(Inputs{Document: reportDocument(), Web: clean, EPUB: true})
	if standard[0].Reached != "" || len(standard[0].Reasons) != 1 ||
		!strings.Contains(standard[0].Reasons[0], "not run with --accessible") {
		t.Errorf("standard conversion's web claim: %+v", standard[0])
	}
	if standard[1].Reached != "" {
		t.Errorf("standard conversion's EPUB claim reached %q", standard[1].Reached)
	}
	accessible := Claims(Inputs{Document: reportDocument(), Web: clean, EPUB: true, Accessible: true})
	if len(accessible[0].Reasons) != 1 || !strings.Contains(accessible[0].Reasons[0], "not every check ran") {
		t.Errorf("accessible conversion's web claim: %+v", accessible[0])
	}
	// Open items still name what is open on either conversion.
	withGaps := Claims(Inputs{Document: reportDocument(), Web: openWeb(), EPUB: true})
	if len(withGaps[0].Reasons) == 0 || strings.Contains(strings.Join(withGaps[0].Reasons, "\n"), "not run with --accessible") {
		t.Errorf("standard conversion with open items: %+v", withGaps[0])
	}
}

// The claims name the delivered files (<stem>.epub, <stem>-tagged.pdf), not internal paths.
func TestClaimsNameTheDeliveredFiles(t *testing.T) {
	in := Inputs{Main: "sums.tex", Document: reportDocument(), Web: openWeb(), EPUB: true,
		Tagged: taggedReport("tagged", "withdrawn")}
	claims := Claims(in)
	if claims[1].File != "sums.epub" {
		t.Errorf("EPUB file = %q, want sums.epub", claims[1].File)
	}
	if claims[2].File != "sums-tagged.pdf" {
		t.Errorf("tagged PDF file = %q, want sums-tagged.pdf", claims[2].File)
	}
	page := Page(in)
	for _, want := range []string{"sums.epub", "sums-tagged.pdf"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	for _, unwanted := range []string{"the .epub beside the PDF", "pdf-ua/sums.pdf"} {
		if strings.Contains(page, unwanted) {
			t.Errorf("page names the internal file %q", unwanted)
		}
	}
	// Without a main file or a tagged report's file the stem is "paper".
	if claims := Claims(Inputs{EPUB: true}); claims[1].File != "paper.epub" || claims[2].File != "" {
		t.Errorf("unnamed paper's claims: %+v", claims)
	}
	if claims := Claims(Inputs{Main: "chapters/book.tex", Tagged: taggedReport("tagged", "withdrawn")}); claims[2].File != "sums-tagged.pdf" {
		t.Errorf("tagged file comes from its report: %+v", claims[2])
	}
}

// A caption lint item is headed as a reader reads it, not by its raw kind.
func TestCaptionKindTitleInPage(t *testing.T) {
	if got := kindTitle("caption"); got != "Captions without text" {
		t.Errorf("kindTitle(caption) = %q", got)
	}
	lint := []a11ylint.Item{{Kind: "caption", File: "sums.tex", Line: 4, Message: "the caption has no text",
		Fix: "caption text", NoteLine: 4}}
	page := Page(Inputs{Main: "sums.tex", Document: reportDocument(), Lint: lint})
	if !strings.Contains(page, "<h3>Captions without text (1)</h3>") || strings.Contains(page, "<h3>caption (1)</h3>") {
		t.Errorf("page's caption heading:\n%s", page)
	}
}

func TestProvenanceCountsTheOrigins(t *testing.T) {
	rows := ProvenanceRows(Inputs{Document: reportDocument(), Web: openWeb()})
	if rows[1].Counts["none"] != 1 {
		t.Errorf("default language counted %v", rows[1].Counts)
	}
	if tables := rows[2].Counts; tables["none"] != 1 || tables["source"] != 1 || tables["inferred"] != 2 {
		t.Errorf("tables %v (declared headers are the source, a bold first row inferred, presumed layouts no data tables)", tables)
	}
	detected := reportDocument()
	detected["language"] = map[string]any{"tag": "en", "source": "detected"}
	if rows := ProvenanceRows(Inputs{Document: detected}); rows[1].Counts["detected"] != 1 {
		t.Errorf("detected language counted %v", rows[1].Counts)
	}
	for provenance, want := range map[string]string{"": "none", "author": "sidecar", "model": "model", "reviewed": "reviewed", "sampled": "sampled",
		"source": "source", "heuristic": "inferred"} {
		if got := figureOrigin(provenance); got != want {
			t.Errorf("figureOrigin(%q) = %q, want %q", provenance, got, want)
		}
	}
}

func TestPageIsReadableWithoutScripts(t *testing.T) {
	lint := []a11ylint.Item{{Kind: "language", File: "sums.tex", Line: 1, Message: "no language <declared>",
		Fix: "babel", Suggestion: `\usepackage[english]{babel}`, NoteLine: 1}}
	page := Page(Inputs{Title: "Sums", Main: "sums.tex", Version: "0.1.53", Date: "2026-11-02", Document: reportDocument(),
		Web: openWeb(), EPUB: true, Tagged: taggedReport("tagged", "withdrawn"), Lint: lint})
	for _, want := range []string{`<html lang="en">`, "<title>Accessibility report: Sums</title>", "relatex 0.1.53 on 2026-11-02",
		"1 item from <code>relatex lint --accessibility</code>",
		"sums.tex:1", "no language &lt;declared&gt;", `\usepackage[english]{babel}`, "Not claimed", "prefers-color-scheme:dark",
		`<th scope="col">detected</th>`, "Data tables with header cells (WCAG 1.3.1)"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, "<script") {
		t.Error("the report page holds a script")
	}
	// It is self-contained: no load of a file or a script from outside the export (decision 112).
	for _, external := range []string{"src=\"http", "src='http", "href=\"http", "href='http", "src=\"//", "href=\"//"} {
		if strings.Contains(page, external) {
			t.Errorf("the report page loads an external resource: %q", external)
		}
	}
	if note := Page(Inputs{Document: reportDocument(), LintNote: "archive"}); !strings.Contains(note, "<p>archive</p>") {
		t.Error("the lint's absence is not explained")
	}
}

func TestDocumentTitleOpenItemRendered(t *testing.T) {
	web := map[string]any{"status": "measured", "claim": nil, "open_items": []any{
		map[string]any{"source": "structural", "id": "document_title", "criterion": "2.4.2", "count": int64(1)},
	}}
	page := Page(Inputs{Document: reportDocument(), Web: web, Accessible: true})
	for _, want := range []string{"Descriptive document title (WCAG 2.4.2)", "Give the document a real title", "frontmatter.unsupported"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q:\n%s", want, page)
		}
	}
}
