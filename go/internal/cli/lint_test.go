package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/a11ylint"
)

// TestLintAccessibilityReportsAndExitsNonzeroOnlyWhenStrict: the lint prints compiler-style
// items with their fixes; the exit status is 1 only with --strict (decision 096).
func TestLintAccessibilityReportsAndExitsNonzeroOnlyWhenStrict(t *testing.T) {
	paper := t.TempDir()
	source := "\\documentclass{article}\n\\begin{document}\n\\includegraphics{plot}\n\\end{document}\n"
	if err := os.WriteFile(filepath.Join(paper, "main.tex"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(arguments ...string) (string, int) {
		var out bytes.Buffer
		status := Run(repositoryRoot(t), append([]string{"lint"}, arguments...), &out, os.Stderr)
		return out.String(), status
	}
	output := filepath.Join(paper, "none")
	text, status := run("--accessibility", paper, "--output", output)
	if status != 0 || !strings.Contains(text, "main.tex:3: figure: figure plot has no description") ||
		!strings.Contains(text, "2 items only the author can supply (1 language, 1 figure)") {
		t.Errorf("status %d, report:\n%s", status, text)
	}
	if _, status := run("--accessibility", "--strict", paper, "--output", output); status != 1 {
		t.Errorf("--strict status %d", status)
	}
	if text, _ := run("--accessibility", "--json", paper, "--output", output); !strings.Contains(text, `"count": 2`) {
		t.Errorf("json:\n%s", text)
	}
	if _, status := run(paper); status != 2 {
		t.Errorf("without --accessibility: status %d", status)
	}
}

// TestLintAnnotateWritesTheReviewCopy: --annotate DIR writes the marked copy and says so; the
// report is the lint's (decision 098).
func TestLintAnnotateWritesTheReviewCopy(t *testing.T) {
	paper := t.TempDir()
	source := "\\documentclass[english]{article}\n\\begin{document}\n\\includegraphics{plot}\n\\end{document}\n"
	if err := os.WriteFile(filepath.Join(paper, "main.tex"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(t.TempDir(), "review")
	var out bytes.Buffer
	status := Run(repositoryRoot(t), []string{"lint", "--accessibility", paper, "--output", filepath.Join(paper, "none"), "--annotate", copied}, &out, os.Stderr)
	if status != 0 || !strings.Contains(out.String(), "Annotated copy: "+copied+" (1 marks in the source, 0 listed only in REVIEW.md)") {
		t.Errorf("status %d, report:\n%s", status, out.String())
	}
	data, err := os.ReadFile(filepath.Join(copied, "main.tex"))
	if err != nil || !strings.Contains(string(data), "\\includegraphics[alt={TODO: describe plot}]{plot}") {
		t.Errorf("copy %q %v", data, err)
	}
}

// TestLintReviewPageWritesThePageAndRefusesAForeignDirectory: --review-page DIR writes the page and
// says so; a non-empty directory that is not an earlier page is refused and left alone.
func TestLintReviewPageWritesThePageAndRefusesAForeignDirectory(t *testing.T) {
	paper := t.TempDir()
	source := "\\documentclass{article}\n\\begin{document}\n\\includegraphics{plot}\n\\end{document}\n"
	if err := os.WriteFile(filepath.Join(paper, "main.tex"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(paper, "none")
	page := filepath.Join(t.TempDir(), "review")
	root := repositoryRoot(t)
	var out bytes.Buffer
	status := Run(root, []string{"lint", "--accessibility", paper, "--output", output, "--review-page", page}, &out, os.Stderr)
	want := "Review page: " + filepath.Join(page, "index.html") + " (2 items, 1 figure groups)"
	if status != 0 || !strings.Contains(out.String(), want) {
		t.Errorf("status %d, report:\n%s", status, out.String())
	}
	data, err := os.ReadFile(filepath.Join(page, "index.html"))
	if err != nil || !strings.Contains(string(data), `name="generator" content="relatex lint review"`) {
		t.Errorf("page %q, %v", data, err)
	}
	if status := Run(root, []string{"lint", "--accessibility", paper, "--output", output, "--review-page", page}, &out, os.Stderr); status != 0 {
		t.Errorf("an earlier review page was not replaced: status %d", status)
	}
	foreign := t.TempDir()
	keep := filepath.Join(foreign, "keep.txt")
	if err := os.WriteFile(keep, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if status := Run(root, []string{"lint", "--accessibility", paper, "--output", output, "--review-page", foreign}, &out, os.Stderr); status == 0 {
		t.Error("a foreign directory was not refused")
	}
	if data, err := os.ReadFile(keep); err != nil || string(data) != "mine\n" {
		t.Errorf("the foreign directory changed: %q, %v", data, err)
	}
}

// A reviewer's notes beside the pictures of a review page stay when the page is made again.
func TestAnotherReviewPageLeavesTheReviewersFiles(t *testing.T) {
	page := t.TempDir()
	for name, text := range map[string]string{
		"index.html":   `<meta name="generator" content="` + a11ylint.ReviewPageGenerator + `"><img src="figs/a&amp;b.svg" alt=""><img src="crops/p1.png" alt="">`,
		"figs/a&b.svg": "shown", "figs/notes.txt": "mine", "crops/p1.png": "shown",
	} {
		path := filepath.Join(page, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	if err := prepareReviewPage(page); err != nil {
		t.Fatal(err)
	}
	left := []string{}
	_ = filepath.WalkDir(page, func(path string, _ os.DirEntry, _ error) error {
		name, _ := filepath.Rel(page, path)
		left = append(left, name)
		return nil
	})
	if strings.Join(left, " ") != ". figs figs/notes.txt" {
		t.Errorf("left: %v", left)
	}
}

// TestPatchStatsCountsSuggestionsNotReaddedLines: a last line re-added only for its newline is not
// an edit; a replacement is one; each file header counts once.
func TestPatchStatsCountsSuggestionsNotReaddedLines(t *testing.T) {
	diff := "--- a/main.tex\n+++ b/main.tex\n@@ -1,2 +1,3 @@\n a\n-b\n\\ No newline at end of file\n+b\n+x\n\\ No newline at end of file\n" +
		"--- a/other.tex\n+++ b/other.tex\n@@ -1,1 +1,1 @@\n-old\n+new\n"
	if edits, files := patchStats(diff); edits != 2 || files != 2 {
		t.Errorf("edits %d, files %d", edits, files)
	}
}

// TestCountTextPluralises: a count of one takes the singular, zero and more the plural.
func TestCountTextPluralises(t *testing.T) {
	cases := []struct {
		count int
		noun  string
		want  string
	}{
		{0, "edit", "0 edits"}, {1, "edit", "1 edit"}, {2, "edit", "2 edits"},
		{0, "file", "0 files"}, {1, "file", "1 file"}, {2, "file", "2 files"},
		{1, "source file", "1 source file"}, {2, "source file", "2 source files"},
		{1, "item", "1 item"}, {2, "item", "2 items"},
	}
	for _, c := range cases {
		if got := countText(c.count, c.noun); got != c.want {
			t.Errorf("countText(%d, %q) = %q, want %q", c.count, c.noun, got, c.want)
		}
	}
}

// TestLintReportPluralisesTheAuthorItems: one item is "1 item", two are "2 items".
func TestLintReportPluralisesTheAuthorItems(t *testing.T) {
	item := a11ylint.Item{File: "main.tex", Line: 3, Kind: "colour", Message: "m", Fix: "f"}
	text := lintReport([]a11ylint.Item{item}, "", false)
	if !strings.Contains(text, "1 item only the author can supply (1 colour)") {
		t.Errorf("one item:\n%s", text)
	}
	text = lintReport([]a11ylint.Item{item, {File: "main.tex", Line: 4, Kind: "figure", Message: "m", Fix: "f"}}, "", false)
	if !strings.Contains(text, "2 items only the author can supply (1 colour, 1 figure)") {
		t.Errorf("two items:\n%s", text)
	}
}
