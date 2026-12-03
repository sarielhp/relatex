package frontpage

import (
	"errors"
	"math"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func TestDecorationCollectorRefusalOrder(t *testing.T) {
	glyph := map[string]any{"code": "excluded_page_decoration", "text": "a", "candidate": int64(1),
		"position": int64(1), "style": int64(2), "seq": int64(5), "source": "background", "page": int64(1)}
	records := []map[string]any{glyph, {"kind": "candidate"}, {"kind": "font", "type": "declared"}}
	_, err := DecodeDecorationEvidence(records)
	assertFailure(t, err, "key not found: \"candidate\"", true)
	records[1]["candidate"] = int64(3)
	_, err = DecodeDecorationEvidence(records)
	assertFailure(t, err, "key not found: \"font\"", true)
	records[2]["font"], records[2]["seq"] = int64(2), false
	_, err = DecodeDecorationEvidence(records)
	assertFailure(t, err, "expected an integer, got bool", false)
	records[2]["seq"] = int64(5)
	evidence, err := DecodeDecorationEvidence(records)
	if err != nil {
		t.Fatal(err)
	}

	const incomplete = "Incomplete or premature decoration font binding"
	_, _, err = ReadDecorations(evidence, "abc", nil)
	if err == nil || err.Error() != incomplete {
		t.Fatalf("missing catalog returned %v", err)
	}
	refused := errors.New("catalog first")
	_, _, err = ReadDecorations(evidence, "abc", func() (TypedStyles, error) { return nil, refused })
	if !errors.Is(err, refused) {
		t.Fatalf("catalog refusal was replaced by %v", err)
	}

	catalog := func() (TypedStyles, error) { return stubStyles{}, nil }
	_, _, err = ReadDecorations(evidence, "abc", catalog)
	if err == nil || err.Error() != incomplete {
		t.Fatalf("early glyph returned %v", err)
	}
	evidence.Fonts = nil
	_, _, err = ReadDecorations(evidence, "abc", catalog)
	if lookup := (LookupError{Key: int64(2)}); !errors.Is(err, lookup) {
		t.Fatalf("missing font returned %#v, want %#v", err, lookup)
	}
	evidence.Fonts = []FontDeclaration{{Font: 2, Seq: 4}}
	_, _, err = ReadDecorations(evidence, "abc", catalog)
	if lookup := (LookupError{Key: int64(1)}); !errors.Is(err, lookup) {
		t.Fatalf("missing candidate returned %#v, want %#v", err, lookup)
	}
}

func TestReadDecorationsRecoversCatalogRefusal(t *testing.T) {
	evidence := DecorationEvidence{Glyphs: []DecorationGlyph{{
		Page: 1, Candidate: 1, Position: 1, Source: "background", Text: "a",
		HasCandidate: true, HasPosition: true, HasText: true, HasStyle: true, StyleIsInt: true, StyleID: 1,
	}}}
	_, _, err := ReadDecorations(evidence, "abc", func() (TypedStyles, error) {
		stagefail.LookupFail("font")
		return nil, nil
	})
	assertFailure(t, err, `key not found: "font"`, true)
}

func TestImpossibleDecorationGlyphCountsReturnCoverageRefusal(t *testing.T) {
	evidence := DecorationEvidence{Glyphs: []DecorationGlyph{
		{Page: 1, Candidate: 1, Position: 1, Source: "background", Text: "a", HasCandidate: true, HasPosition: true, HasText: true},
	}}
	for _, count := range []int64{-1, math.MaxInt64} {
		evidence.Candidates = []DecorationCandidate{{Candidate: 1, Text: "a", Glyphs: count, HasText: true, HasGlyphs: true}}
		_, _, err := ReadDecorations(evidence, "abc", nil)
		if err == nil || err.Error() != "Incomplete page decoration glyph coverage" {
			t.Fatalf("glyph count %d returned %v", count, err)
		}
	}
}
