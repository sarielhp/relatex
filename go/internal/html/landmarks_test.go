package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// landmarkPaper is a document with a theorem, a proof and a references section whose entries
// sit in a list.
func landmarkPaper() *Paper {
	text := func(value string) []any { return []any{map[string]any{"type": "text", "text": value}} }
	nodes := map[string]any{
		"root":  map[string]any{"id": "root", "type": "document", "children": []any{"s1", "s2"}},
		"s1":    map[string]any{"id": "s1", "type": "section", "children": []any{"h1", "th", "pf"}},
		"h1":    map[string]any{"id": "h1", "type": "heading", "content": text("1 Intro"), "semantics": map[string]any{"counter": "section", "entity": int64(1)}},
		"th":    map[string]any{"id": "th", "type": "theorem", "children": []any{"thp"}, "semantics": map[string]any{"title": "Theorem"}},
		"thp":   map[string]any{"id": "thp", "type": "paragraph", "content": text("Theorem  3.2. Let x be")},
		"pf":    map[string]any{"id": "pf", "type": "proof", "children": []any{"pfp"}},
		"pfp":   map[string]any{"id": "pfp", "type": "paragraph", "content": text(" Proof. Clear.")},
		"s2":    map[string]any{"id": "s2", "type": "section", "children": []any{"h2", "list"}},
		"h2":    map[string]any{"id": "h2", "type": "heading", "content": text("References"), "semantics": map[string]any{"counter": "section", "entity": int64(2)}},
		"list":  map[string]any{"id": "list", "type": "unordered_list", "children": []any{"item1", "e2"}},
		"item1": map[string]any{"id": "item1", "type": "list_item", "children": []any{"e1"}},
		"e1":    map[string]any{"id": "e1", "type": "paragraph", "content": text("[1] A. Author")},
		"e2":    map[string]any{"id": "e2", "type": "paragraph", "content": text("[2] B. Author")},
	}
	document := map[string]any{"root": "root", "nodes": nodes, "main_block_order": []any{"h1", "thp", "pfp", "h2", "e1", "e2"},
		"citations": map[string]any{"entries": []any{map[string]any{"blocks": []any{"e1"}}, map[string]any{"blocks": []any{"e2"}}}}}
	return testPaper(document, nodes)
}

// An accessibility conversion's banner is the status notice and the contents link; a standard page's is the
// contents link alone, and a page with neither has no banner (decision 196, item 12, amendment of 2026-12-12).
func TestHeaderHoldsTheNoticeAndTheContentsLink(t *testing.T) {
	paper := landmarkPaper()
	if header := paper.pageHeader(); header != `<header><p class="page-links"><a href="#contents">Contents</a></p></header>` {
		t.Errorf("standard header %s", header)
	}
	paper.accessible = true
	if header := paper.pageHeader(); header != `<header>`+statusNotice+`<p class="page-links"><a href="#contents">Contents</a></p></header>` {
		t.Errorf("accessible header %s", header)
	}
}

