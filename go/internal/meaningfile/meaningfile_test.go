package meaningfile

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	hashA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	hashB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// sampleEntry returns a valid drafted entry for tests.
func sampleEntry(formula, node, concept string) Entry {
	return Entry{
		Formula:    formula,
		Node:       node,
		Concept:    concept,
		Args:       "0 1.0",
		Confidence: "high",
		Status:     StatusDrafted,
		Evidence:   "the text says transpose",
		Model:      "model-x",
		Prompt:     "mathmean-v1",
		Drafted:    "2026-12-21",
		TeX:        "Y^T",
	}
}

// sidecarPath returns a scratch sidecar path inside t.TempDir().
func sidecarPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "relatex", "math-meanings.toml")
}

func TestRoundTrip(t *testing.T) {
	path := sidecarPath(t)
	entries := []Entry{
		sampleEntry(hashA, "", "norm"),
		sampleEntry(hashA, "0.2", "transpose"),
		sampleEntry(hashA, "0.10", "transpose"),
		{
			Formula:        hashB,
			Node:           "0.1",
			Concept:        "adjoint",
			Args:           "0",
			Confidence:     "medium",
			Status:         StatusCorrected,
			Evidence:       `quote: "x" and back\slash` + "\nsecond line",
			Model:          "model-y",
			Prompt:         "p",
			Drafted:        "2026-12-20",
			TeX:            `\bar z`,
			DraftedConcept: "complex-conjugate",
		},
	}
	if err := Write(path, entries); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	want := []Entry{
		entries[0],
		entries[1],
		entries[2],
		entries[3],
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip mismatch:\n got %#v\nwant %#v", got, want)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(data), "\n") {
		t.Fatal("file does not end with a newline")
	}
	if err = Write(path, entries); err != nil {
		t.Fatalf("second Write: %v", err)
	}
	again, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(again) {
		t.Fatal("writing the same entries twice changed the bytes")
	}
}

func TestOrderingStableUnderPermutation(t *testing.T) {
	entries := []Entry{
		sampleEntry(hashB, "0.1", "given"),
		sampleEntry(hashA, "0.10", "power"),
		sampleEntry(hashA, "0.2", "transpose"),
		sampleEntry(hashA, "", "norm"),
	}
	first := sidecarPath(t)
	if err := Write(first, entries); err != nil {
		t.Fatal(err)
	}
	firstBytes, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	second := sidecarPath(t)
	permuted := []Entry{entries[3], entries[1], entries[0], entries[2]}
	if err = Write(second, permuted); err != nil {
		t.Fatal(err)
	}
	secondBytes, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstBytes) != string(secondBytes) {
		t.Fatal("input permutation changed the written file")
	}
	got, err := Read(first)
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{entries[3], entries[2], entries[1], entries[0]}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("order mismatch:\n got %#v\nwant %#v", got, want)
	}
}

func TestAuthorDecisionSurvivesRewrite(t *testing.T) {
	for _, status := range []string{StatusConfirmed, StatusCorrected, StatusRejected} {
		t.Run(status, func(t *testing.T) {
			path := sidecarPath(t)
			decided := sampleEntry(hashA, "0.1", "adjoint")
			decided.Status = status
			decided.Evidence = "author decision"
			if status == StatusCorrected {
				decided.DraftedConcept = "hermitian-transpose"
			}
			if err := Write(path, []Entry{decided}); err != nil {
				t.Fatal(err)
			}
			newer := sampleEntry(hashA, "0.1", "adjoint")
			newer.Evidence = "newer model evidence"
			newer.Model = "model-z"
			newer.Confidence = "low"
			if err := Write(path, []Entry{newer}); err != nil {
				t.Fatal(err)
			}
			got, err := Read(path)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || !reflect.DeepEqual(got[0], decided) {
				t.Fatalf("decided entry changed:\n got %#v\nwant %#v", got, decided)
			}
		})
	}
}

