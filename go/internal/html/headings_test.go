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
	if !strings.Contains(page, `<h3 id="h1a" data-block="heading" class="heading">`) {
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

// Only an accessibility conversion's page opens with the skip link and carries the status notice; a standard
// page carries neither, and keeps main (decision 196, item 12, amendment of 2026-12-12).
func TestSkipLinkAndNoticeOnlyOnAnAccessiblePage(t *testing.T) {
	paper := landmarkPaper()
	standard := paper.Render()
	for _, absent := range []string{"Skip to main content", `class="skip-link"`, `role="status"`, "reading copy", "Reading copy."} {
		if strings.Contains(standard, absent) {
			t.Errorf("standard page carries %q", absent)
		}
	}
	if !strings.Contains(standard, `<body><header><p class="page-links">`) || !strings.Contains(standard, `<main id="main">`) {
		t.Errorf("standard page opens with %.200s", standard[strings.Index(standard, "<body>"):])
	}
	paper.accessible = true
	accessible := paper.Render()
	if !strings.Contains(accessible, "<body>"+SkipLink+"<header>"+statusNotice) {
		t.Errorf("accessible page opens with %.200s", accessible[strings.Index(accessible, "<body>"):])
	}
}
