package authordir

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A failed write takes back the files written before it: a changed one gets its content back, a new
// one goes away.
func TestWriteFilesKeepsAllOrNone(t *testing.T) {
	directory := t.TempDir()
	changed, created, blocked := filepath.Join(directory, "a"), filepath.Join(directory, "b"), filepath.Join(directory, "c")
	if err := os.WriteFile(changed, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(blocked, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := []File{}
	for _, path := range []string{changed, created, blocked} {
		files = append(files, File{Path: path, Pattern: ".t-*", Data: []byte("after")})
	}
	if err := WriteFiles(files); err == nil {
		t.Fatal("writing over a directory succeeded")
	}
	if got, err := os.ReadFile(changed); err != nil || string(got) != "before" {
		t.Errorf("the changed file holds %q, %v", got, err)
	}
	if _, err := os.Stat(created); !os.IsNotExist(err) {
		t.Errorf("the new file stayed: %v", err)
	}
	if err := WriteFiles(files[:2]); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(created); err != nil || string(got) != "after" {
		t.Errorf("the new file holds %q, %v", got, err)
	}
}

// An edit of content the file no longer has is refused, and no file of the group is written.
func TestWriteFilesRefusesAnEditOfOlderContent(t *testing.T) {
	directory := t.TempDir()
	first, second := filepath.Join(directory, "a"), filepath.Join(directory, "b")
	missing, before := "", "before"
	files := []File{{Path: first, Pattern: ".t-*", Data: []byte("new"), Base: &missing}, {Path: second, Pattern: ".t-*", Data: []byte("new"), Base: &before}}
	if err := os.WriteFile(second, []byte("someone else's"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFiles(files); err == nil || !strings.Contains(err.Error(), "was changed by someone else") {
		t.Errorf("the edit of older content was not refused: %v", err)
	}
	if got, err := os.ReadFile(second); err != nil || string(got) != "someone else's" {
		t.Errorf("the changed file holds %q, %v", got, err)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Errorf("the other file was written: %v", err)
	}
	if err := os.WriteFile(second, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFiles(files); err != nil {
		t.Errorf("an edit of the present content: %v", err)
	}
	if err := WriteFiles(files[:1]); err == nil {
		t.Error("a file made in the meantime was replaced")
	}
}

// A file reached through symbolic links keeps the links and its permissions, also when it does not exist
// yet and when the group's write is taken back.
func TestWritesKeepLinksAndPermissions(t *testing.T) {
	directory := t.TempDir()
	shared, paper := filepath.Join(directory, "shared"), filepath.Join(directory, "paper")
	target, link, outer := filepath.Join(shared, "kept"), filepath.Join(paper, "link"), filepath.Join(directory, "outer")
	fresh, dangling := filepath.Join(shared, "new", "fresh"), filepath.Join(paper, "dangling")
	for _, made := range []error{
		os.Mkdir(shared, 0o755), os.Mkdir(paper, 0o755), os.WriteFile(target, []byte("before"), 0o600), os.Chmod(target, 0o600),
	} {
		if made != nil {
			t.Fatal(made)
		}
	}
	for from, to := range map[string]string{link: "../shared/kept", outer: link, dangling: "../shared/new/fresh"} {
		if err := os.Symlink(to, from); err != nil {
			t.Skip("no symbolic links here: ", err)
		}
	}
	files := []File{{Path: outer, Pattern: ".t-*", Data: []byte("after")}, {Path: dangling, Pattern: ".t-*", Data: []byte("after")}}
	check := func(when, want string) {
		t.Helper()
		if got, err := os.ReadFile(target); err != nil || string(got) != want {
			t.Errorf("%s: the target holds %q, %v", when, got, err)
		}
		if info, err := os.Stat(target); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Errorf("%s: mode %v, %v", when, info.Mode(), err)
		}
		for _, path := range []string{link, outer, dangling} {
			if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
				t.Errorf("%s: %s is no link any more: %v", when, path, err)
			}
		}
	}
	if err := WriteFiles(append(files, File{Path: directory, Data: []byte("x")})); err == nil {
		t.Fatal("writing over a directory succeeded")
	}
	check("taken back", "before")
	if _, err := os.Stat(fresh); !os.IsNotExist(err) {
		t.Errorf("the new file stayed: %v", err)
	}
	if err := WriteFiles(files); err != nil {
		t.Fatal(err)
	}
	check("written", "after")
	if got, err := os.ReadFile(fresh); err != nil || string(got) != "after" {
		t.Errorf("the new file holds %q, %v", got, err)
	}
	if err := os.Symlink("circle", filepath.Join(directory, "circle")); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(filepath.Join(directory, "circle"), ".t-*", nil); err == nil || !strings.Contains(err.Error(), "too many") {
		t.Errorf("a link to itself: %v", err)
	}
}
