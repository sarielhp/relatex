package paperdoc

import (
	"testing"
)

func face(series, shape string) map[string]any {
	return map[string]any{"series": series, "shape": shape}
}

func text(value string, style map[string]any) map[string]any {
	return map[string]any{"type": "text", "text": value, "style": style}
}

func paragraph(content ...any) map[string]any {
	return map[string]any{"type": "paragraph", "content": content, "children": []any{}}
}

// proofDocument is a document of the given children (paragraph or list nodes) in one section.
func proofDocument(children ...map[string]any) *builder {
	b := &builder{nodes: map[string]*Node{}, identity: Identity{InputSHA256: "test"}}
	ids := []any{}
	for index, child := range children {
		id := "p" + string(rune('a'+index))
		child["id"] = id
		b.nodes[id] = NodeFromMap(child)
		ids = append(ids, id)
	}
	b.nodes["s"] = NodeFromMap(map[string]any{"id": "s", "type": "section", "children": ids})
	b.nodes["root"] = NodeFromMap(map[string]any{"id": "root", "type": "document", "children": []any{"s"}})
	return b
}

func sectionChildren(b *builder) []string {
	result := []string{}
	for _, id := range b.nodes["s"].Children {
		result = append(result, b.nodes[id].Type)
	}
	return result
}

func TestInferProofsWrapsAStyledHeadingToItsMark(t *testing.T) {
	body, bold := face("m", "n"), face("bx", "n")
	b := proofDocument(
		paragraph(text("Before.", body)),
		paragraph(text("Proof.", bold), text(" It holds.", body)),
		paragraph(text("Therefore it ends. ∎", body)),
		paragraph(text("After.", body)))
	if found := b.inferProofs("root"); found != 1 {
		t.Fatalf("found %d proofs", found)
	}
	if got := sectionChildren(b); len(got) != 3 || got[1] != "proof" {
		t.Fatalf("section children %v", got)
	}
}

func TestInferProofsNeedsTheMarkAndTheStyle(t *testing.T) {
	body, bold := face("m", "n"), face("bx", "n")
	cases := map[string]*builder{
		// "Proof of concept." in bold opens nothing without a mark.
		"no mark": proofDocument(paragraph(text("Proof of concept.", bold), text(" We built it.", body)),
			paragraph(text("It works.", body))),
		// A plain "Proof." in the body face is no heading.
		"unstyled": proofDocument(paragraph(text("Proof. It holds. ∎", body))),
		// A heading between the two ends stops the search.
		"interrupted": proofDocument(paragraph(text("Proof.", bold), text(" It holds.", body)),
			map[string]any{"type": "heading", "content": []any{}, "children": []any{}},
			paragraph(text("Done. ∎", body))),
		// A proof does not run across a run-in sectioning heading.
		"across run-in": proofDocument(paragraph(text("Proof.", bold), text(" It holds.", body)),
			runIn(paragraph(text("Remark.", bold), text(" Done. ∎", body)))),
	}
	for name, b := range cases {
		if found := b.inferProofs("root"); found != 0 {
			t.Errorf("%s: found %d proofs", name, found)
		}
	}
}

func TestInferProofsReadsAFormulaOrRuleMark(t *testing.T) {
	body, italic := face("m", "n"), face("m", "it")
	b := proofDocument(
		paragraph(text("Proof of Lemma 2:", italic), text(" Clear.", body), map[string]any{"type": "math", "node": "m1"}),
		paragraph(text("Proof.", italic), text(" Also clear.", body),
			map[string]any{"type": "rule", "width_sp": int64(4 * 65536), "height_sp": int64(4 * 65536), "depth_sp": int64(0)}))
	b.nodes["m1"] = NodeFromMap(map[string]any{"id": "m1", "type": "math", "mathml": `<math><mi mathvariant="normal">□</mi></math>`})
	if found := b.inferProofs("root"); found != 2 {
		t.Fatalf("found %d proofs", found)
	}
}

