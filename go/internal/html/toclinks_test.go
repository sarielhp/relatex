package html

import (
	"strings"
	"testing"
)

// The entries of a printed contents list had no links (papers3/0853): each leads to the one heading with its words.
func TestAContentsEntryLeadsToItsHeading(t *testing.T) {
	nodes := map[string]any{"t": paragraphNode("Contents"), "e1": paragraphNode("1 Intro 1"), "e3": paragraphNode("Proofs . . . . 5"),
		"e2": map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "2  Next steps"}, map[string]any{"type": "text", "text": " 4"}}},
		"e4": map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "3 Where"}, map[string]any{"type": "text", "text": " to go? 7"}}},
		"h5": headingNode("3 Where to go?", "section"),
		"e5": paragraphNode("4 Real Numbers 23"), "e6": paragraphNode("References 30"), "e7": paragraphNode("References 40"),
		"h6": headingNode("Chapter 4 Real Numbers", "chapter"), "h7": headingNode("References", "section"), "h8": headingNode("References", "section"),
		"h1": headingNode("1. INTRO", "section"), "h2": headingNode("2 Next steps.", "section"),
		"h3": headingNode("Proofs", "section"), "h4": headingNode("Proofs", "section"), "p": paragraphNode("1 Intro 1")}
	paper := testPaper(map[string]any{"main_block_order": []any{"t", "e1", "e2", "e3", "e4", "e5", "e6", "e7", "h1", "p", "h2", "h3", "h4", "h5", "h6", "h7", "h8"}}, nodes)
	block := func(id string) string {
		class := ""
		content, _ := paper.blockContent(id, paper.node(id), &class)
		return content
	}
	if got := block("e1"); !strings.HasPrefix(got, `<a data-contents-link href="#h1">`) || !strings.HasSuffix(got, "</a>") {
		t.Errorf("an entry with its number in one piece: %s", got)
	}
	if got := block("e2"); !strings.HasPrefix(got, `<a data-contents-link href="#h2">`) || !strings.Contains(got, "steps</span></a><span") {
		t.Errorf("an entry with a page number of its own: %s", got)
	}
	for id, target := range map[string]string{"e5": "h6", "e6": "h7", "e7": "h8"} {
		if got := block(id); !strings.HasPrefix(got, `<a data-contents-link href="#`+target+`">`) {
			t.Errorf("%s leads elsewhere: %s", id, got)
		}
	}
	if got := block("e4"); !strings.HasPrefix(got, `<a data-contents-link href="#h5">`) || !strings.HasSuffix(got, "</a>") {
		t.Errorf("an entry whose last words stand beside its number: %s", got)
	}
	for _, id := range []string{"e3", "p", "h1"} {
		if got := block(id); strings.Contains(got, "<a ") {
			t.Errorf("%s has a link: %s", id, got)
		}
	}
}

// The opening of an appendix may print no letter; the contents have it (books/0007).
func TestTheEntryOfAnAppendixWithoutItsLetter(t *testing.T) {
	for text, want := range map[string]string{"Appendix Formal type theory": "Formal type theory", "APPENDIX\nSigns": "Signs", "Appendices": "", "On an appendix": ""} {
		got := ""
		if match := bareAppendix.FindStringSubmatch(text); match != nil {
			got = match[1]
		}
		if got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}
