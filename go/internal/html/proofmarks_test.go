package html

import (
	"strings"
	"testing"
)

func TestQEDFilledRendersBlackSquare(t *testing.T) {
	doc := map[string]any{
		"schema_version": "paper-0.2",
		"root":           "doc",
		"block_order":    []any{"p1", "p2", "p3", "p4"},
		"nodes": map[string]any{
			"doc": map[string]any{"id": "doc", "type": "document", "children": []any{"pf1", "pf2", "pf4"}},
			"pf1": map[string]any{
				"id": "pf1", "type": "proof", "children": []any{"p1", "pf3"},
				"semantics": map[string]any{"kind": "proof", "qed_filled": true},
			},
			"p1": map[string]any{"id": "p1", "type": "paragraph", "content": []any{
				map[string]any{"type": "text", "text": "Proof: Done."},
				map[string]any{"type": "symbol", "name": "qed"},
			}},
			// Nested proof without qed_filled must stay hollow.
			"pf3": map[string]any{"id": "pf3", "type": "proof", "children": []any{"p3"}},
			"p3": map[string]any{"id": "p3", "type": "paragraph", "content": []any{
				map[string]any{"type": "text", "text": "Proof. Inner."},
				map[string]any{"type": "symbol", "name": "qed"},
			}},
			// Hollow proof without qed_filled.
			"pf2": map[string]any{"id": "pf2", "type": "proof", "children": []any{"p2"}},
			"p2": map[string]any{"id": "p2", "type": "paragraph", "content": []any{
				map[string]any{"type": "text", "text": "Proof. Hollow."},
				map[string]any{"type": "symbol", "name": "qed"},
			}},
			// Explicit open square stays hollow even under qed_filled.
			"pf4": map[string]any{
				"id": "pf4", "type": "proof", "children": []any{"p4"},
				"semantics": map[string]any{"kind": "proof", "qed_filled": true},
			},
			"p4": map[string]any{"id": "p4", "type": "paragraph", "content": []any{
				map[string]any{"type": "text", "text": "Proof. Open."},
				map[string]any{"type": "symbol", "name": "qed_open_square"},
			}},
		},
	}
	html := testPaper(doc, nil).Render()
	if !strings.Contains(html, `Done.</span><span data-kind="symbol" data-name="qed" data-mark="filled" role="img" aria-label="End of proof">■</span>`) {
		t.Fatalf("expected filled square for pf1, got %s", html)
	}
	if !strings.Contains(html, `Inner.</span><span data-kind="symbol" data-name="qed" data-mark="drawn" role="img" aria-label="End of proof">□</span>`) {
		t.Fatalf("expected hollow square for nested pf3, got %s", html)
	}
	if !strings.Contains(html, `Hollow.</span><span data-kind="symbol" data-name="qed" data-mark="drawn" role="img" aria-label="End of proof">□</span>`) {
		t.Fatalf("expected hollow square for pf2, got %s", html)
	}
	if !strings.Contains(html, `Open.</span><span data-kind="symbol" data-name="qed_open_square" role="img" aria-label="End of proof">□</span>`) {
		t.Fatalf("expected open square for pf4, got %s", html)
	}
}

func TestQEDFilledDoesNotOverrideExplicitText(t *testing.T) {
	paper := testPaper(map[string]any{"nodes": map[string]any{}}, nil)
	paper.qedFilled = true
	got := paper.symbolSpan(testSpan(map[string]any{"type": "symbol", "name": "qed", "text": "◇"}))
	if !strings.Contains(got, `data-mark="text"`) || !strings.Contains(got, ">◇</span>") {
		t.Fatalf("expected explicit glyph text to win, got %s", got)
	}
}
