package html

import (
	"strings"
	"testing"
)

func TestCitationRepeatMarksOnlyEntryExcerpts(t *testing.T) {
	for _, tc := range []struct {
		entry, kind, shown, label string
		repeat                    bool
	}{
		{"[12] A & B", "text", "12", "Reference 12: A &amp; B", true},
		{"[12]", "text", "12", "Reference 12", false},
		{"", "text", "", "Reference k", false},
		{"authors", "text", " ", "Reference: authors", true},
		{"authors", "text", "as discussed", "", false},
		{"authors", "math", "<math></math>", "Reference: authors", true},
		{"authors", "math", "<math><mn>12</mn></math>", "12", false},
		{"authors", "math", "<math><mtext>Reference: authors</mtext></math>", "Reference: authors", false},
	} {
		p := citationPaper(tc.entry)
		p.doc.Citations["links"] = []any{map[string]any{"id": int64(3), "entry": int64(2), "number": "12"}}
		span := testSpan(map[string]any{"type": tc.kind, "text": tc.shown, "citation_link": int64(3)})
		got := p.citationSpan(`<span data-kind="`+tc.kind+`">`+tc.shown+"</span>", span)
		hasLabel := strings.Contains(got, `aria-label="`+tc.label+`"`)
		if strings.Contains(got, `data-relatex-repeat="citation-excerpt"`) != tc.repeat || hasLabel != (tc.label != "") {
			t.Errorf("entry %q, shown %q: %s", tc.entry, tc.shown, got)
		}
	}
}

func TestNestedProofRepeatRequiresMatchingEnclosingGroup(t *testing.T) {
	for _, tc := range []struct {
		kind, title string
		nested      bool
		repeat      bool
	}{
		{"proof", "", true, true}, {"proof", "", false, false},
		{"theorem", "Proof", true, true}, {"theorem", "Lemma", true, false},
	} {
		p := landmarkPaper()
		outer := p.doc.Nodes["th"]
		outer.Type = tc.kind
		outer.Semantics.Title = &tc.title
		if tc.nested {
			outer.Children = append(outer.Children, "pf")
			p.doc.Nodes["s1"].Children = []string{"h1", "th"}
		}
		got := p.RenderNode("th") + p.RenderNode("pf")
		if strings.Contains(got, `data-relatex-repeat="nested-proof"`) != tc.repeat {
			t.Errorf("%+v: %s", tc, got)
		}
	}
}

func TestBeamerRepeatRequiresTitleParagraph(t *testing.T) {
	for _, tc := range []struct {
		untitled bool
		child    string
		repeat   bool
	}{{false, "paragraph", true}, {true, "paragraph", false}, {false, "proof", false}} {
		p := blockDocument(map[string]any{"beamer_block": "example", "untitled": tc.untitled})
		p.doc.Nodes["t"].Type = tc.child
		got := p.RenderNode("b")
		if strings.Contains(got, `data-relatex-repeat="beamer-title"`) != tc.repeat {
			t.Errorf("%+v: %s", tc, got)
		}
	}
}

func TestBlankBeamerTitleKeepsLabelWithoutRepeat(t *testing.T) {
	p := blockDocument(map[string]any{"beamer_block": "block"})
	p.doc.Nodes["t"].Content = testSpans([]any{map[string]any{"type": "text", "text": "  "}})
	got := p.RenderNode("b")
	if strings.Contains(got, "data-relatex-repeat") || !strings.Contains(got, `aria-labelledby="t"`) {
		t.Errorf("blank title: %s", got)
	}
}

func TestBeamerTitleDoesNotRepeatCitationExcerpt(t *testing.T) {
	p := blockDocument(map[string]any{"beamer_block": "block"})
	title := p.doc.Nodes["t"]
	title.Content = testSpans([]any{
		map[string]any{"type": "text", "text": "Results ["},
		map[string]any{"type": "text", "text": "12", "citation_link": int64(5)},
		map[string]any{"type": "text", "text": "]"},
	})
	if got := p.blockTitleLabel("t", title); got != ` role="group" aria-label="Results [12]" data-relatex-repeat="beamer-title"` {
		t.Errorf("unexpected group name: %s", got)
	}
}
