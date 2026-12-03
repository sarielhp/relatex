package resources

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestFileReadme checks that the one file a bare binary embeds is readable and that absent
// names yield nil rather than an error.
func TestFileReadme(t *testing.T) {
	data := File(readme)
	if data == nil {
		t.Fatalf("File(%q) = nil, want the embedded README", readme)
	}
	if !strings.Contains(string(data), "go/cmd/stageresources") {
		t.Errorf("File(%q) does not look like the resources README:\n%s", readme, data)
	}
	for _, name := range []string{"", "missing", "data/README.md", "../README.md"} {
		if got := File(name); got != nil {
			t.Errorf("File(%q) = %q, want nil", name, got)
		}
	}
}

// TestRoot checks the root handed to a run: "" for a binary embedding no resources, or a
// complete unpacked tree when the binary carries resources.
func TestRoot(t *testing.T) {
	cacheRoot := t.TempDir()
	root, err := Root(cacheRoot)
	if err != nil {
		t.Fatalf("Root(%q) error = %v, want nil", cacheRoot, err)
	}
	names, err := files()
	if err != nil {
		t.Fatalf("files() error = %v, want nil", err)
	}
	if len(names) == 0 {
		if root != "" {
			t.Errorf("Root(%q) = %q, want \"\"", cacheRoot, root)
		}
		if _, statErr := os.Stat(filepath.Join(cacheRoot, "runtime")); !os.IsNotExist(statErr) {
			t.Errorf("Root created %q: stat error = %v, want not exist", filepath.Join(cacheRoot, "runtime"), statErr)
		}
		return
	}
	if root == "" {
		t.Fatalf("Root(%q) = \"\", want an unpacked directory", cacheRoot)
	}
	digest, err := contentDigest(names)
	if err != nil {
		t.Fatalf("contentDigest() error = %v, want nil", err)
	}
	if !complete(root, digest) {
		t.Errorf("Root(%q) = %q, which holds no matching marker", cacheRoot, root)
	}
	for _, name := range names {
		got, readErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(name[len("data/"):])))
		if readErr != nil {
			t.Errorf("reading unpacked %q: %v", name, readErr)
			continue
		}
		want, _ := embedded.ReadFile(name)
		if string(got) != string(want) {
			t.Errorf("unpacked %q differs from the embedded bytes", name)
		}
	}
	again, err := Root(cacheRoot)
	if err != nil || again != root {
		t.Errorf("second Root(%q) = (%q, %v), want (%q, nil)", cacheRoot, again, err, root)
	}
}

// TestFiles checks the walk skips the README and yields a sorted list.
func TestFiles(t *testing.T) {
	names, err := files()
	if err != nil {
		t.Fatalf("files() error = %v, want nil", err)
	}
	for _, name := range names {
		if name == "data/"+readme {
			t.Errorf("files() includes %q, want it skipped", name)
		}
		if !strings.HasPrefix(name, "data/") {
			t.Errorf("files() name %q is not under data/", name)
		}
	}
	if len(names) == 0 {
		return // A repository build stages only the README.
	}
	for i := 1; i < len(names); i++ {
		if names[i-1] >= names[i] {
			t.Errorf("files() is not sorted: %q >= %q", names[i-1], names[i])
		}
	}
}

// TestContentDigest checks the empty digest and the unreadable-name error.
func TestContentDigest(t *testing.T) {
	digest, err := contentDigest(nil)
	if err != nil {
		t.Fatalf("contentDigest(nil) error = %v, want nil", err)
	}
	empty := sha256.Sum256(nil)
	if want := hex.EncodeToString(empty[:]); digest != want {
		t.Errorf("contentDigest(nil) = %q, want %q", digest, want)
	}
	if _, err := contentDigest([]string{"data/no-such-file"}); err == nil {
		t.Error("contentDigest(missing) error = nil, want error")
	}
}

// TestComplete checks that only a marker holding the exact digest counts.
func TestComplete(t *testing.T) {
	directory := t.TempDir()
	if complete(directory, "abc") {
		t.Error("complete() = true for a directory without a marker")
	}
	marker := filepath.Join(directory, ".complete")
	if err := os.WriteFile(marker, []byte("abc"), 0o644); err != nil {
		t.Fatalf("writing marker: %v", err)
	}
	if !complete(directory, "abc") {
		t.Error("complete() = false for a matching marker")
	}
	if complete(directory, "other") {
		t.Error("complete() = true for a stale marker")
	}
}

