package collectbundle

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/lockfile"
)

type fixtureDirs struct {
	projectDir string
	archiveDir string
	probeDir   string
	pdfPath    string
	flsPath    string
	mainTex    string
	bibFile    string
	inputTex   string
	clsFile    string
	figPDF     string
}

func makeFixture(t *testing.T) fixtureDirs {
	t.Helper()
	root := t.TempDir()
	proj := filepath.Join(root, "paper")
	arch := filepath.Join(root, "archive")
	probe := filepath.Join(root, "probe")
	work := filepath.Join(probe, "external", "working")
	out := filepath.Join(probe, "external", "output")
	for _, dir := range []string{
		filepath.Join(proj, "figs"),
		filepath.Join(arch, "files"),
		filepath.Join(work, "figs"),
		out,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f := fixtureDirs{
		projectDir: proj,
		archiveDir: arch,
		probeDir:   probe,
		pdfPath:    filepath.Join(out, "main.pdf"),
		flsPath:    filepath.Join(out, "main.fls"),
		mainTex:    filepath.Join(proj, "main.tex"),
		bibFile:    filepath.Join(proj, "refs.bib"),
		inputTex:   filepath.Join(proj, "sec1.tex"),
		clsFile:    filepath.Join(proj, "custom.cls"),
		figPDF:     filepath.Join(proj, "figs", "plot.pdf"),
	}
	mustWrite(t, f.mainTex, "\\documentclass{custom}\\begin{document}\\input{sec1}\\end{document}\n")
	mustWrite(t, f.bibFile, "@article{k,title={A}}\n")
	mustWrite(t, f.inputTex, "Hello world.\n")
	mustWrite(t, f.clsFile, "\\NeedsTeXFormat{LaTeX2e}\n")
	mustWrite(t, f.figPDF, "%PDF-1.4 fig\n")
	// Mirror working-copy files to simulate engine staging.
	mustWrite(t, filepath.Join(work, "main.tex"), "copy main\n")
	mustWrite(t, filepath.Join(work, "refs.bib"), "copy bib\n")
	mustWrite(t, filepath.Join(work, "sec1.tex"), "copy sec1\n")
	mustWrite(t, filepath.Join(work, "custom.cls"), "copy cls\n")
	mustWrite(t, filepath.Join(work, "figs", "plot.pdf"), "%PDF-1.4 fig copy\n")
	mustWrite(t, filepath.Join(arch, "inventory.json"), `{"main":"main.tex","zip_sha256":"abc","files":[]}`)
	mustWrite(t, filepath.Join(arch, "files", "main.tex"), "archived\n")
	mustWrite(t, filepath.Join(probe, "probe.json"), `{"results":{}}`)
	mustWrite(t, filepath.Join(probe, "artifact-manifest.json"), `{"files":{}}`)
	mustWrite(t, f.pdfPath, "%PDF-1.7 output\n")
	mustWrite(t, filepath.Join(out, "main.synctex.gz"), "synctex-bytes")
	mustWrite(t, filepath.Join(out, "pass-1.jsonl"), `{"kind":"page"}`+"\n")
	mustWrite(t, filepath.Join(out, "pass-1.jsonl.glyphs.jsonl"), `{"glyph":"a"}`+"\n")
	flsContent := strings.Join([]string{
		"PWD " + work,
		"INPUT ./main.tex",
		"INPUT refs.bib",
		"INPUT sec1.tex",
		"INPUT custom.cls",
		"INPUT figs/plot.pdf",
		"INPUT /usr/share/texlive/texmf-dist/tex/latex/base/article.cls",
		"OUTPUT main.aux",
		"INPUT main.aux",
	}, "\n") + "\n"
	mustWrite(t, f.flsPath, flsContent)
	return f
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseFLSHandlesMalformedLinesAndCRLF(t *testing.T) {
	input := "PWD /tmp/work\r\n\r\nINPUT \r\nINPUT a.tex\r\nINPUT a.tex\r\nGARBAGE line\r\nOUTPUT a.aux\r\n"
	res, err := ParseFLSReader(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseFLSReader error: %v", err)
	}
	if res.PWD != "/tmp/work" {
		t.Fatalf("PWD = %q, want /tmp/work", res.PWD)
	}
	if len(res.Inputs) != 1 || res.Inputs[0] != "a.tex" {
		t.Fatalf("Inputs = %v, want [a.tex]", res.Inputs)
	}
	if len(res.Outputs) != 1 || res.Outputs[0] != "a.aux" {
		t.Fatalf("Outputs = %v, want [a.aux]", res.Outputs)
	}
	if _, err := ParseFLS(t.TempDir()); err == nil {
		t.Fatal("expected error reading directory as .fls")
	}
}

func TestSealOpenValidateAndOverwrite(t *testing.T) {
	f := makeFixture(t)
	dest := filepath.Join(t.TempDir(), "bundle")
	b, err := Seal(SealOptions{
		DestDir:        dest,
		ArchiveDir:     f.archiveDir,
		ProbeDir:       f.probeDir,
		PDFPath:        f.pdfPath,
		InputPath:      f.projectDir,
		InputSHA256:    "sha-1",
		Main:           "main.tex",
		Engine:         "lualatex",
		RelatexVersion: "0.3.64",
		AuthorMath:     true,
		FLSProjectRoot: f.projectDir,
	})
	if err != nil {
		t.Fatalf("Seal failed: %v", err)
	}
	if b.Manifest.CollectorSchemaVersion != SchemaVersion {
		t.Fatalf("schema = %q, want %q", b.Manifest.CollectorSchemaVersion, SchemaVersion)
	}
	if len(b.Manifest.Artifacts.Events) != 1 || len(b.Manifest.Artifacts.Glyphs) != 1 {
		t.Fatalf("unexpected artifacts: %+v", b.Manifest.Artifacts)
	}
	if b.Manifest.Artifacts.Synctex == "" || b.Manifest.Artifacts.Tree == "" || len(b.Manifest.Artifacts.Figs) != 1 {
		t.Fatalf("missing indexed artifacts: %+v", b.Manifest.Artifacts)
	}
	opened, err := OpenAndValidate(dest)
	if err != nil {
		t.Fatalf("OpenAndValidate failed: %v", err)
	}
	if opened.PDFPath() != filepath.Join(dest, filepath.FromSlash(b.Manifest.PDFRel)) {
		t.Fatalf("PDFPath mismatch: %s", opened.PDFPath())
	}
	if refused := CheckDestination(dest, false); refused != nil {
		t.Errorf("an earlier bundle is refused: %v", refused)
	}
	// Overwrite existing bundle directory atomically.
	b2, err := Seal(SealOptions{
		DestDir:        dest,
		ArchiveDir:     f.archiveDir,
		ProbeDir:       f.probeDir,
		PDFPath:        f.pdfPath,
		InputPath:      f.projectDir,
		Main:           "main.tex",
		RelatexVersion: "0.3.65",
		FLSProjectRoot: f.projectDir,
	})
	if err != nil {
		t.Fatalf("second Seal failed: %v", err)
	}
	if b2.Manifest.RelatexVersion != "0.3.65" {
		t.Fatalf("overwritten version = %q, want 0.3.65", b2.Manifest.RelatexVersion)
	}
}

func TestFLSInvalidationOnEveryDependencyKind(t *testing.T) {
	deps := []struct {
		name string
		pick func(fixtureDirs) string
	}{
		{"bib", func(f fixtureDirs) string { return f.bibFile }},
		{"input", func(f fixtureDirs) string { return f.inputTex }},
		{"cls", func(f fixtureDirs) string { return f.clsFile }},
		{"fig_pdf", func(f fixtureDirs) string { return f.figPDF }},
	}
	for _, tc := range deps {
		t.Run(tc.name, func(t *testing.T) {
			f := makeFixture(t)
			dest := filepath.Join(t.TempDir(), "bundle")
			if _, err := Seal(SealOptions{
				DestDir:        dest,
				ArchiveDir:     f.archiveDir,
				ProbeDir:       f.probeDir,
				PDFPath:        f.pdfPath,
				InputPath:      f.projectDir,
				Main:           "main.tex",
				RelatexVersion: "0.3.64",
				FLSProjectRoot: f.projectDir,
			}); err != nil {
				t.Fatalf("Seal failed: %v", err)
			}
			reuse := ReuseOptions{RelatexVersion: "0.3.64", Main: "main.tex"}
			if _, ok, reason := IsReusable(dest, reuse); !ok {
				t.Fatalf("expected cache hit before edit, got reason=%q", reason)
			}
			// Mutate the dependency file inside the project tree.
			target := tc.pick(f)
			mustWrite(t, target, "modified content for "+tc.name+"\n")
			if _, ok, _ := IsReusable(dest, reuse); ok {
				t.Fatalf("expected cache invalidation after editing %s (%s)", tc.name, target)
			}
		})
	}
}

func TestValidateRejectsCorruptAndUnsafeBundles(t *testing.T) {
	t.Run("missing_manifest", func(t *testing.T) {
		_, err := OpenAndValidate(t.TempDir())
		if !errors.Is(err, ErrMissingManifest) {
			t.Fatalf("err = %v, want ErrMissingManifest", err)
		}
	})
	t.Run("invalid_json", func(t *testing.T) {
		dir := t.TempDir()
		mustWrite(t, filepath.Join(dir, ManifestFile), "{not json")
		_, err := OpenAndValidate(dir)
		if !errors.Is(err, ErrInvalidManifest) {
			t.Fatalf("err = %v, want ErrInvalidManifest", err)
		}
	})
	t.Run("schema_mismatch", func(t *testing.T) {
		dir := t.TempDir()
		mustWrite(t, filepath.Join(dir, ManifestFile), `{"collector_schema_version":"old/v0"}`)
		_, err := OpenAndValidate(dir)
		if !errors.Is(err, ErrSchemaMismatch) {
			t.Fatalf("err = %v, want ErrSchemaMismatch", err)
		}
	})
	t.Run("tampered_file", func(t *testing.T) {
		f := makeFixture(t)
		dest := filepath.Join(t.TempDir(), "bundle")
		b, err := Seal(SealOptions{DestDir: dest, ArchiveDir: f.archiveDir, ProbeDir: f.probeDir, PDFPath: f.pdfPath, Main: "main.tex"})
		if err != nil {
			t.Fatal(err)
		}
		mustWrite(t, b.PDFPath(), "%PDF-1.7 tampered!!\n")
		if _, err := OpenAndValidate(dest); !errors.Is(err, ErrCorruptArtifact) {
			t.Fatalf("err = %v, want ErrCorruptArtifact", err)
		}
	})
	t.Run("missing_file", func(t *testing.T) {
		f := makeFixture(t)
		dest := filepath.Join(t.TempDir(), "bundle")
		b, err := Seal(SealOptions{DestDir: dest, ArchiveDir: f.archiveDir, ProbeDir: f.probeDir, PDFPath: f.pdfPath, Main: "main.tex"})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(b.PDFPath()); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenAndValidate(dest); !errors.Is(err, ErrMissingArtifact) {
			t.Fatalf("err = %v, want ErrMissingArtifact", err)
		}
	})
	t.Run("path_escape", func(t *testing.T) {
		f := makeFixture(t)
		dest := filepath.Join(t.TempDir(), "bundle")
		b, err := Seal(SealOptions{DestDir: dest, ArchiveDir: f.archiveDir, ProbeDir: f.probeDir, PDFPath: f.pdfPath, Main: "main.tex"})
		if err != nil {
			t.Fatal(err)
		}
		b.Manifest.Files = append(b.Manifest.Files, FileEntry{Path: "../escape.txt", SHA256: "x", Size: 1})
		raw, _ := json.Marshal(b.Manifest)
		mustWrite(t, filepath.Join(dest, ManifestFile), string(raw))
		if _, err := OpenAndValidate(dest); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("err = %v, want ErrPathEscape", err)
		}
	})
	t.Run("symlink_archive_manifest_rejected", func(t *testing.T) {
		f := makeFixture(t)
		dest := filepath.Join(t.TempDir(), "bundle")
		b, err := Seal(SealOptions{DestDir: dest, ArchiveDir: f.archiveDir, ProbeDir: f.probeDir, PDFPath: f.pdfPath, Main: "main.tex"})
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(t.TempDir(), "outside.json")
		mustWrite(t, target, `{}`)
		if err := os.Remove(b.ArchiveManifestPath()); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, b.ArchiveManifestPath()); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenAndValidate(dest); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("err = %v, want ErrPathEscape", err)
		}
	})
	t.Run("symlink_in_source_rejected_by_seal", func(t *testing.T) {
		f := makeFixture(t)
		link := filepath.Join(f.probeDir, "external", "working", "link.tex")
		if err := os.Symlink(f.mainTex, link); err != nil {
			t.Fatal(err)
		}
		if _, err := Seal(SealOptions{DestDir: filepath.Join(t.TempDir(), "bundle"), ArchiveDir: f.archiveDir, ProbeDir: f.probeDir, PDFPath: f.pdfPath, Main: "main.tex"}); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("err = %v, want ErrPathEscape", err)
		}
	})
}