func TestDraftedReplacedByNewerDraft(t *testing.T) {
	path := sidecarPath(t)
	old := sampleEntry(hashA, "0.1", "transpose")
	if err := Write(path, []Entry{old}); err != nil {
		t.Fatal(err)
	}
	newer := sampleEntry(hashA, "0.1", "transpose")
	newer.Evidence = "newer evidence"
	newer.Confidence = "medium"
	if err := Write(path, []Entry{newer}); err != nil {
		t.Fatal(err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !reflect.DeepEqual(got[0], newer) {
		t.Fatalf("newer draft did not replace the old one: %#v", got)
	}
}

func TestUnknownEntriesKept(t *testing.T) {
	path := sidecarPath(t)
	stale := sampleEntry(hashB, "0.3", "given")
	if err := Write(path, []Entry{stale}); err != nil {
		t.Fatal(err)
	}
	fresh := sampleEntry(hashA, "0.1", "transpose")
	if err := Write(path, []Entry{fresh}); err != nil {
		t.Fatal(err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{fresh, stale}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unknown entry not kept:\n got %#v\nwant %#v", got, want)
	}
}

func TestMissingFileReadsNil(t *testing.T) {
	path := sidecarPath(t)
	got, err := Read(path)
	if err != nil {
		t.Fatalf("Read missing file: %v", err)
	}
	if got != nil {
		t.Fatalf("Read missing file = %#v, want nil", got)
	}
}

func TestMalformedFile(t *testing.T) {
	key := hashA + "/0.1/transpose"
	validBody := `[meaning."` + key + `"]
formula = "` + hashA + `"
node = "0.1"
concept = "transpose"
args = "0"
confidence = "high"
status = "drafted"
evidence = "e"
`
	tests := []struct {
		name    string
		text    string
		wantSub string
	}{
		{"bad status", strings.Replace(validBody, `status = "drafted"`, `status = "maybe"`, 1), "status"},
		{"bad confidence", strings.Replace(validBody, `confidence = "high"`, `confidence = "sure"`, 1), "confidence"},
		{"missing key", strings.Replace(validBody, "evidence = \"e\"\n", "", 1), "missing key"},
		{"unknown key", validBody + "extra = \"x\"\n", "unknown key"},
		{"bad formula hash", strings.ReplaceAll(validBody, hashA, strings.Repeat("A", 64)), "formula"},
		{"duplicate key", validBody + validBody, "defined twice"},
		{"unknown table", "[other]\nx = \"y\"\n", "unknown table"},
		{"unterminated string", "[meaning.\"" + key + "\"]\nevidence = \"oops\n", "not closed"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := sidecarPath(t)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(test.text), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := Read(path)
			if err == nil {
				t.Fatalf("Read succeeded with %#v", got)
			}
			if got != nil {
				t.Fatalf("Read returned partial entries %#v", got)
			}
			if !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "line ") {
				t.Fatalf("error %q does not name the file and line", err)
			}
			if !strings.Contains(err.Error(), test.wantSub) {
				t.Fatalf("error %q does not contain %q", err, test.wantSub)
			}
			if err := Write(path, []Entry{sampleEntry(hashB, "0", "norm")}); err == nil {
				t.Fatal("Write succeeded over a malformed file")
			}
			after, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(after) != test.text {
				t.Fatal("malformed file bytes were changed")
			}
		})
	}
}

func TestCRLFReads(t *testing.T) {
	path := sidecarPath(t)
	key := hashA + "/0.1/transpose"
	text := "# comment\r\n[meaning.\"" + key + "\"]\r\nformula = \"" + hashA + "\"\r\n" +
		"node = \"0.1\"\r\nconcept = \"transpose\"\r\nargs = \"\"\r\nconfidence = \"high\"\r\n" +
		"status = \"drafted\"\r\nevidence = \"line one\\nline two\"\r\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatalf("Read CRLF: %v", err)
	}
	if len(got) != 1 || got[0].Evidence != "line one\nline two" || got[0].Args != "" {
		t.Fatalf("unexpected CRLF entry: %#v", got)
	}
}

func TestHeaderKeyIsInformational(t *testing.T) {
	path := sidecarPath(t)
	text := `[meaning."` + hashA + `/0.1/transpose"]
formula = "` + hashA + `"
node = "0.1"
concept = "adjoint"
args = "0"
confidence = "high"
status = "drafted"
evidence = "e"
`
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(got) != 1 || got[0].Concept != "adjoint" {
		t.Fatalf("unexpected entries: %#v", got)
	}
}

func TestDuplicateRecomputedKey(t *testing.T) {
	path := sidecarPath(t)
	body := "formula = \"" + hashA + "\"\n" +
		"node = \"0.1\"\n" +
		"concept = \"adjoint\"\n" +
		"args = \"0\"\n" +
		"confidence = \"high\"\n" +
		"status = \"drafted\"\n" +
		"evidence = \"e\"\n"
	text := "[meaning.\"" + hashA + "/0.1/transpose\"]\n" + body +
		"\n[meaning.\"" + hashA + "/0.1/other\"]\n" + body
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Read(path)
	if err == nil {
		t.Fatalf("Read succeeded with %#v", got)
	}
	for _, want := range []string{path, "duplicate entry", "line 1", "line 10"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not contain %q", err, want)
		}
	}
}

func TestInvalidIncomingWritesNothing(t *testing.T) {
	path := sidecarPath(t)
	bad := sampleEntry(hashA, "0.1", "transpose")
	bad.Status = "wrong"
	if err := Write(path, []Entry{bad}); err == nil {
		t.Fatal("Write accepted an invalid entry")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("invalid Write created a file: %v", err)
	}
}