// TestUnpack checks a successful unpack writes the resource, its marker and no leftovers.
func TestUnpack(t *testing.T) {
	parent := t.TempDir()
	directory := filepath.Join(parent, "runtime", "go-test")
	if err := unpack(directory, "0123456789abcdef", []string{"data/" + readme}); err != nil {
		t.Fatalf("unpack() error = %v, want nil", err)
	}
	if !complete(directory, "0123456789abcdef") {
		t.Errorf("unpack() left no matching marker in %q", directory)
	}
	got, err := os.ReadFile(filepath.Join(directory, readme))
	if err != nil {
		t.Fatalf("reading unpacked %q: %v", readme, err)
	}
	if string(got) != string(File(readme)) {
		t.Errorf("unpacked %q = %q, want the embedded bytes", readme, got)
	}
	entries, err := os.ReadDir(filepath.Dir(directory))
	if err != nil {
		t.Fatalf("reading parent: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(directory) {
		t.Errorf("parent holds %d entries, want only the unpacked directory", len(entries))
	}
}

// TestUnpackErrors checks the missing-resource and unwritable-parent failures.
func TestUnpackErrors(t *testing.T) {
	parent := t.TempDir()
	if err := unpack(filepath.Join(parent, "x"), "d", []string{"data/no-such-file"}); err == nil {
		t.Error("unpack(missing resource) error = nil, want error")
	}
	blocker := filepath.Join(parent, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("writing blocker: %v", err)
	}
	if err := unpack(filepath.Join(blocker, "sub"), "d", []string{"data/" + readme}); err == nil {
		t.Error("unpack(parent is a file) error = nil, want error")
	}
}

// TestUnpackAlreadyComplete checks that a directory already holding the digest is left alone.
func TestUnpackAlreadyComplete(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "go-complete")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatalf("creating directory: %v", err)
	}
	const digest = "fedcba9876543210"
	if err := os.WriteFile(filepath.Join(directory, ".complete"), []byte(digest), 0o644); err != nil {
		t.Fatalf("writing marker: %v", err)
	}
	if err := unpack(directory, digest, []string{"data/" + readme}); err != nil {
		t.Fatalf("unpack(complete) error = %v, want nil", err)
	}
	if _, err := os.Stat(filepath.Join(directory, readme)); !os.IsNotExist(err) {
		t.Errorf("unpack(complete) wrote %q into an existing directory: %v", readme, err)
	}
}

// TestUnpackStaleDirectory checks a stale directory either fails the rename or is replaced.
func TestUnpackStaleDirectory(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "go-stale")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatalf("creating directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(directory, ".complete"), []byte("stale"), 0o644); err != nil {
		t.Fatalf("writing stale marker: %v", err)
	}
	err := unpack(directory, "aaabbbcccdddeeee", []string{"data/" + readme})
	if err == nil && !complete(directory, "aaabbbcccdddeeee") {
		t.Errorf("unpack(stale) returned nil but left no matching marker")
	}
}

// TestEmptyEmbeddedFS checks a binary embedding nothing reports errors instead of panicking.
func TestEmptyEmbeddedFS(t *testing.T) {
	saved := embedded
	embedded = embed.FS{}
	defer func() { embedded = saved }()
	if _, err := files(); err == nil {
		t.Error("files() error = nil for an empty embedded filesystem, want error")
	}
	if _, err := contentDigest([]string{"data/anything"}); err == nil {
		t.Error("contentDigest(missing) error = nil for an empty embedded filesystem, want error")
	}
	if root, err := Root(t.TempDir()); err == nil || root != "" {
		t.Errorf("Root() = (%q, %v) for an empty embedded filesystem, want (\"\", error)", root, err)
	}
}

// TestUnpackTargetIsFile checks a target that is a regular file fails the rename.
func TestUnpackTargetIsFile(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "go-file")
	if err := os.WriteFile(directory, []byte("x"), 0o644); err != nil {
		t.Fatalf("writing target file: %v", err)
	}
	if err := unpack(directory, "aaaabbbbccccdddd", []string{"data/" + readme}); err == nil && !complete(directory, "aaaabbbbccccdddd") {
		t.Error("unpack(target is a file) returned nil but left no matching marker")
	}
}

// TestUnpackUnwritableParent checks a parent that refuses a temporary directory is an error.
func TestUnpackUnwritableParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions do not block creation on Windows")
	}
	parent := filepath.Join(t.TempDir(), "read-only")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatalf("creating parent: %v", err)
	}
	if err := os.Chmod(parent, 0o555); err != nil {
		t.Fatalf("making parent read-only: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o755) })
	err := unpack(filepath.Join(parent, "resources"), "d", []string{"data/" + readme})
	if err == nil {
		t.Skip("this platform or user can create a temporary directory in a read-only parent")
	}
}

// TestUnpackStaleLockedDirectory checks a stale directory that cannot be removed fails unpack.
func TestUnpackStaleLockedDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions do not block removal on Windows")
	}
	directory := filepath.Join(t.TempDir(), "go-locked")
	locked := filepath.Join(directory, "locked")
	if err := os.MkdirAll(locked, 0o755); err != nil {
		t.Fatalf("creating locked directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(directory, ".complete"), []byte("stale"), 0o644); err != nil {
		t.Fatalf("writing stale marker: %v", err)
	}
	if err := os.WriteFile(filepath.Join(locked, "file"), []byte("x"), 0o644); err != nil {
		t.Fatalf("writing locked file: %v", err)
	}
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatalf("making directory read-only: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if err := unpack(directory, "newdigest", []string{"data/" + readme}); err == nil {
		t.Skip("this platform or user can remove a read-only directory")
	}
}

//go:embed resources.go
var sourceFS embed.FS

// TestContentDigestOfEmbeddedFile exercises the digest loop over a readable resource.
func TestContentDigestOfEmbeddedFile(t *testing.T) {
	saved := embedded
	embedded = sourceFS
	defer func() { embedded = saved }()
	digest, err := contentDigest([]string{"resources.go"})
	if err != nil {
		t.Fatalf("contentDigest(resources.go) error = %v, want nil", err)
	}
	if len(digest) != 2*sha256.Size {
		t.Errorf("contentDigest() = %q, want %d hex characters", digest, 2*sha256.Size)
	}
	longer, err := contentDigest([]string{"resources.go", "resources.go"})
	if err != nil || longer == digest {
		t.Errorf("contentDigest(two names) = %q, %v; want a digest distinct from %q", longer, err, digest)
	}
}
