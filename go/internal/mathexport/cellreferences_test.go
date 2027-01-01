package mathexport

import (
	"slices"
	"strings"
	"testing"
)

func TestLinkOnlyTheMarkedTextOfOneMathBox(t *testing.T) {
	page := `<math display='block'><mrow><mn>3</mn><mtext>Using Inequality 3.</mtext></mrow></math>`
	span := map[string]any{"text": "3", "mtext": "Using Inequality 3.", "target": "cell"}
	root := ParseRaw(page)
	named := func(_, _, text string) string { return "Lemma " + text }
	links := CellReferences(root, []any{span}, named)
	want := CellReference{Box: "Using Inequality 3.", Text: "3", Target: "cell"}
	if len(links) != 1 || links[0] != want || root.String() != page {
		t.Fatalf("wrong reference or altered formula: %+v, %s", links, root.String())
	}
	// Without one exact box the link is named as any reference is.
	general := CellReference{Box: "Lemma 3", Text: "Lemma 3", Target: "cell"}
	for _, other := range []string{`<math display="block"><mtext>Using Inequality 13.</mtext></math>`, strings.Replace(page, "</mrow>", "<mtext>Using Inequality 3.</mtext></mrow>", 1)} {
		if links := CellReferences(ParseRaw(other), []any{span}, named); len(links) != 1 || links[0] != general {
			t.Error("ambiguous or different box used as the name", other, links)
		}
	}
	span["mtext"] = "3 and 3"
	if links := CellReferences(ParseRaw(`<math display="block"><mtext>3 and 3</mtext></math>`), []any{span}, named); len(links) != 1 || links[0] != general {
		t.Error("a repeated number in a single box", links)
	}
}

func TestOneLinkPerTargetAndNoneForAPage(t *testing.T) {
	root := ParseRaw(`<math display="block"><mtext>by 3 and (4), page 9</mtext></math>`)
	content := []any{map[string]any{"text": "3", "target": "a"}, map[string]any{"text": "3", "target": "a"},
		map[string]any{"text": "(4)", "target": "b"}, map[string]any{"text": "9", "target": "a", "page": "true"},
		map[string]any{"text": "9", "target": "c", "page": "true"}}
	links := CellReferences(root, content, nil)
	want := []CellReference{{Box: "3", Text: "3", Target: "a"}, {Box: "(4)", Text: "(4)", Target: "b"}}
	if !slices.Equal(links, want) {
		t.Fatalf("got %+v", links)
	}
}

// In running text a link shows its number alone, and its name keeps the kind.
func TestAnInlineFormulaLinksShort(t *testing.T) {
	named := func(_, _, text string) string {
		return map[string]string{"(4)": "Equation (4)", "A.1": "Lemma A.1"}[text]
	}
	content := []any{map[string]any{"text": "(4)", "target": "a"}, map[string]any{"text": "3", "target": "cell", "mtext": "by 3"},
		map[string]any{"text": "A.1", "target": "b"}, map[string]any{"text": "(4)", "target": "a"}, map[string]any{"text": "9", "target": "b", "page": "true"}}
	links := CellReferences(ParseRaw(`<math><mtext>by 3</mtext><mtext>(4)</mtext><mtext>A.1</mtext></math>`), content, named)
	want := []CellReference{{Box: "Equation (4)", Text: "4", Target: "a", Short: true}, {Box: "by 3", Text: "3", Target: "cell"},
		{Box: "Lemma A.1", Text: "A.1", Target: "b", Short: true}}
	if !slices.Equal(links, want) {
		t.Fatalf("got %+v", links)
	}
}

func TestReferenceNumber(t *testing.T) {
	for name, want := range map[string]string{"Equation (3)": "3", "Lemma 4.1.9": "4.1.9", "(4)": "4", "Figure 3(a)": "3(a)", "Equation (3)(a)": "(3)(a)",
		"Equations (3), (4)": "4", "()": "()", "": ""} {
		if got := referenceNumber(name); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
}
