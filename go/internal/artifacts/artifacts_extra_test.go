package artifacts

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
)

func writeArtifact(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func expectPanic(t *testing.T, want string, run func()) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatalf("expected panic containing %q", want)
		}
		if !strings.Contains(recoveredString(recovered), want) {
			t.Fatalf("panic = %v, want containing %q", recovered, want)
		}
	}()
	run()
}

func recoveredString(value any) string {
	if err, ok := value.(error); ok {
		return err.Error()
	}
	return ""
}

func TestResolverResolveSourceAndTranslate(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "figures", "a.pdf")
	writeArtifact(t, source, "%PDF-1.7 fixture")
	digest := command.FileDigest(source)
	producer := filepath.Join(root, "build")
	target := filepath.Join(root, "out")
	r := New(root, map[string]string{"figures/a.pdf": digest},
		map[string]string{producer: target, filepath.Join(producer, "deep"): filepath.Join(root, "deep-out")})

	if got := r.Resolve("figures//a.pdf"); got != source {
		t.Fatalf("Resolve = %q, want %q", got, source)
	}
	info := r.SourceRecord("figures/a.pdf")
	if info.File != "figures/a.pdf" || info.SHA256 != digest || info.Bytes != int64(len("%PDF-1.7 fixture")) {
		t.Fatalf("SourceRecord = %+v", info)
	}
	identity, err := canonjson.Marshal([]any{"figures/a.pdf", digest})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(identity)
	if want := "source:" + hex.EncodeToString(sum[:]); info.ID != want {
		t.Fatalf("SourceRecord ID = %q, want %q", info.ID, want)
	}
	if got := r.Source("figures/a.pdf"); got["file"] != "figures/a.pdf" || got["sha256"] != digest {
		t.Fatalf("Source = %v", got)
	}

	if got := r.Translate(filepath.Join(producer, "deep", "page-1.png"), ""); got != filepath.Join(root, "deep-out", "page-1.png") {
		t.Fatalf("Translate longest prefix = %q", got)
	}
	if got := r.Translate(producer, root); got != target+string(filepath.Separator) {
		t.Fatalf("Translate exact prefix = %q", got)
	}
	if got := r.Translate("page-2.png", producer); got != filepath.Join(target, "page-2.png") {
		t.Fatalf("Translate relative = %q", got)
	}
	unmapped := filepath.Join(root, "elsewhere", "x.txt")
	if got := r.Translate(unmapped, ""); got != unmapped {
		t.Fatalf("Translate unmapped = %q, want %q", got, unmapped)
	}
}

func TestResolverRefusesUnsafeUninventoriedChangedAndEscapingArtifacts(t *testing.T) {
	root := t.TempDir()
	writeArtifact(t, filepath.Join(root, "good.txt"), "good")
	writeArtifact(t, filepath.Join(root, "changed.txt"), "changed")
	digest := command.FileDigest(filepath.Join(root, "good.txt"))
	r := New(root, map[string]string{"good.txt": digest, "changed.txt": strings.Repeat("0", 64), "escape.txt": digest}, nil)

	expectPanic(t, "Uninventoried artifact: missing.txt", func() { r.Resolve("missing.txt") })
	expectPanic(t, "Changed artifact: changed.txt", func() { r.Resolve("changed.txt") })
	expectPanic(t, "Unsafe logical artifact name", func() { r.Resolve("../good.txt") })
	expectPanic(t, "Unsafe logical artifact name", func() { Relative("a//b") })

	outside := filepath.Join(t.TempDir(), "outside.txt")
	writeArtifact(t, outside, "outside")
	if err := os.Symlink(outside, filepath.Join(root, "escape.txt")); err != nil {
		t.Fatal(err)
	}
	expectPanic(t, "Artifact escapes immutable root", func() { r.Resolve("escape.txt") })
	expectPanic(t, "no such file or directory", func() { New(filepath.Join(root, "absent"), nil, nil) })
}

func TestFileManifestInventoriesRegularFilesAndSkipsDotEntries(t *testing.T) {
	root := t.TempDir()
	writeArtifact(t, filepath.Join(root, "a.txt"), "a")
	writeArtifact(t, filepath.Join(root, "sub", "b.txt"), "b")
	writeArtifact(t, filepath.Join(root, ".hidden"), "hidden")
	writeArtifact(t, filepath.Join(root, ".git", "config"), "config")
	if err := os.Symlink(filepath.Join(root, "sub"), filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	manifest := FileManifest(root)
	want := map[string]string{"a.txt": command.FileDigest(filepath.Join(root, "a.txt")),
		filepath.ToSlash(filepath.Join("sub", "b.txt")): command.FileDigest(filepath.Join(root, "sub", "b.txt"))}
	if len(manifest) != len(want) {
		t.Fatalf("FileManifest = %v, want %v", manifest, want)
	}
	for name, digest := range want {
		if manifest[name] != digest {
			t.Fatalf("FileManifest[%q] = %v, want %q", name, manifest[name], digest)
		}
	}
	if digests := FileDigests(root); len(digests) != len(want) || digests["a.txt"] != want["a.txt"] {
		t.Fatalf("FileDigests = %v", digests)
	}
}

func TestReadFileManifestSkipsADanglingLink(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(filepath.Join(root, "absent"), filepath.Join(root, "dangling")); err != nil {
		t.Fatal(err)
	}
	files, err := ReadFileManifest(root)
	if err != nil || len(files) != 0 {
		t.Fatalf("ReadFileManifest = %v, %v; want no files and no error", files, err)
	}
}

func TestReadFileManifestReportsAnUnresolvableLink(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink("loop", filepath.Join(root, "loop")); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFileManifest(root); err == nil {
		t.Fatal("a link that does not resolve was skipped")
	}
}
