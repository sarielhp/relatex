package input

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// linkedSource is a paper directory with one extra entry made by add, captured into a stage.
func linkedSource(t *testing.T, add func(source, outside string) error) *Archive {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join(root, "paper")
	outside := filepath.Join(root, "outside")
	for _, directory := range []string{filepath.Join(source, "sub"), outside, filepath.Join(root, "stage")} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{filepath.Join(source, "main.tex"): "\\documentclass{article}\n\\begin{document}x\\end{document}\n",
		filepath.Join(source, "sub", "body.tex"): "body\n", filepath.Join(outside, "secret.tex"): "secret\n"}
	for path, text := range files {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := add(source, outside); err != nil {
		t.Fatal(err)
	}
	return Capture(source, filepath.Join(root, "stage"), "main.tex", nil, Companions)
}

func paths(archive *Archive) map[string]bool {
	found := map[string]bool{}
	for _, file := range archive.Manifest["files"].([]any) {
		found[file.(map[string]any)["path"].(string)] = true
	}
	return found
}

func onlySkip(t *testing.T, archive *Archive, path, code string) {
	t.Helper()
	skipped, _ := archive.Manifest["skipped"].([]any)
	if len(skipped) != 1 {
		t.Fatalf("skipped: %v", skipped)
	}
	entry := skipped[0].(map[string]any)
	if entry["path"] != path || entry["code"] != code {
		t.Fatalf("skipped: %v", entry)
	}
	if paths(archive)[path] {
		t.Fatalf("%s kept", path)
	}
}

func assertSkipReason(t *testing.T, archive *Archive, reason string) {
	t.Helper()
	skipped, _ := archive.Manifest["skipped"].([]any)
	if entry := skipped[0].(map[string]any); entry["reason"] != reason {
		t.Fatalf("reason: %v", entry)
	}
}

// An editor's lock file (Emacs .#main.tex) is a dangling link: skipped with a warning.
func TestDanglingSymlinkIsSkipped(t *testing.T) {
	archive := linkedSource(t, func(source, _ string) error {
		return os.Symlink("user@host.1234", filepath.Join(source, ".#main.tex"))
	})
	onlySkip(t, archive, ".#main.tex", "input.symlink_skipped")
}

// A link to a file inside the source is kept under its own name with the target's bytes.
func TestSymlinkInsideTheSourceIsKept(t *testing.T) {
	archive := linkedSource(t, func(source, _ string) error {
		return os.Symlink("sub/body.tex", filepath.Join(source, "alias.tex"))
	})
	if _, ok := archive.Manifest["skipped"]; ok || !paths(archive)["alias.tex"] {
		t.Fatalf("manifest: %v", archive.Manifest)
	}
	data, err := os.ReadFile(filepath.Join(archive.Directory, "files", "alias.tex"))
	if err != nil || string(data) != "body\n" {
		t.Fatalf("alias: %q %v", data, err)
	}
}

// A link to a file outside the source is dereferenced and kept under the link's name.
func TestSymlinkOutsideTheSourceIsKept(t *testing.T) {
	archive := linkedSource(t, func(source, outside string) error {
		return os.Symlink(filepath.Join(outside, "secret.tex"), filepath.Join(source, "secret.tex"))
	})
	if _, ok := archive.Manifest["skipped"]; ok || !paths(archive)["secret.tex"] {
		t.Fatalf("manifest: %v", archive.Manifest)
	}
	data, err := os.ReadFile(filepath.Join(archive.Directory, "files", "secret.tex"))
	if err != nil || string(data) != "secret\n" {
		t.Fatalf("secret: %q %v", data, err)
	}
}

// A link to a directory outside the source is walked, including its subdirectories and links.
func TestSymlinkToADirectoryOutsideTheSourceIsWalked(t *testing.T) {
	archive := linkedSource(t, func(source, outside string) error {
		files := map[string]string{
			filepath.Join(outside, "shared", "prefix.tex"):      "prefix\n",
			filepath.Join(outside, "shared", "sub", "body.tex"): "nested\n",
			filepath.Join(outside, "shared", "qed_duck.svg"):    "<svg/>\n",
		}
		for path, text := range files {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				return err
			}
		}
		if err := os.Symlink("qed_duck.svg", filepath.Join(outside, "shared", "qed_duck_p1.svg")); err != nil {
			return err
		}
		return os.Symlink(filepath.Join(outside, "shared"), filepath.Join(source, "shared"))
	})
	if _, ok := archive.Manifest["skipped"]; ok {
		t.Fatalf("manifest: %v", archive.Manifest)
	}
	kept := paths(archive)
	for _, name := range []string{"shared/prefix.tex", "shared/sub/body.tex", "shared/qed_duck.svg", "shared/qed_duck_p1.svg"} {
		if !kept[name] {
			t.Fatalf("%s not kept: %v", name, kept)
		}
	}
	data, err := os.ReadFile(filepath.Join(archive.Directory, "files", "shared", "qed_duck_p1.svg"))
	if err != nil || string(data) != "<svg/>\n" {
		t.Fatalf("nested link: %q %v", data, err)
	}
}

