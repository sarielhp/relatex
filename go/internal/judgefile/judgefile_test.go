package judgefile

import (
	"path/filepath"
	"strings"
	"testing"
)

const sample = `# verdicts
[judge]
models = "lumen/deepseek-v4.1,lumen/muse-glimmer-30b"
tool = "judge_alt-1"
judged = "2026-11-29"

[figs.disk]
sha256 = "aaa"
text_sha256 = "bbb"
verdict = "revise"
reason = "the draft says five arrows; four are drawn (left half)"
proposed_alt = "A circle with four arrows."
proposed_level = "corrected"

[captions."fig:wspd"]
sha256 = "ccc"
verdict = "accept"
reason = "solid and dashed lines tell the series apart"
`

// The file reads back exactly what the judge round wrote, and writing it again keeps every verdict.
func TestReadWriteRoundTrip(t *testing.T) {
	file, err := Parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	disk := file.Figures["disk"]
	if file.Models == "" || disk == nil || disk.Verdict != Revise || disk.Proposed["alt"] != "A circle with four arrows." || disk.TextSHA256 != "bbb" {
		t.Fatalf("file = %+v disk = %+v", file, disk)
	}
	if caption := file.Captions["fig:wspd"]; caption == nil || caption.Verdict != Accept || caption.SHA256 != "ccc" {
		t.Fatalf("caption = %+v", file.Captions)
	}
	file.Figures["disk"].Author, file.Figures["disk"].AuthorDate = Rejected, "2026-11-30"
	file.Path = filepath.Join(t.TempDir(), "relatex", "judge.toml")
	if err = file.Write(); err != nil {
		t.Fatal(err)
	}
	again, err := Read(file.Path)
	if err != nil {
		t.Fatal(err)
	}
	if again.Figures["disk"].Author != Rejected || again.Captions["fig:wspd"].Reason != file.Captions["fig:wspd"].Reason ||
		again.Figures["disk"].Proposed["level"] != "corrected" {
		t.Errorf("round trip lost: %s", again.Bytes())
	}
}

// The header of a judge.toml relatex writes carries no internal decision jargon for the author.
func TestHeaderHasNoDecisionJargon(t *testing.T) {
	file, err := Parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	if text := string(file.Bytes()); !strings.HasPrefix(text, "# AI review verdicts:") || strings.Contains(text, "(decision") {
		t.Errorf("judge.toml header:\n%s", text)
	}
}

// A verdict of a substitute pair names its own judges, which survive a rewrite (decision 202).
func TestVerdictJudges(t *testing.T) {
	text := strings.Replace(sample, `verdict = "revise"`, "verdict = \"revise\"\njudges = \"lumen/deepseek-v4.1,lumen/inkling-2-mini\"", 1)
	file, err := Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	if got := file.Verdict(false, "disk").Judges; got != "lumen/deepseek-v4.1,lumen/inkling-2-mini" {
		t.Fatalf("judges = %q", got)
	}
	if file.Verdict(true, "fig:wspd").Judges != "" || file.Verdict(true, "none") != nil {
		t.Fatal("a caption without judges, or a missing key")
	}
	if !strings.Contains(string(file.Bytes()), `judges = "lumen/deepseek-v4.1,lumen/inkling-2-mini"`) {
		t.Errorf("rewrite lost the judges: %s", file.Bytes())
	}
}

// An unknown verdict, key, table or answer is refused with its line; a missing file is empty.
func TestStrictReader(t *testing.T) {
	for _, bad := range []string{
		strings.Replace(sample, `verdict = "revise"`, `verdict = "maybe"`, 1),
		strings.Replace(sample, `reason = "the draft`, `score = "1"`+"\n"+`reason = "the draft`, 1),
		sample + "\n[other]\nx = \"y\"\n",
		strings.Replace(sample, `verdict = "accept"`, `verdict = "accept"`+"\nauthor = \"approve\"", 1),
	} {
		if _, err := Parse(bad); err == nil || !strings.Contains(err.Error(), "line ") {
			t.Errorf("accepted or no line: %v\n%s", err, bad)
		}
	}
	if file, err := Read(filepath.Join(t.TempDir(), "none.toml")); err != nil || len(file.Figures) != 0 {
		t.Errorf("missing file: %v", err)
	}
}

// The text sha binds alt, long and details as alt.toml holds them, so an edit to any voids a verdict.
func TestTextSHA(t *testing.T) {
	if TextSHA("a", "b", "") == TextSHA("a", "b ", "") || TextSHA("a", "", "b") == TextSHA("a", "b", "") {
		t.Error("distinct drafts share a sha")
	}
	if got := TextSHA("", "", ""); len(got) != 64 {
		t.Errorf("sha = %s", got)
	}
}