// Theorems and proofs are groups named by their title and number.
func TestTheoremsAndProofsAreNamedGroups(t *testing.T) {
	page := landmarkPaper().RenderNode("root")
	for _, want := range []string{
		`<div id="th" data-structure="theorem" class="theorem" role="group" aria-label="Theorem 3.2">`,
		`<div id="pf" data-structure="proof" class="proof" role="group" aria-label="Proof">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("lacks %s:\n%s", want, page)
		}
	}
	for text, want := range map[string]string{"Lemma A.1 (Key).": "Lemma A.1", "Lemma Let x": "Lemma", "Lem 2": "Lemma", "Lemma": "Lemma",
		"Lemma 4:": "Lemma 4", "Lemma (Zorn).": "Lemma"} {
		if got := GroupName("Lemma", text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
	untitled := testNode(map[string]any{"type": "theorem", "children": []any{}})
	if attributes := landmarkPaper().groupAttributes(untitled, "theorem"); attributes != "" {
		t.Errorf("untitled theorem %q", attributes)
	}
}

// The theorem-head switch: a theorem whose head the collector saw print is named from it, past its ornament
// (papers4/1021's "▶ Lemma 2.1."), not from its first paragraph; without printed_head the paragraph names it.
func TestTheoremIsNamedByItsPrintedHead(t *testing.T) {
	paper := landmarkPaper()
	theorem := paper.doc.Nodes["th"]
	paper.doc.Nodes["thp"].Content = testSpans([]any{map[string]any{"type": "text", "text": "▶ Theorem 3.2. Let x be"}})
	if got := paper.groupAttributes(theorem, "theorem"); got != ` role="group" aria-label="Theorem"` {
		t.Errorf("derived from the paragraph: %q", got)
	}
	theorem.Semantics = testNode(map[string]any{"semantics": map[string]any{"title": "Theorem", "printed_head": "▶ Theorem 3.2."}}).Semantics
	if got := paper.groupAttributes(theorem, "theorem"); got != ` role="group" aria-label="Theorem 3.2"` {
		t.Errorf("printed head: %q", got)
	}
	theorem.Semantics = testNode(map[string]any{"semantics": map[string]any{"title": "", "printed_head": "Claim 4 (Key)."}}).Semantics
	if got := paper.groupAttributes(theorem, "theorem"); got != ` role="group" aria-label="Claim 4"` {
		t.Errorf("untitled printed head: %q", got)
	}
	// \newtheorem{point}{}: the printed head is the number alone, or the note alone; it names the group.
	for head, want := range map[string]string{"2.1.": ` role="group" aria-label="2.1"`, "Lemma.": ` role="group" aria-label="Lemma"`,
		"▶ 4.": ` role="group" aria-label="4"`, "▶ .": ""} {
		theorem.Semantics = testNode(map[string]any{"semantics": map[string]any{"title": "", "printed_head": head}}).Semantics
		if got := paper.groupAttributes(theorem, "theorem"); got != want {
			t.Errorf("printed head %q: %q, want %q", head, got, want)
		}
	}
}

// A theorem set by hand has no title; its first paragraph "Theorem 3.1 (…)" names it (decision 167
// amendment 4), and a paragraph that opens otherwise does not.
func TestTypedTheoremIsNamedByItsFirstParagraph(t *testing.T) {
	for text, want := range map[string]string{" Theorem 3.1 (Porschen, Speckenmeyer": "Theorem 3.1", "Theorem 1. (soundness) x": "Theorem 1",
		"Lemma 4: x": "Lemma 4", "Theorem A is": "", "The 3 cats": "", "Let 3 be": "", "theorem 3": "", "Theorem": ""} {
		if got := typedTitle(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// The references' section is the doc-bibliography landmark, named by its heading; a section
// holding other blocks, or entries in two sections, is not.
func TestBibliographySectionIsALandmark(t *testing.T) {
	paper := landmarkPaper()
	if page := paper.RenderNode("root"); !strings.Contains(page,
		`<section id="s2" data-structure="section" class="section" role="doc-bibliography" aria-labelledby="h2">`) {
		t.Errorf("bibliography:\n%s", page)
	}
	if !strings.Contains(paper.RenderNode("s1"), `<section id="s1" data-structure="section" class="section">`) {
		t.Error("an ordinary section became a landmark")
	}
	// Rows: the section's children, then the list's; "fl" is a float, "ad" an address paragraph.
	for _, row := range []struct {
		children, list []string
		want           string
	}{
		{[]string{"h2", "list", "ad"}, []string{"item1", "e2"}, "s2"},       // end matter after the entries
		{[]string{"h2", "fl", "list", "ad"}, []string{"item1", "e2"}, "s2"}, // a float among them
		{[]string{"h2", "ad", "list"}, []string{"item1", "e2"}, ""},         // prose before the entries
		{[]string{"h2", "list", "ad", "e2"}, []string{"item1"}, ""},         // an entry after the end matter
		{[]string{"h2", "list", "sx"}, []string{"item1", "e2"}, ""},         // a section after the entries
		{[]string{"ad", "list"}, []string{"item1", "e2"}, ""},               // no heading
	} {
		paper := landmarkPaper()
		paper.doc.Nodes["fl"] = testNode(map[string]any{"id": "fl", "type": "figure_float", "children": []any{}})
		paper.doc.Nodes["ad"] = testNode(map[string]any{"id": "ad", "type": "paragraph", "content": []any{}})
		paper.doc.Nodes["sx"] = testNode(map[string]any{"id": "sx", "type": "section", "children": []any{}})
		paper.doc.Nodes["s2"].Children = row.children
		paper.doc.Nodes["list"].Children = row.list
		if got := htmlkit.BibliographySectionOf(paper.doc); got != row.want {
			t.Errorf("%v: %q, want %q", row.children, got, row.want)
		}
	}
	split := landmarkPaper()
	split.doc.Citations = map[string]any{"entries": []any{map[string]any{"blocks": []any{"e1", "thp"}}}}
	if htmlkit.BibliographySectionOf(split.doc) != "" {
		t.Error("entries in two sections make a bibliography")
	}
	if htmlkit.BibliographySection(map[string]any{"nodes": map[string]any{}}) != "" {
		t.Error("a document without citations has a bibliography")
	}
}

// The palettes reach 4.5:1 for text and 3:1 for rules, borders and the focus ring, in both themes.
func TestPalettesMeetTheContrastWCAGAsks(t *testing.T) {
	if gaps := htmlkit.ThemeContrastGaps(pageStyle); len(gaps) != 0 {
		t.Errorf("contrast gaps %v", gaps)
	}
	weak := strings.Replace(pageStyle, "--rule: #858585;", "--rule: #cfcfcf;", 1)
	gaps := htmlkit.ThemeContrastGaps(weak)
	if len(gaps) != 2 || asMap(gaps[0])["foreground"] != "--rule" || asMap(gaps[0])["theme"] != "light" {
		t.Errorf("weak rule gaps %v", gaps)
	}
	if gaps := htmlkit.ThemeContrastGaps(""); len(gaps) != 2 {
		t.Errorf("a page without palettes %v", gaps)
	}
}

// Focus, reduced motion and forced colours are in the stylesheet, CSS only.
func TestVisualRulesAreInTheStylesheet(t *testing.T) {
	for _, want := range []string{
		"a:focus-visible, button:focus-visible, [tabindex]:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }",
		"@media (prefers-reduced-motion: reduce) { :target { animation: none;",
		"@media (forced-colors: active) {",
		// decision 113 amendment: text the author hid is not painted, so no checker measures it
		`main [aria-hidden="true"][data-kind="text"] { visibility: hidden; }`,
		`[data-kind="rule"]:not([data-color]), [data-rule], [data-rich-rule] { forced-color-adjust: none; background: CanvasText !important; }`,
	} {
		if !strings.Contains(pageStyle, want) {
			t.Errorf("stylesheet lacks %s", want)
		}
	}
	if !strings.Contains(blockStyle, "var(--alert)") {
		t.Error("the alerted block's border is not themed")
	}
	for check := range htmlkit.VisualRules {
		if missing := htmlkit.MissingVisualRules(check, pageStyle); len(missing) != 0 {
			t.Errorf("%s: the stylesheet lacks %v", check, missing)
		}
		if missing := htmlkit.MissingVisualRules(check, ""); len(missing) != len(htmlkit.VisualRules[check]) {
			t.Errorf("%s: an empty stylesheet lacks %v", check, missing)
		}
	}
}

// A note is a DPUB-ARIA footnote, not a landmark, named by its number when the number is plain.
func TestNotesAreFootnotesNotLandmarks(t *testing.T) {
	for number, want := range map[string]string{"3": `role="doc-footnote" aria-label="Footnote 3"`, "†": `aria-label="Footnote †"`, "⋆": `aria-label="Footnote ⋆"`,
		`\TextOrMath {\textasteriskcentered }{*}`: `aria-label="Footnote"`} {
		note := &paperdoc.Node{Type: "note", Number: new(number), Semantics: &paperdoc.Semantics{Kind: new("note"), NoteKind: paperdoc.NoteKindFootnote}}
		if got := noteRoleFor(note); !strings.Contains(got, want) {
			t.Errorf("%q: %s, want %s", number, got, want)
		}
	}
}

// A margin note (\marginpar) is a plain note named "Margin note", not a footnote.
func TestMarginNoteRoleIsANamedNote(t *testing.T) {
	typed := &paperdoc.Node{Type: "note", Number: new("1"), Semantics: &paperdoc.Semantics{Kind: new("note"), NoteKind: paperdoc.NoteKindMarginpar}}
	if got := noteRoleFor(typed); got != ` role="note" aria-label="Margin note"` {
		t.Errorf("typed margin note role %s", got)
	}
	legacy := &paperdoc.Node{Type: "note", Number: new("marginpar")}
	if got := noteRoleFor(legacy); got != ` role="note" aria-label="Margin note"` {
		t.Errorf("legacy margin note role %s", got)
	}
	footnote := &paperdoc.Node{Type: "note", Number: new("2")}
	if got := noteRoleFor(footnote); got != ` role="doc-footnote" aria-label="Footnote 2"` {
		t.Errorf("footnote role %s", got)
	}
}

func TestCaptionLabelPrefersTypedCaptionParts(t *testing.T) {
	capNode := &paperdoc.Node{
		Type: "float_caption",
		Semantics: &paperdoc.Semantics{
			Kind:         new("caption"),
			PrintedHead:  new("Figure 99"),
			CaptionParts: &paperdoc.CaptionParts{Head: "Figure 2", Separator: ":", Body: "Summary"},
		},
	}
	if got := captionLabel(capNode, nil); got != "Figure 2" {
		t.Errorf("captionLabel typed = %q, want Figure 2", got)
	}
	sub := &paperdoc.Node{
		Type: "float_caption",
		Semantics: &paperdoc.Semantics{
			Kind:         new("caption"),
			CaptionParts: &paperdoc.CaptionParts{Head: "(a)", Body: "Left"},
		},
	}
	if got := captionLabel(sub, nil); got != "" {
		t.Errorf("captionLabel non-letter = %q, want empty", got)
	}
}

func TestSharedNoteReturnTargets(t *testing.T) {
	note := &paperdoc.Node{Type: "note", Number: new("7"), Callsites: []paperdoc.Callsite{{ID: "mark-1"}, {ID: "mark-2"}}}
	html := landmarkPaper().noteNode("note", note)
	for _, want := range []string{
		`role="doc-footnote" aria-label="Footnote 7" tabindex="-1"`,
		`href="#mark-1" aria-label="Back to reference 1 of 2 for footnote 7" data-note-position="1"`,
		`href="#mark-2" aria-label="Back to reference 2 of 2 for footnote 7" data-note-position="2"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in %s", want, html)
		}
	}
	if strings.Contains(html, ` title="`) {
		t.Error("title repeats the accessible name as a description")
	}
	note.Callsites = note.Callsites[:1]
	note.Number = new("A")
	if got := noteReturnName(note, 0); got != "Back to the reference for footnote A" {
		t.Error(got)
	}
	note.Number = new(`\TextOrMath{*}{*}`)
	if got := noteReturnName(note, 0); got != "Back to the reference for footnote" {
		t.Error(got)
	}
	note.Number = new("marginpar")
	if got := noteReturnName(note, 0); got != "Back to the reference for margin note" {
		t.Error(got)
	}
	note.Callsites = nil
	if strings.Contains(landmarkPaper().noteNode("margin", note), "tabindex") {
		t.Error("untargeted margin note gained focus")
	}
}

