package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func referencePaper(language string) *Paper {
	nodes := map[string]any{
		"math":   map[string]any{"type": "display_math"},
		"row":    map[string]any{"type": "math_row"},
		"figure": map[string]any{"type": "figure_float"},
		"table":  map[string]any{"type": "table_float"},
		"th":     map[string]any{"type": "theorem", "semantics": map[string]any{"title": "Lemma"}, "children": []any{"thp"}},
		"thp":    map[string]any{"type": "paragraph", "children": []any{}},
		"thm":    map[string]any{"type": "theorem", "semantics": map[string]any{"title": "Theorem"}, "children": []any{"thmp"}},
		"thmp":   map[string]any{"type": "paragraph", "children": []any{}},
		"blank":  map[string]any{"type": "theorem", "semantics": map[string]any{"title": ""}, "children": []any{"blankp"}},
		"blankp": map[string]any{"type": "paragraph", "children": []any{}},
		"head":   map[string]any{"type": "heading"},
		"item":   map[string]any{"type": "list_item", "children": []any{"itemp"}},
		"itemp":  map[string]any{"type": "paragraph", "children": []any{}},
		"foot":   map[string]any{"type": "note", "number": "2", "children": []any{"fp"}},
		"fp":     map[string]any{"type": "paragraph"},
		"end":    map[string]any{"type": "note", "number": "3", "children": []any{"ep"}, "semantics": map[string]any{"note_kind": "endnote"}},
		"ep":     map[string]any{"type": "paragraph"},
		"orphan": map[string]any{"type": "paragraph", "children": []any{}},
	}
	document := map[string]any{}
	if language != "" {
		document["language"] = map[string]any{"tag": language}
	}
	return testPaper(document, nodes)
}

func referenceSpan(text, target string) map[string]any {
	return map[string]any{"type": "reference", "label": "l", "text": text, "target": target}
}

// A cross-reference is named by its target's kind and its text, unless the sentence says the
// word already or the link's text holds it (plan accessibility §7.2.2, decision 111).
func TestReferenceNames(t *testing.T) {
	rows := []struct {
		language, target, text, previous, want string
	}{
		{"en", "math", "16", "see ", "Equation 16"},
		{"en", "math", "16", "Eq. (", ""},
		{"en", "math", "16", "Equations ", ""},
		{"en", "math", "16", "", "Equation 16"},
		{"en", "row", "5", "", "Equation 5"},
		{"en", "figure", "2", "", "Figure 2"},
		{"en", "table", "3", "", "Table 3"},
		{"en", "thp", "3.2", "", "Lemma 3.2"},
		{"en", "thp", "3.2", "by ", "Lemma 3.2"},
		{"en", "thp", "3.2", "Lemma ", ""},
		{"en", "thp", "3.2", "porosity (Lemma", ""},
		{"en", "thmp", "Theorem 3.2", "", ""},
		{"en", "thp", "3.2", "§", ""},
		{"en", "head", "2", "", "Section 2"},
		{"en", "item", "1", "", "Item 1"},
		{"en", "orphan", "1", "", ""},
		{"en", "fp", "2", "Compare ", "Footnote 2"},
		{"en", "fp", "2", "Footnote ", ""},
		{"en", "ep", "3", "", "Endnote 3"},
		{"de", "ep", "3", "", ""},
		{"en", "blankp", "1", "", ""},
		{"de", "math", "16", "see ", ""},
		{"de", "head", "2", "", ""},
		{"de", "thp", "3.2", "", "Lemma 3.2"},
	}
	for _, row := range rows {
		got := referencePaper(row.language).referenceName(testSpan(referenceSpan(row.text, row.target)), row.previous)
		if got != row.want {
			t.Errorf("%s/%s after %q: %q, want %q", row.language, row.target, row.previous, got, row.want)
		}
	}
}

// A named reference keeps its text and address and gains only the name; an unnamed one keeps its
// markup as it was.
func TestReferenceMarkup(t *testing.T) {
	paper := referencePaper("en")
	named := paper.baseSpan(testSpan(referenceSpan("16", "math")))
	if !strings.Contains(named, `aria-label="Equation 16"`) || !strings.Contains(named, ">16</a>") {
		t.Errorf("named reference %s", named)
	}
	paper.previous = "Eq. ("
	plain := paper.baseSpan(testSpan(referenceSpan("16", "math")))
	want := `<a data-kind="reference" data-label="l" href="#math">16</a>`
	if plain != want {
		t.Errorf("unnamed reference %q, want %q", plain, want)
	}
}

func TestLinkedParagraphFocus(t *testing.T) {
	p := landmarkPaper()
	p.doc.Labels = map[string]*paperdoc.Label{"result": {Target: "thp", Status: "verified"}}
	p.doc.Citations = map[string]any{
		"links": []any{map[string]any{"entry": int64(1)}},
		"entries": []any{
			map[string]any{"id": int64(1), "blocks": []any{"e1", "pfp"}},
			map[string]any{"id": int64(2), "blocks": []any{"e2"}},
		},
	}
	for _, id := range []string{"thp", "pfp", "e1", "e2"} {
		got := p.RenderNode(id)
		want := id == "thp" || id == "e1"
		if strings.Contains(got, `tabindex="-1"`) != want || strings.Contains(got, `tabindex="0"`) {
			t.Errorf("unexpected keyboard target: %s", got)
		}
	}
}

func TestEquationFocusNeedsVerifiedDestination(t *testing.T) {
	for _, status := range []string{"verified", "unresolved"} {
		p := referencePaper("en")
		p.doc.Labels = map[string]*paperdoc.Label{"eq:sum": {Target: "math", Status: status}}
		got := p.RenderNode("math")
		if strings.Contains(got, `tabindex="-1"`) != (status == "verified") || strings.Contains(got, `tabindex="0"`) {
			t.Errorf("%s equation destination: %s", status, got)
		}
	}
}
