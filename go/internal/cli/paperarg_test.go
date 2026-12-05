package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/figdesc"
)

// A .tex positional argument to lint, alt and review is the paper's directory with that file as
// the main file, as convert and doctor already take it; any other file is refused cleanly.
func TestPaperArgTexFileDirectoryAndOtherFile(t *testing.T) {
	directory := t.TempDir()
	for _, name := range []string{"paper.tex", "Paper.TEX"} {
		file := filepath.Join(directory, name)
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if dir, main := paperArg(file); dir != directory || main != name {
			t.Errorf("paperArg(%q) = %q, %q; want %q, %q", file, dir, main, directory, name)
		}
		if !isTexFile(file) {
			t.Errorf("isTexFile(%q) = false", file)
		}
	}
	if dir, main := paperArg(directory); dir != directory || main != "" {
		t.Errorf("paperArg(directory) = %q, %q", dir, main)
	}
	missing := filepath.Join(directory, "absent.tex")
	if dir, main := paperArg(missing); dir != missing || main != "" {
		t.Errorf("paperArg(missing) = %q, %q; want the path unchanged", dir, main)
	}
	other := filepath.Join(directory, "notes.txt")
	if err := os.WriteFile(other, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	message := ""
	func() {
		defer func() {
			if value := recover(); value != nil {
				if failure, ok := value.(usageFailure); ok {
					message = failure.message
				}
			}
		}()
		paperArg(other)
	}()
	if !strings.Contains(message, "expected a paper directory or a .tex file") ||
		strings.Contains(message, "not a directory") || strings.Contains(message, "cache/") {
		t.Errorf("paperArg(other file) message = %q", message)
	}
}

func writePaperTex(t *testing.T, directory, name, source string) string {
	t.Helper()
	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLintAcceptsATexFile(t *testing.T) {
	paper := t.TempDir()
	source := "\\documentclass{article}\n\\begin{document}\n\\includegraphics{plot}\n\\end{document}\n"
	main := writePaperTex(t, paper, "main.tex", source)
	writePaperTex(t, paper, "other.tex", "\\documentclass{article}\n\\begin{document}\ntext\n\\end{document}\n")
	output := filepath.Join(paper, "none")
	status, stdout, _ := run(t, "lint", "--accessibility", main, "--output", output)
	if status != 0 || !strings.Contains(stdout, "main.tex:3: figure: figure plot has no description") {
		t.Errorf("lint paper.tex: status %d, report:\n%s", status, stdout)
	}
	// An explicit --main wins over the file named positionally.
	status, stdout, _ = run(t, "lint", "--accessibility", filepath.Join(paper, "other.tex"), "--main", "main.tex", "--output", output)
	if status != 0 || !strings.Contains(stdout, "main.tex:3: figure: figure plot has no description") {
		t.Errorf("lint --main main.tex other.tex: status %d, report:\n%s", status, stdout)
	}
	// A non-.tex file is refused without an internal path.
	other := writePaperTex(t, paper, "notes.txt", "notes")
	status, _, stderr := run(t, "lint", "--accessibility", other, "--output", output)
	if status == 0 || !strings.Contains(stderr, "expected a paper directory or a .tex file") ||
		strings.Contains(stderr, "not a directory") || strings.Contains(stderr, "cache/") {
		t.Errorf("lint notes.txt: status %d, stderr:\n%s", status, stderr)
	}
}

func TestLintHelpHasNoDecisionJargon(t *testing.T) {
	status, stdout, _ := run(t, "lint", "--help")
	if status != 0 || !strings.Contains(stdout, "--annotate") || strings.Contains(stdout, "(decision 098)") {
		t.Errorf("lint help: status %d, stdout:\n%s", status, stdout)
	}
}

func TestAltAndReviewAcceptATexFile(t *testing.T) {
	paper := t.TempDir()
	main := writePaperTex(t, paper, "main.tex", "\\documentclass{article}\n\\begin{document}\nx\n\\end{document}\n")
	place := newAltPlace(repositoryRoot(t), []string{main}, "")
	if place.directory != paper || place.main != "main.tex" {
		t.Errorf("newAltPlace(paper.tex) = %q, %q; want %q, main.tex", place.directory, place.main, paper)
	}
	text := "[figs.a]\nalt = \"Drafted.\"\nprovenance = \"model\"\n"
	if err := authordir.Ensure(filepath.Join(paper, figdesc.FileName)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paper, figdesc.FileName), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	commandResult("alt", "set", "a", main, "--long", "A longer text.")
	commandResult("alt", "accept", "--all", main)
	sidecar, err := figdesc.Read(filepath.Join(paper, figdesc.FileName))
	if err != nil || sidecar.Entries["a"].Provenance != figdesc.Reviewed || sidecar.Entries["a"].Long != "A longer text." {
		t.Fatalf("sidecar after alt with paper.tex: %+v, %v", sidecar.Entries["a"], err)
	}
	review := "[review]\n[figs.\"a\"]\nalt = \"Drafted.\"\nlong = \"\"\nshown = \"Drafted.\"\nshown_long = \"\"\nsha256 = \"\"\n"
	saved := filepath.Join(paper, "saved.toml")
	if err := os.WriteFile(saved, []byte(review), 0o644); err != nil {
		t.Fatal(err)
	}
	commandResult("alt", "import", saved, main)
	t.Setenv("RELATEX_PROJECTS_DIR", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if paperPage := reviewPaper(repositoryRoot(t), main, ""); paperPage.Dir != paper || paperPage.Name != filepath.Base(paper) {
		t.Errorf("reviewPaper(paper.tex) = %#v, want dir %q", paperPage, paper)
	}
	if names, directory := splitDirectory([]string{"a", main}, ".", false); len(names) != 1 || directory != main {
		t.Errorf("splitDirectory(a, paper.tex) = %v, %q", names, directory)
	}
}