func TestCorrectionBlocksRedraft(t *testing.T) {
	path := sidecarPath(t)
	corrected := sampleEntry(hashA, "0.1", "adjoint")
	corrected.Status = StatusCorrected
	corrected.DraftedConcept = "transpose"
	if err := Write(path, []Entry{corrected}); err != nil {
		t.Fatalf("Write corrected: %v", err)
	}
	if err := Write(path, []Entry{sampleEntry(hashA, "0.1", "transpose")}); err != nil {
		t.Fatalf("Write blocked draft: %v", err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatalf("Read after blocked draft: %v", err)
	}
	if !reflect.DeepEqual(got, []Entry{corrected}) {
		t.Fatalf("blocked draft changed entries: got %#v want %#v", got, []Entry{corrected})
	}

	low := sampleEntry(hashB, "0.1", "transpose")
	high := sampleEntry(hashB, "0.2", "transpose")
	err = Write(path, []Entry{high, low})
	if err != nil {
		t.Fatalf("Write unrelated drafts: %v", err)
	}
	want := []Entry{corrected, low, high}
	got, err = Read(path)
	if err != nil {
		t.Fatalf("Read after unrelated drafts: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unrelated drafts entries: got %#v want %#v", got, want)
	}
	err = Write(path, []Entry{sampleEntry(hashA, "0.1", "adjoint")})
	if err != nil {
		t.Fatalf("Write decided redraft: %v", err)
	}
	got, err = Read(path)
	if err != nil {
		t.Fatalf("Read after decided redraft: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decided redraft changed entries: got %#v want %#v", got, want)
	}
}

func TestDecidedKeptWhenAbsent(t *testing.T) {
	path := sidecarPath(t)
	confirmed := sampleEntry(hashA, "0.1", "adjoint")
	confirmed.Status = StatusConfirmed
	if err := Write(path, []Entry{confirmed}); err != nil {
		t.Fatalf("Write confirmed: %v", err)
	}
	unrelated := sampleEntry(hashB, "0.2", "norm")
	if err := Write(path, []Entry{unrelated}); err != nil {
		t.Fatalf("Write unrelated: %v", err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatalf("Read merged: %v", err)
	}
	want := []Entry{confirmed, unrelated}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decided entry not kept: got %#v want %#v", got, want)
	}
}

func TestWriteNilMissingCreatesNothing(t *testing.T) {
	path := sidecarPath(t)
	if err := Write(path, nil); err != nil {
		t.Fatalf("Write nil: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("Write nil created file: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("Write nil created directory: %v", err)
	}
	if err := Write(path, []Entry{}); err != nil {
		t.Fatalf("Write empty: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("Write empty created file: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("Write empty created directory: %v", err)
	}
}

func TestWriteNilExistingKeeps(t *testing.T) {
	path := sidecarPath(t)
	entry := sampleEntry(hashA, "0.1", "transpose")
	if err := Write(path, []Entry{entry}); err != nil {
		t.Fatalf("Write entry: %v", err)
	}
	if err := Write(path, nil); err != nil {
		t.Fatalf("Write nil over existing: %v", err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatalf("Read existing: %v", err)
	}
	want := []Entry{entry}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Write nil changed existing entries: got %#v want %#v", got, want)
	}
}

func TestRoundTripSpecialText(t *testing.T) {
	path := sidecarPath(t)
	entry := sampleEntry(hashA, "0.1", "norm-é")
	entry.Evidence = "café αβ 中文\nline\ttab \u2028 sep \"quote\" back\\slash"
	entry.TeX = "\\frac{a}{b}\\\\ \"x\" \t \u2028\né"
	entry.Args = "0 1.0"
	entry.Model = "m\"x"
	entries := []Entry{entry}
	if err := Write(path, entries); err != nil {
		t.Fatalf("Write special text: %v", err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatalf("Read special text: %v", err)
	}
	if !reflect.DeepEqual(got, entries) {
		t.Fatalf("round trip special text: got %#v want %#v", got, entries)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile first: %v", err)
	}
	err = Write(path, entries)
	if err != nil {
		t.Fatalf("Write special text again: %v", err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile second: %v", err)
	}
	if string(first) != string(second) {
		t.Fatalf("second write changed file:\nfirst %q\nsecond %q", first, second)
	}
}

func TestCRLFRewriteRoundTrip(t *testing.T) {
	path := sidecarPath(t)
	key := hashA + "/0.1/transpose"
	text := "# comment\r\n[meaning.\"" + key + "\"]\r\nformula = \"" + hashA + "\"\r\n" +
		"node = \"0.1\"\r\nconcept = \"transpose\"\r\nargs = \"\"\r\nconfidence = \"high\"\r\n" +
		"status = \"drafted\"\r\nevidence = \"line one\\nline two\"\r\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	added := sampleEntry(hashB, "0", "norm")
	if err := Write(path, []Entry{added}); err != nil {
		t.Fatalf("Write over CRLF: %v", err)
	}
	crlfEntry := Entry{
		Formula:    hashA,
		Node:       "0.1",
		Concept:    "transpose",
		Args:       "",
		Confidence: "high",
		Status:     StatusDrafted,
		Evidence:   "line one\nline two",
	}
	want := []Entry{crlfEntry, added}
	got, err := Read(path)
	if err != nil {
		t.Fatalf("Read after CRLF rewrite: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CRLF rewrite entries: got %#v want %#v", got, want)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(first), "\n") != strings.Count(string(first), "\r\n") || !strings.HasPrefix(string(first), "# comment\r\n") {
		t.Fatalf("the rewrite lost the author's line ends or comment: %q", first)
	}
	err = Write(path, []Entry{added})
	if err != nil {
		t.Fatalf("second Write over CRLF: %v", err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("second Write changed file:\nfirst %q\nsecond %q", first, second)
	}
}