// A link back to an ancestor directory is a cycle: skipped, never walked.
func TestSymlinkToAnAncestorIsSkipped(t *testing.T) {
	archive := linkedSource(t, func(source, _ string) error {
		if err := os.MkdirAll(filepath.Join(source, "a"), 0o755); err != nil {
			return err
		}
		return os.Symlink("..", filepath.Join(source, "a", "back"))
	})
	onlySkip(t, archive, "a/back", "input.symlink_skipped")
	assertSkipReason(t, archive, "symbolic link cycle")
}

func TestSymlinkCycleToTheSourceIsSkipped(t *testing.T) {
	archive := linkedSource(t, func(source, _ string) error {
		return os.Symlink(".", filepath.Join(source, "loop"))
	})
	onlySkip(t, archive, "loop", "input.symlink_skipped")
	assertSkipReason(t, archive, "symbolic link cycle")
}

// A requested main that was skipped reports why instead of only that it is missing.
func TestSkippedMainReportsItsReason(t *testing.T) {
	root := t.TempDir()
	source, stage := filepath.Join(root, "paper"), filepath.Join(root, "stage")
	for _, directory := range []string{source, stage} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("absent.tex", filepath.Join(source, "main.tex")); err != nil {
		t.Fatal(err)
	}
	got := raceFailure(func() { Capture(source, stage, "main.tex", nil, Companions) })
	if !strings.HasPrefix(got, "Requested main ") || !strings.Contains(got, "dangling symbolic link") {
		t.Fatalf("skipped main: %q", got)
	}
}

// A file whose name holds a backslash cannot be stored portably: skipped with a warning naming it.
func TestBackslashNameIsSkipped(t *testing.T) {
	archive := linkedSource(t, func(source, _ string) error {
		return os.WriteFile(filepath.Join(source, `ignoring the wor\ETC.`), []byte("x\n"), 0o644)
	})
	onlySkip(t, archive, `ignoring the wor\ETC.`, "input.name_skipped")
}

// Exclusions named through a symlinked parent directory still match entries under the real input root.
func TestExclusionsThroughSymlinkedParentAreExcluded(t *testing.T) {
	root := t.TempDir()
	realParent := filepath.Join(root, "real", "book")
	source := filepath.Join(realParent, "ch")
	stage := filepath.Join(root, "stage")
	for _, dir := range []string{filepath.Join(source, "html"), stage} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(source, "main.tex"):         "\\documentclass{article}\n\\begin{document}x\\end{document}\n",
		filepath.Join(source, "html", "idx.html"): "<html/>\n",
		filepath.Join(source, "main.epub"):        "zip\n",
		filepath.Join(source, "main-tagged.pdf"):  "pdf\n",
	}
	for path, text := range files {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	linkedParent := filepath.Join(root, "book")
	if err := os.Symlink(realParent, linkedParent); err != nil {
		t.Fatal(err)
	}
	linkedSourceDir := filepath.Join(linkedParent, "ch")
	exclusions := []string{
		filepath.Join(linkedSourceDir, "html"),
		filepath.Join(linkedSourceDir, "main.epub"),
		filepath.Join(linkedSourceDir, "main-tagged.pdf"),
		filepath.Join(linkedSourceDir, "missing", "future.txt"),
	}
	archive := Capture(source, stage, "main.tex", exclusions, Companions)
	got := paths(archive)
	if !got["main.tex"] || got["html/idx.html"] || got["main.epub"] || got["main-tagged.pdf"] {
		t.Fatalf("captured paths = %v, want only main.tex", got)
	}
}

// Excluding a symlinked leaf inside the source omits the symlink itself without excluding its target.
func TestExcludedSymlinkLeafKeepsItsTarget(t *testing.T) {
	root := t.TempDir()
	realParent := filepath.Join(root, "real", "book")
	source := filepath.Join(realParent, "ch")
	stage := filepath.Join(root, "stage")
	for _, dir := range []string{filepath.Join(source, "figs"), stage} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, text := range map[string]string{
		filepath.Join(source, "main.tex"):      "\\documentclass{article}\n\\begin{document}x\\end{document}\n",
		filepath.Join(source, "figs", "a.pdf"): "pdf\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("figs", filepath.Join(source, "alias")); err != nil {
		t.Fatal(err)
	}
	linkedParent := filepath.Join(root, "book")
	if err := os.Symlink(realParent, linkedParent); err != nil {
		t.Fatal(err)
	}
	archive := Capture(source, stage, "main.tex", []string{filepath.Join(linkedParent, "ch", "alias")}, Companions)
	got := paths(archive)
	if !got["main.tex"] || !got["figs/a.pdf"] || got["alias/a.pdf"] {
		t.Fatalf("captured paths = %v, want main.tex and figs/a.pdf only", got)
	}
}
