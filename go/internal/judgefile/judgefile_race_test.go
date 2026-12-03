package judgefile

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const raceJudge = `# verdicts
[judge]
models = "lumen/deepseek-v4.1,lumen/muse-glimmer-30b"
tool = "judge_alt-1"
judged = "2026-11-29"

[figs.disk]
sha256 = "aaa"
text_sha256 = "bbb"
verdict = "revise"
reason = "four arrows, not five"
proposed_alt = "A circle with four arrows."
proposed_level = "corrected"

[captions."fig:wspd"]
sha256 = "ccc"
verdict = "accept"
reason = "solid and dashed lines"
author = "accept"
`

// TestConcurrentJudgeRoundTrip parses the same text and reads one shared File from many workers
// while each writes and reads back its own verdict file.
func TestConcurrentJudgeRoundTrip(t *testing.T) {
	shared, err := Parse(raceJudge)
	if err != nil {
		t.Fatal(err)
	}
	sha := TextSHA("a", "b", "c")
	if len(sha) != 64 {
		t.Fatalf("TextSHA = %q", sha)
	}
	directories := make([]string, 8)
	for index := range directories {
		directories[index] = t.TempDir()
	}
	var wait sync.WaitGroup
	for worker := range 8 {
		wait.Go(func() {
			for range 12 {
				file, err := Parse(raceJudge)
				if err != nil {
					t.Errorf("Parse: %v", err)
					return
				}
				disk := file.Verdict(false, "disk")
				if disk == nil || disk.Verdict != Revise || disk.Proposed["level"] != "corrected" || disk.TextSHA256 != "bbb" {
					t.Errorf("disk verdict = %+v", disk)
					return
				}
				if caption := file.Verdict(true, "fig:wspd"); caption == nil || caption.Author != Accepted || caption.SHA256 != "ccc" {
					t.Errorf("caption verdict = %+v", caption)
					return
				}
				if file.Verdict(false, "none") != nil || file.Verdict(true, "none") != nil {
					t.Error("a missing key has a verdict")
					return
				}
				if shared.Verdict(false, "disk").SHA256 != "aaa" || !strings.Contains(string(shared.Bytes()), `[captions."fig:wspd"]`) {
					t.Error("the shared file changed under a reader")
					return
				}
				path := filepath.Join(directories[worker], "judge.toml")
				file.Path = path
				if err = file.Write(); err != nil {
					t.Errorf("Write: %v", err)
					return
				}
				again, err := Read(path)
				if err != nil || again.Verdict(false, "disk").Proposed["alt"] != "A circle with four arrows." {
					t.Errorf("round trip: %v, %+v", err, again)
					return
				}
			}
		})
	}
	wait.Wait()
}

// TestJudgeMalformedInputs refuses an unknown table, key, verdict or answer, an unterminated
// string and an incomplete verdict, and reads a missing file as empty.
func TestJudgeMalformedInputs(t *testing.T) {
	bad := []string{
		"[other]\nx = \"y\"\n",
		strings.Replace(raceJudge, `verdict = "revise"`, `verdict = "maybe"`, 1),
		strings.Replace(raceJudge, `judged = "2026-11-29"`, "judged = \"x\"\nunknown = \"y\"", 1),
		strings.Replace(raceJudge, `verdict = "accept"`, `verdict = "accept"`+"\nauthor = \"approve\"", 1),
		"[judge]\nmodels = \"unterminated\n",
		"[figs.disk]\nsha256 = \"a\"\n",
	}
	for _, text := range bad {
		if _, err := Parse(text); err == nil {
			t.Errorf("Parse accepted malformed text:\n%.120s", text)
		}
	}
	missing := filepath.Join(t.TempDir(), "none", "judge.toml")
	file, err := Read(missing)
	if err != nil || file == nil || len(file.Figures) != 0 || len(file.Captions) != 0 || file.Path != missing {
		t.Fatalf("a missing file = %+v, %v", file, err)
	}
	if file.Verdict(false, "x") != nil {
		t.Error("an empty file has a verdict")
	}
	var nilFile *File
	if nilFile.Verdict(true, "x") != nil {
		t.Error("a nil file has a verdict")
	}
	if text := string((&File{}).Bytes()); !strings.HasPrefix(text, "# AI review verdicts") {
		t.Errorf("empty Bytes = %.80q", text)
	}
	if TextSHA("a", "b", "c") == TextSHA("a", "b", "c ") || TextSHA("a", "b", "c") == TextSHA("a", "bc", "") {
		t.Error("TextSHA does not separate the three texts")
	}
}