func TestIsReusableRejectsBuildAndEnvMismatches(t *testing.T) {
	f := makeFixture(t)
	dest := filepath.Join(t.TempDir(), "bundle")
	if _, err := Seal(SealOptions{
		DestDir:         dest,
		ArchiveDir:      f.archiveDir,
		ProbeDir:        f.probeDir,
		PDFPath:         f.pdfPath,
		InputPath:       f.projectDir,
		Main:            "main.tex",
		Engine:          "/bin/lualatex-a",
		RelatexVersion:  "0.3.64",
		CollectorDigest: "digest-a",
		SearchEnvHash:   "env-a",
		FLSProjectRoot:  f.projectDir,
	}); err != nil {
		t.Fatal(err)
	}
	base := ReuseOptions{
		RelatexVersion:  "0.3.64",
		CollectorDigest: "digest-a",
		SearchEnvHash:   "env-a",
		Engine:          "/bin/lualatex-a",
		Main:            "main.tex",
	}
	if _, ok, reason := IsReusable(dest, base); !ok {
		t.Fatalf("expected hit for matching options, got %q", reason)
	}
	diffDigest := base
	diffDigest.CollectorDigest = "digest-b"
	if _, ok, _ := IsReusable(dest, diffDigest); ok {
		t.Fatal("expected miss on CollectorDigest mismatch")
	}
	diffEnv := base
	diffEnv.SearchEnvHash = "env-b"
	if _, ok, _ := IsReusable(dest, diffEnv); ok {
		t.Fatal("expected miss on SearchEnvHash mismatch")
	}
	diffEngine := base
	diffEngine.Engine = "/bin/lualatex-b"
	if _, ok, _ := IsReusable(dest, diffEngine); ok {
		t.Fatal("expected miss on Engine mismatch")
	}
}