func TestInferProofsNestsAClaimProofAndReadsLooseHeadings(t *testing.T) {
	body, italic := face("m", "n"), face("m", "it")
	b := proofDocument(
		paragraph(text("Proof:", italic), text(" Outer.", body)),
		paragraph(text("Proof of Claim 1:", italic), text(" Inner. □", body)),
		map[string]any{"type": "figure_float", "content": []any{}, "children": []any{}},
		paragraph(text("This proves the lemma. □", body)),
		// A heading alone in its paragraph, a display after it.
		paragraph(text("Proof:", italic)),
		map[string]any{"type": "display_math", "content": []any{}, "children": []any{}},
		paragraph(text("Done. □", body)),
		// A cross-reference in the heading, its colon after the styled run.
		paragraph(text("Proof of Lemma ", italic), map[string]any{"type": "reference", "text": "3", "style": body},
			text(": Clear. □", body)))
	if found := b.inferProofs("root"); found != 4 {
		t.Fatalf("found %d proofs", found)
	}
	if got := sectionChildren(b); len(got) != 3 {
		t.Fatalf("section children %v", got)
	}
	outer := b.nodes[b.nodes["s"].Children[0]]
	inner := b.nodes[outer.Children[1]]
	if inner.Type != "proof" {
		t.Fatalf("inner proof not nested: %v", inner)
	}
}

// runIn marks a paragraph as opening with a run-in sectioning heading, as the reading's semantics do.
func runIn(node map[string]any) map[string]any {
	node["semantics"] = map[string]any{"kind": "heading", "runin": true, "level": int64(4), "title_spans": int64(1)}
	return node
}

func TestInferProofsReadsAParagraphUnderARunInHeading(t *testing.T) {
	body, italic := face("m", "n"), face("m", "it")
	under := paragraph(text("Proof:", italic), text(" It holds. ∎", body))
	under["semantics"] = map[string]any{"kind": "heading", "runin": true, "level": int64(2)}
	b := proofDocument(runIn(paragraph(text("1. Lemmas.", body))), under)
	if found := b.inferProofs("root"); found != 1 {
		t.Fatalf("found %d proofs", found)
	}
}

// A run-in heading that declares a proof (\paragraph{\bf Proof.}, papers4/1041) opens one.
func TestInferProofsOpensAtARunInProofHeading(t *testing.T) {
	body, bold := face("m", "n"), face("bx", "n")
	b := proofDocument(runIn(paragraph(text("Proof.", bold), text(" It holds.", body))), paragraph(text("Done. ∎", body)))
	if found := b.inferProofs("root"); found != 1 {
		t.Fatalf("found %d proofs", found)
	}
}

// The mark a hand-made proof environment prints behind a display or a list is a paragraph behind the proof.
func TestAProofTakesTheMarkBehindIt(t *testing.T) {
	body := face("m", "n")
	square := map[string]any{"type": "rule", "width_sp": int64(524288), "height_sp": int64(524288), "depth_sp": int64(0)}
	wide := map[string]any{"type": "rule", "width_sp": int64(5242880), "height_sp": int64(26214), "depth_sp": int64(0)}
	for name, test := range map[string]struct {
		last string
		next map[string]any
		want bool
	}{
		"behind a display":   {"display_math", paragraph(text(" ", body), square), true},
		"behind a list":      {"unordered_list", paragraph(text("□", body)), true},
		"behind words":       {"paragraph", paragraph(square), false},
		"with words":         {"display_math", paragraph(square, text("Next.", body)), false},
		"a dividing rule":    {"display_math", paragraph(wide), false},
		"a word":             {"display_math", paragraph(text("Next ∎", body)), false},
		"another drawn sign": {"display_math", paragraph(map[string]any{"type": "symbol", "name": "checkmark"}), false},
	} {
		b := proofDocument(map[string]any{"type": "proof", "children": []any{"end"}}, test.next)
		b.nodes["end"] = NodeFromMap(map[string]any{"id": "end", "type": test.last, "content": []any{text("words", body)}})
		if b.inferProofs("root"); (len(b.nodes["s"].Children) == 1) != test.want || (len(b.nodes["pa"].Children) == 2) != test.want {
			t.Errorf("%s: section %v, proof %v", name, b.nodes["s"].Children, b.nodes["pa"].Children)
		}
	}
}
