package html

import (
	"strings"
	"testing"
)

func TestContentsNonEnglishLanguageScopes(t *testing.T) {
	nodes := map[string]any{
		"h1": headingNode("Anfang", "section"),
		"h2": headingNode("Mehr", "subsection"),
	}
	p := testPaper(map[string]any{"main_block_order": []any{"h1", "h2"}}, nodes)
	p.doc.Language = map[string]any{"tag": "de-AT"}

	got := p.contents()
	if !strings.Contains(got, `aria-label="Contents" tabindex="-1" lang="en"><h2>Contents</h2><ol lang="de-AT">`) {
		t.Fatalf("nav, heading, or outer ol language scope wrong: %s", got)
	}
	if n := strings.Count(got, `lang="en"`); n != 1 {
		t.Errorf("lang=en count = %d, want 1", n)
	}
	if n := strings.Count(got, `<h2>Contents</h2>`); n != 1 {
		t.Errorf("Contents h2 count = %d, want 1", n)
	}
	if n := strings.Count(got, `<ol lang="de-AT">`); n != 2 {
		t.Errorf("de-AT ol count = %d, want 2", n)
	}
	if n := strings.Count(got, `<ol>`); n != 0 {
		t.Errorf("unmarked ol count = %d, want 0", n)
	}
	if n := strings.Count(got, `<ol`); n != 2 {
		t.Errorf("total ol count = %d, want 2", n)
	}
	if n := strings.Count(got, `lang="de-AT"`); n != 2 {
		t.Errorf("de-AT count = %d, want 2", n)
	}
	if !strings.Contains(got, `</li></ol></li></ol></nav>`) {
		t.Errorf("list nesting changed: %s", got)
	}
}