func TestExplicitEndnoteNames(t *testing.T) {
	p := landmarkPaper()
	note := &paperdoc.Node{Type: "note", Number: new("7"), Callsites: []paperdoc.Callsite{{ID: "ref1"}, {ID: "ref2"}},
		Semantics: &paperdoc.Semantics{Kind: new("note"), NoteKind: paperdoc.NoteKindEndnote}}
	p.doc.Nodes["end"] = note
	mark := testSpan(map[string]any{"type": "note_reference", "text": "7", "target": "end", "callsite": "ref1"})
	ref := p.noteReferenceSpan(mark)
	if !strings.Contains(ref, `href="#end" aria-label="Endnote 7"`) || !strings.Contains(ref, `role="doc-noteref"`) {
		t.Errorf("endnote reference: %s", ref)
	}
	out := p.noteNode("end", note)
	for _, want := range []string{
		`data-note-kind="endnote" role="note" aria-label="Endnote 7" tabindex="-1"`,
		`href="#ref1" aria-label="Back to reference 1 of 2 for endnote 7"`,
		`href="#ref2" aria-label="Back to reference 2 of 2 for endnote 7"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	note.Number = new(`\notelabel`)
	if strings.Contains(noteRoleFor(note), *note.Number) || noteReturnName(note, 0) != "Back to reference 1 of 2 for endnote" {
		t.Error("raw TeX number read aloud")
	}
}
