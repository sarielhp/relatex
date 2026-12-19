package collectbundle

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func sealTestBundle(t *testing.T) (string, *Bundle) {
	t.Helper()
	f := makeFixture(t)
	dir := filepath.Join(t.TempDir(), "bundle")
	b, err := Seal(SealOptions{
		DestDir:        dir,
		ArchiveDir:     f.archiveDir,
		ProbeDir:       f.probeDir,
		PDFPath:        f.pdfPath,
		InputPath:      f.projectDir,
		InputSHA256:    "sha-archive-test",
		Main:           "main.tex",
		Engine:         "lualatex",
		RelatexVersion: "0.3.64",
		AuthorMath:     true,
		FLSProjectRoot: f.projectDir,
	})
	if err != nil {
		t.Fatalf("Seal failed: %v", err)
	}
	return dir, b
}

func writeCustomTarGz(t *testing.T, path string, entries []customTarEntry) {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	for _, e := range entries {
		hdr := &tar.Header{
			Name:     e.name,
			Typeflag: e.typeflag,
			Mode:     0o644,
			Size:     int64(len(e.body)),
			Linkname: e.linkname,
			ModTime:  time.Unix(0, 0),
		}
		if e.typeflag == tar.TypeDir {
			hdr.Mode = 0o755
			hdr.Size = 0
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("write tar header %s: %v", e.name, err)
		}
		if e.typeflag == tar.TypeReg {
			if _, err := tw.Write(e.body); err != nil {
				t.Fatalf("write tar body %s: %v", e.name, err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

type customTarEntry struct {
	name     string
	typeflag byte
	body     []byte
	linkname string
}

func readBundleEntries(t *testing.T, dir string) []customTarEntry {
	t.Helper()
	b, err := OpenAndValidate(dir)
	if err != nil {
		t.Fatal(err)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	entries := []customTarEntry{{name: ManifestFile, typeflag: tar.TypeReg, body: manifestBytes}}
	for _, f := range b.Manifest.Files {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.Path)))
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, customTarEntry{name: f.Path, typeflag: tar.TypeReg, body: data})
	}
	return entries
}

func TestIsArchivePathAndFile(t *testing.T) {
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"paper.rlx", true},
		{"/a/b/PAPER.RLX", true},
		{"bundle.tar.gz", true},
		{"bundle.TAR.GZ", true},
		{"bundle.tgz", true},
		{"bundle.TGZ", true},
		{"paper.tar", false},
		{"paper.zip", false},
		{"document.json.gz", false},
		{"bundle-dir", false},
		{"", false},
	} {
		if got := IsArchivePath(tc.path); got != tc.want {
			t.Errorf("IsArchivePath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}

	tmp := t.TempDir()
	// Non-existent paths fall back to IsArchivePath.
	if !IsArchiveFile(filepath.Join(tmp, "out.rlx")) {
		t.Fatal("expected non-existent .rlx to match IsArchiveFile")
	}
	if IsArchiveFile(filepath.Join(tmp, "out-dir")) {
		t.Fatal("expected non-existent dir name not to match IsArchiveFile")
	}
	// Existing regular file with gzip magic matches regardless of suffix.
	gzPath := filepath.Join(tmp, "opaque.bin")
	writeCustomTarGz(t, gzPath, []customTarEntry{{name: "a.txt", typeflag: tar.TypeReg, body: []byte("hi")}})
	if !IsArchiveFile(gzPath) {
		t.Fatal("expected gzip-magic regular file to match IsArchiveFile")
	}
	// Existing non-gzip file with .rlx suffix does NOT match magic check.
	fakeRLX := filepath.Join(tmp, "fake.rlx")
	mustWrite(t, fakeRLX, "not gzip at all")
	if IsArchiveFile(fakeRLX) {
		t.Fatal("expected non-gzip file not to match IsArchiveFile")
	}
	// Directory named foo.rlx does NOT match.
	dirRLX := filepath.Join(tmp, "dir.rlx")
	if err := os.MkdirAll(dirRLX, 0o755); err != nil {
		t.Fatal(err)
	}
	if IsArchiveFile(dirRLX) {
		t.Fatal("expected directory not to match IsArchiveFile")
	}
}

func TestPackDeterministicAndHeaderNormalization(t *testing.T) {
	bundleDir, _ := sealTestBundle(t)
	out := t.TempDir()
	arch1 := filepath.Join(out, "one.rlx")
	arch2 := filepath.Join(out, "two.rlx")

	if err := Pack(bundleDir, arch1); err != nil {
		t.Fatalf("first Pack failed: %v", err)
	}
	time.Sleep(15 * time.Millisecond)
	if err := Pack(bundleDir, arch2); err != nil {
		t.Fatalf("second Pack failed: %v", err)
	}
	b1, err := os.ReadFile(arch1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(arch2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic byte-identical .rlx archives (len1=%d, len2=%d)", len(b1), len(b2))
	}

	// Verify gzip header ModTime is zero and tar entries are sorted with manifest first.
	gr, err := gzip.NewReader(bytes.NewReader(b1))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gr.Close() }()
	if !gr.Header.ModTime.IsZero() {
		t.Fatalf("expected zero gzip ModTime, got %v", gr.Header.ModTime)
	}
	tr := tar.NewReader(gr)
	var names []string
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if !hdr.ModTime.Equal(time.Unix(0, 0)) || hdr.Uid != 0 || hdr.Gid != 0 || hdr.Uname != "" || hdr.Gname != "" {
			t.Fatalf("non-normalized tar header for %s: %+v", hdr.Name, hdr)
		}
		names = append(names, hdr.Name)
	}
	if len(names) < 2 || names[0] != ManifestFile {
		t.Fatalf("expected %s first, got %v", ManifestFile, names)
	}
	for i := 2; i < len(names); i++ {
		if names[i-1] >= names[i] {
			t.Fatalf("tar entries after manifest not strictly sorted: %v", names)
		}
	}
}

func TestPackUnpackRoundTripAndOpenAny(t *testing.T) {
	bundleDir, orig := sealTestBundle(t)
	archPath := filepath.Join(t.TempDir(), "nested", "paper.rlx")
	if err := Pack(bundleDir, archPath); err != nil {
		t.Fatalf("Pack failed: %v", err)
	}
	// Overwrite existing archive atomically.
	if err := Pack(bundleDir, archPath); err != nil {
		t.Fatalf("second Pack overwrite failed: %v", err)
	}

	destDir := filepath.Join(t.TempDir(), "unpacked")
	unpacked, err := Unpack(archPath, destDir)
	if err != nil {
		t.Fatalf("Unpack failed: %v", err)
	}
	if unpacked.Dir != destDir {
		t.Fatalf("unpacked.Dir = %q, want %q", unpacked.Dir, destDir)
	}
	if unpacked.Manifest.InputSHA256 != orig.Manifest.InputSHA256 || len(unpacked.Manifest.Files) != len(orig.Manifest.Files) {
		t.Fatalf("manifest mismatch after round-trip: got %+v, want %+v", unpacked.Manifest, orig.Manifest)
	}
	for _, entry := range orig.Manifest.Files {
		srcData, readErr := os.ReadFile(filepath.Join(bundleDir, filepath.FromSlash(entry.Path)))
		if readErr != nil {
			t.Fatal(readErr)
		}
		dstData, readErr := os.ReadFile(filepath.Join(destDir, filepath.FromSlash(entry.Path)))
		if readErr != nil {
			t.Fatalf("missing extracted file %s: %v", entry.Path, readErr)
		}
		if !bytes.Equal(srcData, dstData) {
			t.Fatalf("content mismatch for %s", entry.Path)
		}
	}

	// OpenAny on directory keeps dir intact after cleanup.
	dirBundle, dirCleanup, err := OpenAny(bundleDir, "")
	if err != nil {
		t.Fatalf("OpenAny(dir) failed: %v", err)
	}
	dirCleanup()
	if dirBundle.Dir != bundleDir {
		t.Fatalf("OpenAny(dir).Dir = %q, want %q", dirBundle.Dir, bundleDir)
	}
	if _, statErr := os.Stat(bundleDir); statErr != nil {
		t.Fatalf("OpenAny(dir) cleanup removed bundle directory: %v", statErr)
	}

	// OpenAny on .rlx archive unpacks under scratchRoot and cleanup removes temp dir.
	scratch := filepath.Join(t.TempDir(), "scratch")
	archBundle, archCleanup, err := OpenAny(archPath, scratch)
	if err != nil {
		t.Fatalf("OpenAny(archive) failed: %v", err)
	}
	if !isWithin(scratch, archBundle.Dir) {
		t.Fatalf("expected unpacked dir %q under scratch %q", archBundle.Dir, scratch)
	}
	if _, statErr := os.Stat(archBundle.PDFPath()); statErr != nil {
		t.Fatalf("expected PDF inside unpacked archive: %v", statErr)
	}
	archCleanup()
	if _, statErr := os.Stat(archBundle.Dir); !os.IsNotExist(statErr) {
		t.Fatalf("expected cleanup to remove %s, stat err=%v", archBundle.Dir, statErr)
	}

	// OpenAny with empty scratchRoot uses RELATEX_CACHE_ROOT fallback and cleans up.
	cacheRoot := t.TempDir()
	t.Setenv("RELATEX_CACHE_ROOT", cacheRoot)
	t.Setenv("RELATEX_RUNS_DIR", "")
	fallbackBundle, fallbackCleanup, err := OpenAny(archPath, "")
	if err != nil {
		t.Fatalf("OpenAny(archive, empty scratch) failed: %v", err)
	}
	if !isWithin(filepath.Join(cacheRoot, "tmp"), fallbackBundle.Dir) {
		t.Fatalf("expected fallback temp dir under %s/tmp, got %s", cacheRoot, fallbackBundle.Dir)
	}
	fallbackCleanup()
	if _, statErr := os.Stat(fallbackBundle.Dir); !os.IsNotExist(statErr) {
		t.Fatalf("expected fallback cleanup to remove %s", fallbackBundle.Dir)
	}
}

func TestUnpackAndPackRefusals(t *testing.T) {
	bundleDir, _ := sealTestBundle(t)

	t.Run("path_traversal", func(t *testing.T) {
		for _, bad := range []string{"../evil.txt", "a/../../evil.txt", "/etc/passwd", `sub\file.txt`} {
			arch := filepath.Join(t.TempDir(), "bad.rlx")
			entries := append(readBundleEntries(t, bundleDir), customTarEntry{name: bad, typeflag: tar.TypeReg, body: []byte("x")})
			writeCustomTarGz(t, arch, entries)
			if _, err := Unpack(arch, filepath.Join(t.TempDir(), "out")); !errors.Is(err, ErrPathEscape) {
				t.Fatalf("path %q: err = %v, want ErrPathEscape", bad, err)
			}
		}
	})

	t.Run("symlink_entry", func(t *testing.T) {
		arch := filepath.Join(t.TempDir(), "sym.rlx")
		entries := append(readBundleEntries(t, bundleDir), customTarEntry{name: "evil-link", typeflag: tar.TypeSymlink, linkname: "/etc/passwd"})
		writeCustomTarGz(t, arch, entries)
		if _, err := Unpack(arch, filepath.Join(t.TempDir(), "out")); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("err = %v, want ErrPathEscape", err)
		}
	})

	t.Run("hardlink_entry", func(t *testing.T) {
		arch := filepath.Join(t.TempDir(), "link.rlx")
		entries := append(readBundleEntries(t, bundleDir), customTarEntry{name: "evil-hardlink", typeflag: tar.TypeLink, linkname: ManifestFile})
		writeCustomTarGz(t, arch, entries)
		if _, err := Unpack(arch, filepath.Join(t.TempDir(), "out")); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("err = %v, want ErrPathEscape", err)
		}
	})

	t.Run("fifo_entry_rejected", func(t *testing.T) {
		arch := filepath.Join(t.TempDir(), "fifo.rlx")
		entries := append(readBundleEntries(t, bundleDir), customTarEntry{name: "pipe", typeflag: tar.TypeFifo})
		writeCustomTarGz(t, arch, entries)
		if _, err := Unpack(arch, filepath.Join(t.TempDir(), "out")); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("err = %v, want ErrInvalidArchive", err)
		}
	})

	t.Run("duplicate_entry_rejected", func(t *testing.T) {
		arch := filepath.Join(t.TempDir(), "dup.rlx")
		entries := append(readBundleEntries(t, bundleDir), customTarEntry{name: ManifestFile, typeflag: tar.TypeReg, body: []byte("{}")})
		writeCustomTarGz(t, arch, entries)
		if _, err := Unpack(arch, filepath.Join(t.TempDir(), "out")); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("err = %v, want ErrInvalidArchive", err)
		}
	})

	t.Run("corrupt_gzip", func(t *testing.T) {
		arch := filepath.Join(t.TempDir(), "corrupt.rlx")
		mustWrite(t, arch, "not a gzip archive at all")
		if _, err := Unpack(arch, filepath.Join(t.TempDir(), "out")); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("err = %v, want ErrInvalidArchive", err)
		}
		scratch := filepath.Join(t.TempDir(), "scratch")
		if _, _, err := OpenAny(arch, scratch); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("OpenAny(corrupt): err = %v, want ErrInvalidArchive", err)
		}
		entries, err := os.ReadDir(scratch)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("expected OpenAny to clean up scratch on error, found %d entries", len(entries))
		}
	})

	t.Run("corrupt_gzip_trailer", func(t *testing.T) {
		arch := filepath.Join(t.TempDir(), "badcrc.rlx")
		if err := Pack(bundleDir, arch); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(arch)
		if err != nil {
			t.Fatal(err)
		}
		data[len(data)-5] ^= 0xff
		if err := os.WriteFile(arch, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Unpack(arch, filepath.Join(t.TempDir(), "out")); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("err = %v, want ErrInvalidArchive", err)
		}
	})

	t.Run("tampered_file_sha256_mismatch", func(t *testing.T) {
		arch := filepath.Join(t.TempDir(), "tampered.rlx")
		entries := readBundleEntries(t, bundleDir)
		for i := range entries {
			if filepath.Base(entries[i].name) == "main.pdf" {
				entries[i].body = []byte("%PDF-1.7 tampered payload!!")
			}
		}
		writeCustomTarGz(t, arch, entries)
		if _, err := Unpack(arch, filepath.Join(t.TempDir(), "out")); !errors.Is(err, ErrCorruptArtifact) {
			t.Fatalf("err = %v, want ErrCorruptArtifact", err)
		}
	})

	t.Run("pack_invalid_or_missing_bundle", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "out.rlx")
		if err := Pack(filepath.Join(t.TempDir(), "does-not-exist"), out); !errors.Is(err, ErrMissingManifest) {
			t.Fatalf("missing dir err = %v, want ErrMissingManifest", err)
		}
		if err := Pack(t.TempDir(), out); !errors.Is(err, ErrMissingManifest) {
			t.Fatalf("empty dir err = %v, want ErrMissingManifest", err)
		}
		if err := Pack(bundleDir, ""); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("empty archive path err = %v, want ErrInvalidArchive", err)
		}
		if _, err := Unpack(out, ""); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("empty destDir err = %v, want ErrInvalidArchive", err)
		}
	})

	t.Run("pack_refuses_symlink_in_bundle", func(t *testing.T) {
		symDir, symBundle := sealTestBundle(t)
		outside := filepath.Join(t.TempDir(), "outside.json")
		mustWrite(t, outside, `{}`)
		if err := os.Remove(symBundle.ArchiveManifestPath()); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, symBundle.ArchiveManifestPath()); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(t.TempDir(), "sym-out.rlx")
		if err := Pack(symDir, out); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("err = %v, want ErrPathEscape", err)
		}
	})
}
