package mathexport

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathintent"
	"github.com/sarielhp/relatex/internal/meaningfile"
)

func TestReadMeaningSidecar(t *testing.T) {
	hashA := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	hashB := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	text := `# relatex math meanings (decision 207). Edit status to confirmed, corrected or rejected to decide; relatex never overwrites those.

[meaning."` + hashA + `/0.1/transpose"]
formula = "` + hashA + `"
node = "0.1"
concept = "transpose"
args = "0 1.0"
confidence = "high"
status = "drafted"
evidence = "the prose says transpose"
model = "model-x"
prompt = "v1"
drafted = "2026-12-21"
tex = "Y^T"

[meaning."` + hashB + `//norm"]
formula = "` + hashB + `"
node = ""
concept = "norm"
args = ""
confidence = "medium"
status = "confirmed"
evidence = "the prose says norm"
`
	path := filepath.Join(t.TempDir(), "relatex", "math-meanings.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadMeaningSidecar(path)
	if err != nil {
		t.Fatalf("ReadMeaningSidecar: %v", err)
	}
	want := []MeaningDraft{
		{
			Formula:    hashA,
			Concept:    mathintent.Concept("transpose"),
			Node:       "0.1",
			Args:       []string{"0", "1.0"},
			Confidence: "high",
			Evidence:   "the prose says transpose",
			Status:     "drafted",
			Model:      "model-x",
			Prompt:     "v1",
			Drafted:    "2026-12-21",
			TeX:        "Y^T",
		},
		{
			Formula:    hashB,
			Concept:    mathintent.Concept("norm"),
			Node:       "",
			Args:       nil,
			Confidence: "medium",
			Evidence:   "the prose says norm",
			Status:     "confirmed",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("drafts mismatch:\n got %#v\nwant %#v", got, want)
	}
}

func TestReadMeaningSidecarMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "relatex", "math-meanings.toml")
	got, err := ReadMeaningSidecar(path)
	if err != nil {
		t.Fatalf("missing file error: %v", err)
	}
	if got != nil {
		t.Fatalf("missing file gave %#v, want nil", got)
	}
}

func TestReadMeaningSidecarMalformed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "math-meanings.toml")
	text := "[meaning.\"key\"]\nformula = \"not-a-hash\"\nnode = \"\"\nconcept = \"norm\"\nargs = \"\"\nconfidence = \"high\"\nstatus = \"drafted\"\nevidence = \"e\"\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadMeaningSidecar(path)
	if err == nil {
		t.Fatalf("ReadMeaningSidecar succeeded with %#v", got)
	}
	if got != nil {
		t.Fatalf("ReadMeaningSidecar returned partial drafts %#v", got)
	}
}

// Before review only the first suggestion for a part can be exported, and only when no other is as
// sure; a meaning of the author's ends the choice.
func TestOnlyOneSureSuggestionIsExportedBeforeReview(t *testing.T) {
	type given struct{ concept, rank, confidence, status string }
	for name, tc := range map[string]struct {
		entries []given
		want    []string
	}{
		"one sure":           {[]given{{"norm", "1", "high", "drafted"}, {"closure", "2", "medium", "drafted"}}, []string{MeaningApplied, MeaningSkipped}},
		"two sure":           {[]given{{"norm", "1", "high", "drafted"}, {"closure", "2", "high", "drafted"}}, []string{MeaningHeld, MeaningHeld}},
		"older file":         {[]given{{"norm", "", "high", "drafted"}, {"closure", "", "high", "drafted"}}, []string{MeaningHeld, MeaningHeld}},
		"not the first":      {[]given{{"closure", "2", "high", "drafted"}}, []string{MeaningHeld}},
		"the other rejected": {[]given{{"norm", "1", "high", "drafted"}, {"closure", "2", "high", "rejected"}}, []string{MeaningApplied, MeaningSkipped}},
		"the author chose":   {[]given{{"norm", "1", "high", "drafted"}, {"closure", "2", "medium", "confirmed"}}, []string{MeaningSkipped, MeaningApplied}},
	} {
		path := filepath.Join(t.TempDir(), "relatex", "math-meanings.toml")
		var entries []meaningfile.Entry
		for _, item := range tc.entries {
			entries = append(entries, meaningfile.Entry{Formula: strings.Repeat("a", 64), Node: "0", Concept: item.concept, Args: "0",
				Confidence: item.confidence, Status: item.status, Evidence: "e", Rank: item.rank})
		}
		if err := (meaningfile.File{Path: path}).Save(entries); err != nil {
			t.Fatal(err)
		}
		drafts, err := ReadMeaningSidecar(path)
		if err != nil || len(drafts) != len(tc.want) {
			t.Fatalf("%s: %v %v", name, drafts, err)
		}
		for index, draft := range drafts {
			if got := MeaningFate(draft); got != tc.want[index] {
				t.Errorf("%s: %s is %s, want %s", name, draft.Concept, got, tc.want[index])
			}
		}
	}
}
