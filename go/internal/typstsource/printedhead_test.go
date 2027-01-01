package typstsource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/theorems"
	"github.com/sarielhp/relatex/internal/typstsource/typstmath"
)

// theoremWith is a theorem node named title whose semantics carry printed as printed_head (none when printed is nil),
// and its first paragraph of text spans.
func theoremWith(title string, printed any, spans ...string) (map[string]any, map[string]any) {
	semantics := map[string]any{"kind": "theorem", "title": title}
	if printed != nil {
		semantics["printed_head"] = printed
	}
	content := []any{}
	for _, text := range spans {
		if text == markup.Marker {
			// A formula: LIPIcs sets its "▶" ornament as one.
			content = append(content, map[string]any{"type": "math", "node": "m"})
			continue
		}
		content = append(content, map[string]any{"type": "text", "text": text})
	}
	return map[string]any{"id": "t", "type": "theorem", "semantics": semantics}, map[string]any{"id": "p", "type": "paragraph", "content": content}
}

// An unnumbered theorem whose name holds math ("Well ordering property of N."): the name's pattern cannot read the
// formula in the text, so the head is the printed span with its full stop dropped, and the theorem stays a theorem.
func TestUnnumberedTheoremNameWithMath(t *testing.T) {
	node, first := theoremWith("Well ordering property of $N$", "Well ordering property of N.",
		"Well ordering property of ", markup.Marker, ". Every set")
	node["semantics"].(map[string]any)["numbered"] = false
	mathml := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>ℕ</mi></math>`
	e := headTestExporter(map[string]*paperdoc.Node{"m": {ID: "m", Type: "math", MathML: &mathml}})
	e.ctx.Math = &typstmath.MathWriter{}
	head, ok := theorems.TheoremHead(e.ctx, core.Env{}, paperdoc.NodeFromMap(node), paperdoc.NodeFromMap(first))
	if !ok || head.Supplement() != "Well ordering property of N" || head.Number() != nil {
		t.Errorf("head = %+v, %v, want the printed name as an unnumbered supplement", head, ok)
	}
}

func headSummary(head theorems.Head, ok bool) (supplement, number string, noted bool, skip int) {
	if !ok {
		return "-", "-", false, -1
	}
	if numbered := head.Number(); numbered != nil {
		number = *numbered
	}
	return head.Supplement(), number, head.Title() != nil, head.Skip()
}

// The theorem-head switch: where the paragraph opens with the head the collector saw print, the Typst head is read in
// it (an author's note typed as body text stays in the body, papers6/1388; LIPIcs's ornament is skipped,
// papers4/1021; a head glued to its body ends where the printed one does); a head observed empty is none; a head
// the derivation reads to the same end, a head the text does not open with and a theorem without printed_head keep
// the derived head (the frozen legacy path).
func TestPrintedTheoremHead(t *testing.T) {
	for _, test := range []struct {
		name, title string
		printed     any
		spans       []string
		supplement  string
		number      string
		noted       bool
		skip        int
	}{
		{"note as body text", "Theorem", "Theorem 2", []string{"Theorem 2 (Informal version). For any x"}, "Theorem", "2", false, 10},
		{"legacy reads the note", "Theorem", nil, []string{"Theorem 2 (Informal version). For any x"}, "Theorem", "2", true, 30},
		{"ornament", "Lemma", "▶ Lemma 2.1.", []string{"▶ Lemma 2.1. Let X be"}, "Lemma", "2.1", false, 13},
		{"legacy misses the ornament", "Lemma", nil, []string{"▶ Lemma 2.1. Let X be"}, "-", "-", false, -1},
		{"glued body", "Lemma", "Lemma 12.1.1.", []string{"Lemma 12.1.1.For all x"}, "Lemma", "12.1.1", false, 13},
		{"legacy reads past the head", "Lemma", nil, []string{"Lemma 12.1.1.For all x"}, "Lemma", "12.1.1.For", false, 17},
		{"same head", "Lemma", "Lemma 3.", []string{"Lemma 3. Let"}, "Lemma", "3", false, 9},
		{"observed empty", "Lemma", "", []string{"Lemma 3. Let"}, "-", "-", false, -1},
		{"not where the text opens", "Lemma", "Lemma 4.", []string{"Lemma 3. Let"}, "Lemma", "3", false, 9},
		{"untitled", "", "Claim 5.", []string{"Claim 5. Let"}, "Claim", "5", false, 9},
		{"untitled number only", "", "2.1.", []string{"2.1. Let"}, "", "", false, 0},
		{"ornament as a formula", "Lemma", "▶ Lemma 2.1.", []string{markup.Marker, " Lemma 2.1. Let X"}, "Lemma", "2.1", false, 13},
		{"legacy misses the formula ornament", "Lemma", nil, []string{markup.Marker, " Lemma 2.1. Let X"}, "-", "-", false, -1}} {
		t.Run(test.name, func(t *testing.T) {
			e := hosted(core.DocFacts{}, &testWriter{})
			node, first := theoremWith(test.title, test.printed, test.spans...)
			supplement, number, noted, skip := headSummary(theorems.TheoremHead(e.ctx, core.Env{}, paperdoc.NodeFromMap(node), paperdoc.NodeFromMap(first)))
			if supplement != test.supplement || number != test.number || noted != test.noted || skip != test.skip {
				t.Errorf("head %q %q noted %v skip %d, want %q %q %v %d", supplement, number, noted, skip,
					test.supplement, test.number, test.noted, test.skip)
			}
		})
	}
}

// A restated theorem printed as its name and a reference to the labelled theorem ("Definition" and a reference
// printing "1.1"): the reference's own full stop does not end the head early, so the head is the printed name.
func TestRestatedHeadWithReference(t *testing.T) {
	node, first := theoremWith("Definition SetDef", "Definition 1.1.", "Definition", markup.Marker, ".", " Let x")
	node["semantics"].(map[string]any)["numbered"] = false
	e := hosted(core.DocFacts{}, &testWriter{})
	head, ok := theorems.TheoremHead(e.ctx, core.Env{}, paperdoc.NodeFromMap(node), paperdoc.NodeFromMap(first))
	if !ok || head.Supplement() != "Definition 1.1" || head.Number() != nil || head.Skip() != 13 {
		t.Errorf("head = %+v, %v, want the printed name as an unnumbered supplement", head, ok)
	}
}

// A theorem whose printed name is translated (beamer's deftranslation: "Esempio" for example "Example") has its
// head read from a paragraph that is the head alone; a body paragraph is never read as a head.
func TestTranslatedTheoremHead(t *testing.T) {
	for _, test := range []struct {
		text       string
		supplement string
		noted      bool
		ok         bool
	}{
		{"Esempio", "Esempio", false, true},
		{"Definizione (Logica)", "Definizione", true, true},
		{"Esempio uno due tre", "-", false, false},
		{"Una proposizione.", "-", false, false},
	} {
		node, first := theoremWith("Example", nil, test.text)
		e := hosted(core.DocFacts{}, &testWriter{})
		head, ok := theorems.TheoremHead(e.ctx, core.Env{}, paperdoc.NodeFromMap(node), paperdoc.NodeFromMap(first))
		supplement, _, noted, _ := headSummary(head, ok)
		if ok != test.ok || supplement != test.supplement || noted != test.noted {
			t.Errorf("%q: head = %q noted %v ok %v", test.text, supplement, noted, ok)
		}
	}
}
