package diagnostics

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// testProfile is a small catalogue with a flat code and two measured thresholds.
func testProfile() map[string]any {
	return map[string]any{
		"codes": map[string]any{
			"paper.quality": map[string]any{"level": "warning"},
			"figure.measure": map[string]any{"level": "alert", "thresholds": []any{
				map[string]any{"up_to": int64(5), "level": "warning"},
				map[string]any{"up_to": canonjson.Float(10.5), "level": "alert"},
			}},
			"paper.fatal": map[string]any{"level": "fatal"},
		},
	}
}

// expectPanic runs fn and returns the panic's printed text, failing if it does not panic.
func expectPanic(t *testing.T, fn func()) string {
	t.Helper()
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		fn()
	}()
	if recovered == nil {
		t.Fatal("expected a panic, got none")
	}
	if failure, ok := recovered.(fmt.Stringer); ok {
		return failure.String()
	}
	return fmt.Sprint(recovered)
}

func TestLoadProfileReadsShippedFile(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	profile, err := LoadProfile(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := profile["codes"].(map[string]any); !ok {
		t.Fatalf("profile codes = %T, want an object", profile["codes"])
	}
}

func writeProfile(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "profiles"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "profiles", "diagnostics.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestLoadProfileErrors(t *testing.T) {
	if _, err := LoadProfile(t.TempDir()); err == nil {
		t.Fatal("missing profile: expected an error")
	}
	root := writeProfile(t, `{"codes":{`)
	if _, err := LoadProfile(root); err == nil || !strings.Contains(err.Error(), "decode json") {
		t.Fatalf("invalid json error = %v, want a decode error", err)
	}
	root = writeProfile(t, `[]`)
	if _, err := LoadProfile(root); err == nil || !strings.Contains(err.Error(), "not an object") {
		t.Fatalf("non-object error = %v, want not an object", err)
	}
}

func TestNewRejectsUnknownOverrideLevel(t *testing.T) {
	message := expectPanic(t, func() {
		New(testProfile(), map[string]string{"paper.quality": "loud"}, false)
	})
	if !strings.Contains(message, "Unknown diagnostic level: loud") {
		t.Fatalf("panic = %q, want the unknown level named", message)
	}
	diagnostics := New(testProfile(), map[string]string{"paper.quality": "alert"}, false)
	if diagnostics == nil {
		t.Fatal("New returned nil for a known override")
	}
}

func TestAddRecordsEntryAndLocation(t *testing.T) {
	diagnostics := New(testProfile(), nil, false)
	entry := diagnostics.Add("paper.quality", "a warning", nil,
		Place{Key: "page", Value: int64(3)}, Place{Key: "label", Value: "sec:x"})
	if entry["code"] != "paper.quality" || entry["level"] != "warning" || entry["message"] != "a warning" {
		t.Fatalf("entry = %v, want the code, level and message", entry)
	}
	if _, present := entry["magnitude"]; present {
		t.Fatal("nil magnitude must be omitted")
	}
	location, ok := entry["location"].(map[string]any)
	if !ok || location["page"] != int64(3) || location["label"] != "sec:x" {
		t.Fatalf("location = %v, want page and label", entry["location"])
	}
	plain := diagnostics.Add("paper.fatal", "no place", false)
	if _, present := plain["magnitude"]; present {
		t.Fatal("false magnitude must be omitted")
	}
	if _, present := plain["location"]; present {
		t.Fatal("no location must be omitted")
	}
	measured := diagnostics.Add("figure.measure", "measured", int64(0))
	if measured["magnitude"] != int64(0) {
		t.Fatalf("magnitude = %v, want zero kept", measured["magnitude"])
	}
	if got := len(diagnostics.Entries()); got != 3 {
		t.Fatalf("entries = %d, want 3", got)
	}
}

func TestAddFailsInStrictMode(t *testing.T) {
	diagnostics := New(testProfile(), nil, true)
	message := expectPanic(t, func() { diagnostics.Add("paper.quality", "strict refusal", nil) })
	if message != "paper.quality: strict refusal" {
		t.Fatalf("panic = %q, want code and message", message)
	}
	whatever := map[string]any{"codes": map[string]any{"paper.loss": map[string]any{"level": "whatever"}}}
	lenient := New(whatever, nil, true)
	entry := lenient.Add("paper.loss", "declared loss", nil)
	if entry["level"] != "whatever" {
		t.Fatalf("level = %v, want whatever", entry["level"])
	}
}

func TestLevelUsesThresholdsAndOverride(t *testing.T) {
	diagnostics := New(testProfile(), nil, false)
	cases := []struct {
		name      string
		code      string
		magnitude any
		want      string
	}{
		{"below the first bound", "figure.measure", int64(3), "warning"},
		{"at the first bound", "figure.measure", int64(5), "warning"},
		{"between the bounds", "figure.measure", canonjson.Float(7.5), "alert"},
		{"at the last bound", "figure.measure", canonjson.Float(10.5), "alert"},
		{"past every bound", "figure.measure", int64(100), "alert"},
		{"without a magnitude", "figure.measure", nil, "alert"},
		{"a flat code", "paper.quality", int64(100), "warning"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := diagnostics.Level(test.code, test.magnitude); got != test.want {
				t.Fatalf("Level(%q, %v) = %q, want %q", test.code, test.magnitude, got, test.want)
			}
		})
	}
	overridden := New(testProfile(), map[string]string{"figure.measure": "whatever"}, false)
	if got := overridden.Level("figure.measure", int64(100)); got != "whatever" {
		t.Fatalf("overridden Level = %q, want whatever", got)
	}
}

