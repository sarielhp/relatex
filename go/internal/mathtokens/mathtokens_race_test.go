package mathtokens

import (
	"sync"
	"testing"
)

// TestConcurrentMathTokens tokenizes and aligns one source in many workers, and decodes glyphs
// from the shared font tables, which are read only.
func TestConcurrentMathTokens(t *testing.T) {
	source := `E = mc^2 + \sum_{i=1}^{n} \alpha_i x_i`
	text := []rune(source)
	tokens := Tokenize(text, 0, len(text))
	clusters := []string{"E", "=", "mc2", "+", "n", "∑", "i=1", "αixi"}
	want := []string{"E", "=", "mc^2", "+", "n", `\sum`, "i=1", `\alpha_i x_i`}
	matches := Align(clusters, tokens)
	for index, match := range matches {
		if !match.OK || string(text[match.Start:match.Stop]) != want[index] {
			t.Fatalf("cluster %q = %q (ok %v), want %q", clusters[index], string(text[match.Start:match.Stop]), match.OK, want[index])
		}
	}
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 25 {
				again := Tokenize(text, 0, len(text))
				if len(again) != len(tokens) {
					t.Errorf("%d tokens, want %d", len(again), len(tokens))
					return
				}
				found := Align(clusters, again)
				for index, match := range found {
					if !match.OK || string(text[match.Start:match.Stop]) != want[index] {
						t.Errorf("cluster %q = %q, want %q", clusters[index], string(text[match.Start:match.Stop]), want[index])
						return
					}
				}
				if !Spells(again, found[0].Start, found[0].Stop, "E") {
					t.Error("Spells refused the first cluster")
					return
				}
				glyphs := []string{"α", "i", "x", "i"}
				split, ok := Split(glyphs, again, found[7].Start, found[7].Stop)
				if !ok || len(split) != len(glyphs) {
					t.Errorf("Split = %+v, %v", split, ok)
					return
				}
				if Fold("𝐱 − 1") != "x-1" {
					t.Errorf("Fold = %q", Fold("𝐱 − 1"))
					return
				}
				if Decode("cmmi10", 65, "raw") != "A" || Decode("notafont", 65, "raw") != "raw" {
					t.Error("Decode used the wrong font table")
					return
				}
				if base, variant, ok := DecodeAlphabet('𝐱'); !ok || base != "x" || variant != "bold" {
					t.Errorf("DecodeAlphabet = %q, %q, %v", base, variant, ok)
					return
				}
				if character, ok := EncodeAlphabet("x", "italic"); !ok || character != "𝑥" {
					t.Errorf("EncodeAlphabet = %q, %v", character, ok)
					return
				}
			}
		})
	}
	wait.Wait()
}

// TestMathTokenEdgeInputs: empty ranges, a lone command, a comment to the end of the source and
// glyph sequences that do not use up their tokens are refused, while an empty split succeeds.
func TestMathTokenEdgeInputs(t *testing.T) {
	if tokens := Tokenize([]rune("a + b"), 2, 2); len(tokens) != 0 {
		t.Errorf("empty range = %+v", tokens)
	}
	if tokens := Tokenize(nil, 0, 0); len(tokens) != 0 {
		t.Errorf("nil text = %+v", tokens)
	}
	if tokens := Tokenize([]rune(`\`), 0, 1); len(tokens) != 0 {
		t.Errorf("a lone backslash = %+v", tokens)
	}
	if tokens := Tokenize([]rune(`\sqrt`), 0, 5); len(tokens) != 1 || tokens[0].Glyph != "√" {
		t.Errorf("sqrt = %+v", tokens)
	}
	if tokens := Tokenize([]rune("% alpha\nb"), 0, 9); len(tokens) != 1 || tokens[0].Glyph != "b" {
		t.Errorf("comment = %+v", tokens)
	}
	if len(Align(nil, nil)) != 0 {
		t.Error("Align of nothing returned a match")
	}
	matches := Align([]string{"", "x"}, []Token{{Glyph: "x", Start: 0, Stop: 1}})
	if matches[0].OK || !matches[1].OK {
		t.Errorf("matches = %+v", matches)
	}
	if Spells(nil, 0, 0, "") {
		t.Error("Spells accepted no tokens")
	}
	if Spells([]Token{{Glyph: "x", Start: 0, Stop: 1}}, 0, 2, "x") {
		t.Error("Spells accepted a range that does not end at the token")
	}
	if _, ok := Split(nil, []Token{{Glyph: "x", Start: 0, Stop: 1}}, 0, 1); ok {
		t.Error("Split left a token unconsumed")
	}
	if split, ok := Split(nil, nil, 0, 0); !ok || len(split) != 0 {
		t.Errorf("empty Split = %+v, %v", split, ok)
	}
	if Decode("cmmi10", -1, "raw") != "raw" {
		t.Error("Decode invented a glyph for an unknown code")
	}
	if base, variant, ok := DecodeAlphabet('A'); ok || base != "A" || variant != "" {
		t.Errorf("DecodeAlphabet(A) = %q, %q, %v", base, variant, ok)
	}
	if got, ok := EncodeAlphabet("not-a-base", "bold"); ok || got != "" {
		t.Errorf("EncodeAlphabet = %q, %v", got, ok)
	}
}