func TestCacheMaxBytesAndPruneLRU(t *testing.T) {
	t.Setenv(CacheEnvVar, "")
	if got := CacheMaxBytes(); got != DefaultCacheGB*bytesPerGB {
		t.Fatalf("default CacheMaxBytes = %d, want %d", got, DefaultCacheGB*bytesPerGB)
	}
	t.Setenv(CacheEnvVar, "0.5")
	if got := CacheMaxBytes(); got != bytesPerGB/2 {
		t.Fatalf("0.5GB CacheMaxBytes = %d, want %d", got, bytesPerGB/2)
	}
	t.Setenv(CacheEnvVar, "invalid")
	if got := CacheMaxBytes(); got != DefaultCacheGB*bytesPerGB {
		t.Fatalf("invalid CacheMaxBytes = %d, want default", got)
	}

	root := t.TempDir()
	now := time.Now()
	makeEntry := func(name string, size int, age time.Duration) string {
		dir := filepath.Join(root, name)
		mustWrite(t, filepath.Join(dir, ManifestFile), `{}`)
		mustWrite(t, filepath.Join(dir, "blob.bin"), strings.Repeat("x", size))
		ts := now.Add(-age)
		if err := os.Chtimes(dir, ts, ts); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	oldest := makeEntry("b1-oldest", 1000, 5*time.Minute)
	locked := makeEntry("b2-locked", 1000, 4*time.Minute)
	middle := makeEntry("b3-middle", 1000, 3*time.Minute)
	fresh := makeEntry("b4-fresh", 1000, 10*time.Second)

	// Hold lock on b2-locked.
	lf, err := os.OpenFile(lockPath(locked), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lf.Close() }()
	if lockErr := lockfile.Lock(lf); lockErr != nil {
		t.Fatal(lockErr)
	}
	defer func() { _ = lockfile.Unlock(lf) }()

	report, err := PruneLRUWithOptions(root, 2200, MinPruneAge, now)
	if err != nil {
		t.Fatalf("PruneLRUWithOptions failed: %v", err)
	}
	if _, err := os.Stat(oldest); !os.IsNotExist(err) {
		t.Fatalf("expected oldest bundle removed: %s", oldest)
	}
	if _, err := os.Stat(locked); err != nil {
		t.Fatalf("expected locked bundle preserved: %s", locked)
	}
	if _, err := os.Stat(middle); !os.IsNotExist(err) {
		t.Fatalf("expected middle bundle removed: %s", middle)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("expected fresh bundle preserved: %s", fresh)
	}
	if len(report.Removed) != 2 || report.SkippedActive < 1 {
		t.Fatalf("unexpected prune report: %+v", report)
	}
}
