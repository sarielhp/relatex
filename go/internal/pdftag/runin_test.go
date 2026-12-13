package pdftag

import (
	"testing"

	"github.com/sarielhp/relatex/internal/glyphowner"
)

// A run-in heading's title is an H one level below the last heading, before its paragraph's P; the
// owners' title glyphs go to the title's leaf and the paragraph's other glyphs to the body's.
func TestRuninTitleIsAHeadingBeforeItsParagraph(t *testing.T) {
	paragraph := node{ID: "p", Type: "paragraph", Content: []contentItem{{Type: "text"}, {Type: "text"}}}
	paragraph.Semantics.Runin, paragraph.Semantics.TitleSpans, paragraph.Semantics.Level = true, 1, 4
	heading := node{ID: "h", Type: "heading"}
	heading.Semantics.Level = 1
	plain := node{ID: "q", Type: "paragraph", Content: []contentItem{{Type: "text"}}}
	doc := &document{Root: "d", Nodes: map[string]node{
		"d": {ID: "d", Type: "document", Children: []string{"h", "p", "q"}}, "h": heading, "p": paragraph, "q": plain}}
	b := newBuilder(doc)
	root := b.build("d")[0]
	roles := []string{}
	for _, kid := range root.kids {
		roles = append(roles, kid.role)
	}
	if len(roles) != 4 || roles[0] != "H1" || roles[1] != "H2" || roles[2] != "P" || roles[3] != "P" {
		t.Fatalf("roles %v", roles)
	}
	for owner, want := range map[string]string{"p#title": "p#r0", "p": "p#r1", "q": "q", "q#title": "q", "x": "x"} {
		if got := b.titleLeaf(owner); got != want {
			t.Errorf("%s: %s, want %s", owner, got, want)
		}
	}
}

// A run-in paragraph whose glyphs the owners give the bare paragraph (papers6 0485, 0584: the
// export names no #title leaf) is a cut block: its title run is a text run, and its glyphs are
// left open for shareRuns to share between the title's H and the body's P. A #title owner, a
// title alone and a plain paragraph stay as titleLeaf leaves them.
func TestRuninBareOwnerLeavesGlyphsToTheBlock(t *testing.T) {
	paragraph := node{ID: "p", Type: "paragraph", Content: []contentItem{{Type: "text"}, {Type: "text"}}}
	paragraph.Semantics.Runin, paragraph.Semantics.TitleSpans = true, 1
	alone := node{ID: "a", Type: "paragraph", Content: []contentItem{{Type: "text"}}}
	alone.Semantics.Runin, alone.Semantics.TitleSpans = true, 1
	plain := node{ID: "q", Type: "paragraph", Content: []contentItem{{Type: "text"}}}
	doc := &document{Root: "d", Nodes: map[string]node{
		"d": {ID: "d", Type: "document", Children: []string{"p", "a", "q"}}, "p": paragraph, "a": alone, "q": plain}}
	b := newBuilder(doc)
	b.build("d")
	for owner, want := range map[string]string{"p": "p", "p#title": "", "p#r0": "", "a": "", "q": "", "x": ""} {
		if got := b.bareTitleBlock(owner); got != want {
			t.Errorf("bareTitleBlock(%q) = %q, want %q", owner, got, want)
		}
	}
	if got := b.textRuns["p"]; len(got) != 2 || got[0] != "p#r0" || got[1] != "p#r1" {
		t.Errorf("textRuns[p] = %v, want [p#r0 p#r1]", got)
	}
	// Only the bare block's title joins the text runs: a title alone (one H, no body) and a plain
	// paragraph are no cut blocks and get none.
	if got := b.textRuns["a"]; len(got) != 0 {
		t.Errorf("textRuns[a] = %v, want none for a title alone", got)
	}
	if got := b.textRuns["q"]; len(got) != 0 {
		t.Errorf("textRuns[q] = %v, want none for a plain paragraph", got)
	}
	if b.cutBlock["p#r0"] != "p" || b.cutBlock["p#r1"] != "p" {
		t.Errorf("cutBlock = %v, want both runs cut at p", b.cutBlock)
	}
	owners := &glyphowner.Owners{Leaves: []string{"p", "p#title", "a"},
		Pages: []glyphowner.Page{{Number: 1, Text: []string{"A", "A", "A"}, Leaf: []int{1, 2, 3}}}}
	tagger := &tagger{builder: b}
	// The title alone (a) is no bare block: its glyph is decided to its sole H leaf, not left
	// open for shareRuns.
	for index, want := range []struct {
		leaf string
		node string
		ok   bool
	}{{"", "p", false}, {"p#r0", "p#r0", true}, {"a", "a", true}} {
		leaf, decided, node := tagger.ownerLeaf(owners, owners.Pages[0], map[int]int{index: index}, index, &OwnerCheck{})
		if leaf != want.leaf || decided != want.ok || node != want.node {
			t.Errorf("ownerLeaf(%d) = (%q, %v, %q), want (%q, %v, %q)", index, leaf, decided, node, want.leaf, want.ok, want.node)
		}
	}
}

// A paragraph that is all title is one H.
func TestRuninTitleAlone(t *testing.T) {
	paragraph := node{ID: "p", Type: "paragraph", Content: []contentItem{{Type: "text"}}}
	paragraph.Semantics.Runin, paragraph.Semantics.TitleSpans = true, 1
	runs := splitRuns(paragraph)
	if len(runs) != 1 || !runs[0].title || runID(paragraph, len(runs), 0) != "p" {
		t.Fatalf("runs %v", runs)
	}
}
