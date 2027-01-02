package resourcestager

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackageDigestOfOwnPackageReadsSources(t *testing.T) {
	directory := t.TempDir()
	write(t, directory, "a.go", "package a\n")
	write(t, directory, "a_test.go", "ignored")
	got, err := packageDigest("x/y|"+directory+"|"+modulePrefix+"v0.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	want, err := hashFile(filepath.Join(directory, "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if got != hashString(filepath.Base("a.go")+":"+want) {
		t.Fatalf("packageDigest = %q", got)
	}
	withGlue, err := packageDigest(pipelinePath+"|ignored|"+modulePrefix+"v0.0.0", []string{filepath.Join(directory, "a.go")})
	if err != nil || withGlue != got {
		t.Fatalf("pipeline packageDigest = %q, %v (want %q)", withGlue, err, got)
	}
	if short, err := packageDigest("a|b", nil); err != nil || short != "a@" {
		t.Fatalf("short packageDigest = %q, %v", short, err)
	}
}

// fakeRepo is a minimal repository whose Go module holds every anchored pipeline package.
func fakeRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "VERSION", "1\n")
	write(t, root, "tex/main.sty", "sty")
	write(t, root, "tex/.hidden/x.sty", "hidden")
	write(t, root, "schemas/s.json", "{}")
	write(t, root, "profiles/p.json", "{}")
	write(t, root, "extensions/drawings/d.sty", "d")
	write(t, root, "lib/relatex/x.rb", "ruby")
	write(t, root, "lib/relatex/axe/axe.js", "js")
	write(t, root, "go/go.mod", "module github.com/sarielhp/relatex\n\ngo 1.21\n")
	for _, pkg := range []string{
		"pipeline", "input", "engine", "texsandbox", "papersource", "area/core", "layout",
		"synchronize", "exportwriter", "bundle", "browser", "pdfua", "pdftag", "split",
		"command", "fspath", "ojson", "stagefail",
	} {
		write(t, root, "go/internal/"+pkg+"/"+filepath.Base(pkg)+".go", "package "+filepath.Base(pkg)+"\n")
	}
	return root
}

func missing(path string) bool {
	_, err := os.Stat(path)
	return os.IsNotExist(err)
}

func TestStageFakeRepository(t *testing.T) {
	root := fakeRepo(t)
	count, err := Stage(root)
	if err != nil {
		t.Fatal(err)
	}
	if count != 6 {
		t.Fatalf("Stage copied %d files, want 6", count)
	}
	target := filepath.Join(root, dataDir)
	data, err := os.ReadFile(filepath.Join(target, "tex", "main.sty"))
	if err != nil || string(data) != "sty" {
		t.Fatalf("staged tex/main.sty = %q, %v", data, err)
	}
	if !missing(filepath.Join(target, "lib", "relatex", "x.rb")) {
		t.Fatal("Ruby file staged")
	}
	if !missing(filepath.Join(target, "tex", ".hidden")) {
		t.Fatal("hidden tree staged")
	}
	digests, err := os.ReadFile(filepath.Join(target, "stage-sources.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"input", "engine", "reconcile", "layout", "synchronize", "export", "publish"} {
		if !strings.Contains(string(digests), `"`+stage+`": "`) {
			t.Fatalf("stage-sources.json lacks %s: %s", stage, digests)
		}
	}
	write(t, root, "go/internal/resources/data/stale.txt", "stale")
	if _, err = Stage(root); err != nil {
		t.Fatal(err)
	}
	if !missing(filepath.Join(target, "stale.txt")) {
		t.Fatal("second Stage kept stale file")
	}
}

func TestStageWithoutTreesFails(t *testing.T) {
	if _, err := Stage(t.TempDir()); err == nil {
		t.Fatal("Stage accepted a repository without tex/")
	}
}

func TestFailingPathsReportErrors(t *testing.T) {
	module := t.TempDir()
	if err := os.WriteFile(filepath.Join(module, "go.mod"), []byte("module github.com/sarielhp/relatex\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := packageParts(module, []string{"./internal/missing"}, nil); err == nil {
		t.Fatal("packageParts accepted a missing anchor")
	}
	if _, err := goList(module, []string{"./internal/missing"}); err == nil {
		t.Fatal("goList accepted a missing package")
	}
	if _, err := hashFile(filepath.Join(module, "absent")); err == nil {
		t.Fatal("hashFile accepted a missing file")
	}
	if _, err := sourceFiles(filepath.Join(module, "absent")); err == nil {
		t.Fatal("sourceFiles accepted a missing directory")
	}
	if _, err := walkTree(module, "absent", func(string) bool { return true }); err == nil {
		t.Fatal("walkTree accepted a missing tree")
	}
	if err := copyFile(module, t.TempDir(), "absent"); err == nil {
		t.Fatal("copyFile accepted a missing source")
	}
	target := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := clearTarget(target); err == nil {
		t.Fatal("clearTarget accepted a regular file target")
	}
}

func TestClearTargetCreatesMissingDirectory(t *testing.T) {
	target := filepath.Join(t.TempDir(), "nested", dataDir)
	if err := clearTarget(target); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		t.Fatalf("clearTarget did not create %s: %v", target, err)
	}
	if !strings.Contains(target, dataDir) {
		t.Fatalf("target %q does not end in %q", target, dataDir)
	}
}
