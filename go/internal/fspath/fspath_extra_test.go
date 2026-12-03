package fspath

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

func TestNativePathWrappers(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "sub", "a.tex")
	if !Inside(root, file) || Inside(root, root) || !Within(root, file) || !Within(root, root) {
		t.Fatalf("Inside/Within disagree on %q below %q", file, root)
	}
	if got := Name(root, file); got != "sub/a.tex" {
		t.Errorf("Name = %q", got)
	}
	if got, ok := Cut(root, file); !ok || got != "sub/a.tex" {
		t.Errorf("Cut below root = %q, %v", got, ok)
	}
	outside := filepath.Join(filepath.Dir(root), "elsewhere.tex")
	if got, ok := Cut(root, outside); ok || got != filepath.ToSlash(outside) {
		t.Errorf("Cut outside root = %q, %v", got, ok)
	}
	if got := Slash(filepath.Join("a", "b")); got != "a/b" {
		t.Errorf("Slash = %q", got)
	}
	if !Equal(root, root) || Equal(root, file) {
		t.Error("Equal compares spellings")
	}
}

func TestExtname(t *testing.T) {
	for path, want := range map[string]string{
		"paper.tex":      ".tex",
		"dir.tar.gz":     ".gz",
		"a.":             "",
		"a":              "",
		".bashrc":        "",
		"dir.d/file":     "",
		"dir/file.aux":   ".aux",
		"..a":            "",
		"dir/.hidden.js": ".js",
	} {
		if got := Extname(path); got != want {
			t.Errorf("Extname(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestRealResolvesSymlinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.tex")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.tex")
	if runtime.GOOS != "windows" {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if got, err := Real(link); err != nil || got != target {
			t.Errorf("Real(link) = %q, %v", got, err)
		}
	}
	if _, err := Real(filepath.Join(dir, "missing")); err == nil {
		t.Error("Real of a missing path succeeded")
	}
}

func TestHomeHelpersOutsideHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if got := ExpandHome("relative/path"); got != "relative/path" {
		t.Errorf("ExpandHome(relative) = %q", got)
	}
	if got := Abbreviate(filepath.Join(filepath.Dir(home), "other", "a.log")); got == "~/" || got == "" {
		t.Errorf("Abbreviate outside home = %q", got)
	}
	if got := Abbreviate(home); got != home {
		t.Errorf("Abbreviate(home) = %q, want the path itself", got)
	}
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	if got := Abbreviate(filepath.Join(home, "a.log")); got != filepath.Join(home, "a.log") {
		t.Errorf("Abbreviate without a home = %q", got)
	}
}

func TestLostRaceRecognizesExistingTargets(t *testing.T) {
	target := t.TempDir()
	if !LostRace(fs.ErrExist, target) || !LostRace(syscall.ENOTEMPTY, target) || !LostRace(syscall.EEXIST, target) {
		t.Error("an existing or non-empty target is a lost race")
	}
	if LostRace(errors.New("denied"), filepath.Join(target, "missing")) {
		t.Error("an unrelated error is no lost race")
	}
}

func TestExpandHomeWithoutHome(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	if got := ExpandHome("~/styles"); got != "~/styles" {
		t.Errorf("ExpandHome without a home = %q", got)
	}
}

func TestReplaceRetryHelpers(t *testing.T) {
	if got := targetLock(filepath.Join("a", "b")); got != targetLock(filepath.Join("A", "B")) {
		t.Error("targetLock keeps one lock per target")
	}
	inUseErr := &inUse{err: fs.ErrPermission}
	if !errors.Is(inUseErr, ErrInUse) || !errors.Is(inUseErr, fs.ErrPermission) {
		t.Errorf("inUse unwraps its cause and ErrInUse: %v", inUseErr)
	}
	if got := inUseErr.Error(); got == "" || got == ErrInUse.Error() {
		t.Errorf("inUse message = %q", got)
	}
	if !sharingViolation(fs.ErrPermission) || sharingViolation(errors.New("other")) {
		t.Error("only a permission error is a sharing violation")
	}
	if retriable(fs.ErrPermission) && runtime.GOOS != "windows" {
		t.Error("Unix replaces never retry")
	}
}
