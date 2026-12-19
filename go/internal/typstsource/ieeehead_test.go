package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/theorems"
)

// IEEEtran prints its section heading in Roman numerals and the section prefix of an
// unlabelled Example in decimal. Its example counter restarts in section II.
func TestSectionRelativeBodyTextTheorem(t *testing.T) {
	heading := func(id, number string) map[string]any {
		return map[string]any{"id": id, "type": "heading", "content": []any{text(number + ". Model")},
			"semantics": map[string]any{"kind": "heading", "level": 1, "printed_number": number}}
	}
	example := func(id string) map[string]any {
		return map[string]any{"id": id, "type": "theorem", "children": []any{id + "-body"},
			"semantics": map[string]any{"kind": "theorem", "title": "Example", "environment": "example",
				"numbered": true, "counter_register": 17, "printed_head": ""}}
	}
	for _, test := range []struct {
		number string
		want   string
	}{
		{"2.1", "#example[Keep this sentence.]"},
		{"1.1", "Example 1.1: Keep this sentence."}, // wrong section
		{"2.2", "Example 2.2: Keep this sentence."}, // wrong ordinal
	} {
		t.Run(test.number, func(t *testing.T) {
			top := []map[string]any{heading("h1", "I"), example("first"), heading("h2", "II"), example("second")}
			extra := []map[string]any{
				{"id": "first-body", "type": "paragraph", "content": []any{text("Example 1.1: Earlier sentence.")}},
				{"id": "second-body", "type": "paragraph", "content": []any{text("Example " + test.number + ": Keep this sentence.")}},
			}
			out, _ := renderTest(t, testDocument(top, extra, nil))
			const definition = `ltd-theorem("ltd-thm-17", [Example], numbering: n => numbering("1", counter(heading).get().first()) + "." + numbering("1", n)`
			if !strings.Contains(out, definition) {
				t.Errorf("missing section-relative example numbering in:\n%s", out)
			}
			if !strings.Contains(out, test.want) || strings.Count(out, "Keep this sentence.") != 1 {
				t.Errorf("want %q with the body printed once, got:\n%s", test.want, out)
			}
		})
	}
}

// IEEEtran sets \item[] and prints "Theorem 1:" as body text, so the collector's head is empty: the head is read from
// the opening when it spells the theorem's name and its observed number, and never otherwise.
func TestBodyTextTheoremHead(t *testing.T) {
	for _, test := range []struct {
		name, text, supplement, number string
		ok                             bool
	}{
		{"name, number and colon", "Theorem 1: Every set", "Theorem", "1", true},
		{"compsoc full stop", "Theorem 1. Every set", "Theorem", "1", true},
		{"another number", "Theorem 2: Every set", "", "", false},
		{"plain opening", "Every bounded sequence", "", "", false},
		{"no punctuation", "Theorem 1 holds for every set", "", "", false},
	} {
		node, first := theoremWith("Theorem", "", test.text)
		e := hosted(core.DocFacts{Document: &paperdoc.Document{Labels: map[string]*paperdoc.Label{"k": {Number: new("1")}}}, Nodes: map[string]*paperdoc.Node{"t": paperdoc.NodeFromMap(node), "p": paperdoc.NodeFromMap(first)}},
			seeded(&testWriter{}, core.LabelState{ByTarget: map[string][]string{"t": {"k"}}}))
		head, ok := theorems.TheoremHead(e.ctx, core.Env{}, e.ctx.Doc.Nodes["t"], e.ctx.Doc.Nodes["p"])
		supplement, number, _, _ := headSummary(head, ok)
		if ok != test.ok || (ok && (supplement != test.supplement || number != test.number)) {
			t.Errorf("%s: head = %q %q %v, want %q %q %v", test.name, supplement, number, ok, test.supplement, test.number, test.ok)
		}
	}
}
