package authormath

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

func TestLocatedAuthorTeXUsesTheSameVerificationCacheAndAnnotation(t *testing.T) {
	engine := command.TeXLiveBin("lualatex")
	if !command.IsExecutable(engine) {
		t.Skip("LuaLaTeX unavailable")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("RELATEX_CACHE_ROOT", "")
	const mathml = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝑥</mi></math>`
	data := map[string]any{
		"math": []any{map[string]any{
			"formula": int64(1), "entity": int64(1),
			"source": map[string]any{"file": "paper.tex", "line": int64(1), "end_line": int64(1)},
		}},
		"math_retention": map[string]any{"occurrences": []any{map[string]any{"id": "occurrence", "formula": int64(1)}}},
	}
	inspection, err := ReadInspection(data)
	if err != nil {
		t.Fatal(err)
	}
	nodes := []*MathNode{{ID: "formula", MathML: mathml, InspectionKey: TextReference("occurrence")}}
	macros, packages, err := LocateSource(inspection, nodes, func(string) (string, bool, error) {
		return "$x$", true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	v := &verification{macros: macros, nodes: nodes, doctor: texsandbox.Current(engine)}
	candidates := v.candidates()
	if len(candidates) != 1 {
		t.Fatalf("got %d candidates for $x$", len(candidates))
	}
	writeCacheList(v.cacheKey(candidates[0]), []string{mathml})
	if err := VerifySource(nodes, macros, packages, "", t.TempDir(), engine); err != nil {
		t.Fatal(err)
	}
	assertCanonicalRecord(t, nodes[0].TeX.Map(), `{"form":"inline","status":"verified","text":"x"}`)
}

// The MathML of a candidate is kept for the TeX installation that typeset it only.
func TestCacheKeyNamesTheInstallation(t *testing.T) {
	key := func(fingerprint string) string {
		v := &verification{root: t.TempDir(), doctor: &texsandbox.Doctor{Report: map[string]any{"fingerprint": fingerprint}}}
		return v.cacheKey(candidate{source: "$x$"})
	}
	first, again, other := key("one"), key("one"), key("another")
	if first == other {
		t.Fatal("two TeX installations share a kept formula")
	}
	if first != again {
		t.Fatal("one TeX installation does not find its kept formula again")
	}
}

func TestVerifySourceReturnsMissingEngine(t *testing.T) {
	const missing = "missing-relatex-test-engine"
	err := VerifySource(nil, nil, nil, "", "", missing)
	if err == nil || err.Error() != "Missing engine: "+missing {
		t.Fatalf("unexpected refusal %v", err)
	}
}

func TestVerificationSortsGroupsStablyByRowNum(t *testing.T) {
	group := TextReference("align")
	first := &MathNode{TeX: &TeXInfo{Status: "unverified", Group: group, Text: "x", Row: 4}}
	second := &MathNode{TeX: &TeXInfo{Status: "unverified", Group: group, Text: "y", Row: 3}}
	third := &MathNode{TeX: &TeXInfo{Status: "unverified", Group: group, Text: "z", Row: 2, RowNum: 2.5}}
	fourth := &MathNode{TeX: &TeXInfo{Status: "unverified", Group: group, Text: "w", Row: 1, RowNum: 2.75}}
	v := &verification{nodes: []*MathNode{fourth, first, third, second}}
	candidates := v.candidates()
	if len(candidates) != 1 || !slices.Equal(candidates[0].nodes, []*MathNode{first, second, third, fourth}) {
		t.Fatalf("unexpected candidate ordering: %v", candidates)
	}
}

func TestVerifySourceRefusesNilNodeInTraversalOrder(t *testing.T) {
	const missing = "missing-relatex-test-engine"
	nodes := []*MathNode{{}, nil}
	if err := VerifySource(nodes, nil, nil, "", "", missing); err == nil || err.Error() != "Missing engine: "+missing {
		t.Fatalf("engine refusal = %#v", err)
	}
	engine := command.TeXLiveBin("lualatex")
	if !command.IsExecutable(engine) {
		t.Skip("LuaLaTeX unavailable")
	}
	if err := VerifySource(nodes, nil, nil, "", "", engine); !errors.Is(err, stagefail.Failure{Message: "expected a math node, got <nil>"}) {
		t.Fatalf("nil node refusal = %#v", err)
	}
	tex := TeXInfo{Status: "unverified"}
	if err := json.Unmarshal([]byte(`[]`), &tex.Group); err != nil {
		t.Fatal(err)
	}
	nodes[0].TeX = &tex
	if err := VerifySource(nodes, nil, nil, "", "", engine); !errors.Is(err, referenceError("hash of unhashable type: []interface {}")) {
		t.Fatalf("earlier group refusal = %#v", err)
	}
}