func TestLevelRejectsBrokenCatalogue(t *testing.T) {
	cases := []struct {
		name    string
		profile map[string]any
		want    string
	}{
		{"no codes", map[string]any{}, `key not found: "codes"`},
		{"codes not an object", map[string]any{"codes": []any{}}, "expected an object"},
		{"unregistered code", testProfile(), "Unregistered diagnostic code: nope"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			diagnostics := New(test.profile, nil, false)
			if message := expectPanic(t, func() { diagnostics.Level("nope", nil) }); !strings.Contains(message, test.want) {
				t.Fatalf("panic = %q, want %q", message, test.want)
			}
		})
	}
	withRows := func(row any) map[string]any {
		return map[string]any{"codes": map[string]any{"m": map[string]any{"level": "warning", "thresholds": []any{row}}}}
	}
	rows := []struct {
		name string
		row  any
		want string
	}{
		{"threshold row not an object", "x", "expected an object"},
		{"row without up_to", map[string]any{"level": "warning"}, `key not found: "up_to"`},
		{"row without level", map[string]any{"up_to": int64(1)}, `key not found: "level"`},
		{"row level not a string", map[string]any{"up_to": int64(1), "level": int64(2)}, "expected a string"},
	}
	for _, test := range rows {
		t.Run(test.name, func(t *testing.T) {
			diagnostics := New(withRows(test.row), nil, false)
			if message := expectPanic(t, func() { diagnostics.Level("m", int64(0)) }); !strings.Contains(message, test.want) {
				t.Fatalf("panic = %q, want %q", message, test.want)
			}
		})
	}
}

func TestCountsEntriesAndMap(t *testing.T) {
	diagnostics := New(testProfile(), nil, false)
	diagnostics.Add("paper.quality", "same", nil, Place{Key: "page", Value: int64(3)})
	diagnostics.Add("paper.quality", "same", nil, Place{Key: "page", Value: int64(3)})
	diagnostics.Add("figure.measure", "other", int64(100), Place{Key: "label", Value: "sec:x"})
	diagnostics.Add("paper.fatal", "boom", nil)
	counts := diagnostics.Counts()
	want := map[string]int64{"fatal": 1, "error": 0, "alert": 1, "warning": 2, "whatever": 0}
	for level, number := range want {
		if counts[level] != number {
			t.Fatalf("counts[%q] = %v, want %d", level, counts[level], number)
		}
	}
	if got := len(diagnostics.Entries()); got != 4 {
		t.Fatalf("entries = %d, want 4", got)
	}
	document := diagnostics.Map()
	if document["schema_version"] != Version {
		t.Fatalf("schema_version = %v, want %s", document["schema_version"], Version)
	}
	if document["entries"] == nil || document["counts"] == nil {
		t.Fatal("Map must carry the counts and entries")
	}
}

func TestLinesDeduplicatesSortsAndFilters(t *testing.T) {
	diagnostics := New(testProfile(), nil, false)
	diagnostics.Add("paper.quality", "same", nil, Place{Key: "page", Value: int64(3)})
	diagnostics.Add("paper.quality", "same", nil, Place{Key: "page", Value: int64(3)})
	diagnostics.Add("figure.measure", "other", int64(100), Place{Key: "label", Value: "sec:x"})
	diagnostics.Add("paper.fatal", "boom", nil)
	want := []string{
		"paper: fatal[paper.fatal]: boom",
		"label sec:x: alert[figure.measure]: other",
		"page 3: warning[paper.quality]: same (×2)",
	}
	got := diagnostics.Lines("warning")
	if len(got) != len(want) {
		t.Fatalf("Lines = %q, want %q", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("Lines[%d] = %q, want %q", index, got[index], want[index])
		}
	}
	if only := diagnostics.Lines("fatal"); len(only) != 1 || only[0] != want[0] {
		t.Fatalf("Lines(fatal) = %q, want just the fatal line", only)
	}
	if all := diagnostics.Lines("whatever"); len(all) != 3 {
		t.Fatalf("Lines(whatever) = %d lines, want 3", len(all))
	}
}
