package collectbundle

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// SealOptions configures sealing stages 01-02 outputs into a CollectorBundle directory.
type SealOptions struct {
	DestDir         string
	ArchiveDir      string
	ProbeDir        string
	PDFPath         string
	InputPath       string
	InputSHA256     string
	Main            string
	Engine          string
	RelatexVersion  string
	CollectorDigest string
	SearchEnvHash   string
	AuthorMath      bool
	FLSProjectRoot  string
	FLSExtraRoots   []string
	Degradations    []Degradation
	TexSearchPath   string
	// ExtraDeps are dependencies hashed outside the .fls, checked by
	// IsReusable like the others (the staged bibliography style).
	ExtraDeps []Dependency
	// Kept is what a later run compares before it uses the bundle again; nil for a bundle that is not kept.
	Kept *Kept
}

// Seal copies the stage-01 archive and stage-02 probe outputs into a temporary sibling directory,
// indexes all artifacts and .fls dependencies, writes bundle-manifest.json, and atomically
// replaces DestDir.
func Seal(opts SealOptions) (*Bundle, error) {
	if err := validateSealOptions(opts); err != nil {
		return nil, err
	}
	destAbs, err := filepath.Abs(opts.DestDir)
	if err != nil {
		return nil, fmt.Errorf("resolve bundle destination: %w", err)
	}
	parent := filepath.Dir(destAbs)
	if mkErr := os.MkdirAll(parent, 0o755); mkErr != nil {
		return nil, fmt.Errorf("create bundle parent %s: %w", parent, mkErr)
	}
	stage, err := os.MkdirTemp(parent, ".collect-bundle-stage-*")
	if err != nil {
		return nil, fmt.Errorf("create staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(stage) }()

	if copyErr := copyArchiveSnapshot(opts.ArchiveDir, filepath.Join(stage, "archive")); copyErr != nil {
		return nil, copyErr
	}
	probeDst := filepath.Join(stage, "probe")
	if copyErr := copyDirectory(opts.ProbeDir, probeDst); copyErr != nil {
		return nil, copyErr
	}
	pdfRel, err := sealPDFRelative(opts.ProbeDir, opts.PDFPath, probeDst)
	if err != nil {
		return nil, err
	}
	artifacts, flsAbs := discoverArtifacts(stage, probeDst, pdfRel)
	deps, err := hashBundleDependencies(flsAbs, probeDst, opts)
	if err != nil {
		return nil, err
	}
	deps = append(deps, opts.ExtraDeps...)
	files, err := inventoryFiles(stage)
	if err != nil {
		return nil, err
	}
	manifest := Manifest{
		CollectorSchemaVersion: SchemaVersion,
		CollectorDigest:        opts.CollectorDigest,
		SearchEnvHash:          opts.SearchEnvHash,
		RelatexVersion:         opts.RelatexVersion,
		InputPath:              opts.InputPath,
		InputSHA256:            opts.InputSHA256,
		Main:                   opts.Main,
		Engine:                 opts.Engine,
		AuthorMath:             opts.AuthorMath,
		CreatedAt:              time.Now().UTC().Format(time.RFC3339),
		ArchiveRel:             "archive",
		ProbeRel:               "probe",
		PDFRel:                 pdfRel,
		FLSDeps:                deps,
		Artifacts:              artifacts,
		Files:                  files,
		Degradations:           opts.Degradations,
		TexSearchPath:          opts.TexSearchPath,
		Kept:                   opts.Kept,
	}
	if err := writeManifest(filepath.Join(stage, ManifestFile), manifest); err != nil {
		return nil, err
	}
	if err := replaceDirectory(stage, destAbs); err != nil {
		return nil, err
	}
	_ = Touch(destAbs)
	return &Bundle{Dir: destAbs, Manifest: manifest}, nil
}

func validateSealOptions(opts SealOptions) error {
	if opts.DestDir == "" {
		return validationError(ErrInvalidManifest, "", "destination directory is required")
	}
	if opts.ArchiveDir == "" {
		return validationError(ErrMissingArtifact, "", "archive directory is required")
	}
	if opts.ProbeDir == "" {
		return validationError(ErrMissingArtifact, "", "probe directory is required")
	}
	if opts.PDFPath == "" {
		return validationError(ErrMissingArtifact, "", "PDF path is required")
	}
	return nil
}

func copyArchiveSnapshot(srcDir, dstDir string) error {
	manifestSrc := filepath.Join(srcDir, "inventory.json")
	if info, err := os.Stat(manifestSrc); err != nil || !info.Mode().IsRegular() {
		return validationError(ErrMissingArtifact, "archive/inventory.json", "stage archive inventory missing")
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dstDir, err)
	}
	if err := copyRegularFile(manifestSrc, filepath.Join(dstDir, "inventory.json"), 0o644); err != nil {
		return err
	}
	filesSrc := filepath.Join(srcDir, "files")
	if info, err := os.Stat(filesSrc); err == nil && info.IsDir() {
		return copyDirectory(filesSrc, filepath.Join(dstDir, "files"))
	}
	return nil
}

func sealPDFRelative(probeSrc, pdfPath, probeDst string) (string, error) {
	probeAbs := cleanAbs(probeSrc)
	pdfAbs := cleanAbs(pdfPath)
	if probeAbs != "" && pdfAbs != "" && isWithin(probeAbs, pdfAbs) {
		rel, err := filepath.Rel(probeAbs, pdfAbs)
		if err != nil {
			return "", fmt.Errorf("compute PDF path relative to probe: %w", err)
		}
		bundleRel := filepath.ToSlash(filepath.Join("probe", rel))
		if info, statErr := os.Stat(filepath.Join(probeDst, rel)); statErr == nil && info.Mode().IsRegular() {
			return bundleRel, nil
		}
	}
	target := filepath.Join(probeDst, "external", "output", filepath.Base(pdfPath))
	if err := copyRegularFile(pdfPath, target, 0o644); err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join("probe", "external", "output", filepath.Base(pdfPath))), nil
}

func discoverArtifacts(stage, probeDir, pdfRel string) (Artifacts, []string) {
	artifacts := Artifacts{
		PDF:     pdfRel,
		Probe:   "probe",
		Archive: "archive",
	}
	var flsAbs []string
	synctexCandidate := strings.TrimSuffix(pdfRel, ".pdf") + ".synctex.gz"
	if info, err := os.Stat(filepath.Join(stage, filepath.FromSlash(synctexCandidate))); err == nil && info.Mode().IsRegular() {
		artifacts.Synctex = synctexCandidate
	}
	if info, err := os.Stat(filepath.Join(probeDir, "artifact-manifest.json")); err == nil && info.Mode().IsRegular() {
		artifacts.Tree = "probe/artifact-manifest.json"
	}
	outputDir := filepath.Join(probeDir, "external", "output")
	if entries, err := os.ReadDir(outputDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			full := filepath.Join(outputDir, name)
			rel := filepath.ToSlash(filepath.Join("probe", "external", "output", name))
			switch {
			case strings.HasSuffix(name, ".jsonl.glyphs.jsonl"):
				artifacts.Glyphs = append(artifacts.Glyphs, rel)
			case strings.HasPrefix(name, "pass-") && strings.HasSuffix(name, ".jsonl"):
				artifacts.Events = append(artifacts.Events, rel)
			case strings.HasSuffix(name, ".fls"):
				artifacts.FLS = append(artifacts.FLS, rel)
				flsAbs = append(flsAbs, full)
			}
		}
	}
	artifacts.Figs = discoverFigs(stage, probeDir)
	sort.Strings(artifacts.Events)
	sort.Strings(artifacts.Glyphs)
	sort.Strings(artifacts.FLS)
	sort.Strings(artifacts.Figs)
	return artifacts, flsAbs
}

func discoverFigs(stage, probeDir string) []string {
	var figs []string
	_ = filepath.WalkDir(filepath.Join(probeDir, "external", "working"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext == ".pdf" || ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".svg" || ext == ".eps" {
			if rel, relErr := filepath.Rel(stage, path); relErr == nil {
				figs = append(figs, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	return figs
}

func hashBundleDependencies(flsAbs []string, probeDir string, opts SealOptions) ([]Dependency, error) {
	workingDir := filepath.Join(probeDir, "external", "working")
	if len(flsAbs) == 0 {
		return []Dependency{}, nil
	}
	return HashFLSDependencies(flsAbs, FLSHashOptions{
		ProjectRoot:     opts.FLSProjectRoot,
		WorkingDir:      workingDir,
		ProbeRoot:       opts.ProbeDir,
		ExtraRoots:      opts.FLSExtraRoots,
		IncludeExternal: opts.FLSProjectRoot != "",
	})
}

func inventoryFiles(root string) ([]FileEntry, error) {
	entries := []FileEntry{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return validationError(ErrPathEscape, path, "symlink is not permitted in sealed bundle")
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(rel)
		if slash == ManifestFile {
			return nil
		}
		sum, size, err := fileSHA256(path)
		if err != nil {
			return err
		}
		entries = append(entries, FileEntry{Path: slash, SHA256: sum, Size: size})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, nil
}

func writeManifest(path string, manifest Manifest) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal bundle manifest: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write bundle manifest: %w", err)
	}
	return nil
}

// Open reads and schema-checks bundle-manifest.json at dir without hashing all payload files.
func Open(dir string) (*Bundle, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, validationError(ErrMissingManifest, dir, "%v", err)
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return nil, validationError(ErrMissingManifest, abs, "bundle directory does not exist")
	}
	manifestPath := filepath.Join(abs, ManifestFile)
	manifestInfo, err := os.Lstat(manifestPath)
	if err != nil || !manifestInfo.Mode().IsRegular() {
		return nil, validationError(ErrMissingManifest, manifestPath, "manifest file missing")
	}
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, validationError(ErrInvalidManifest, manifestPath, "%v", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, validationError(ErrInvalidManifest, manifestPath, "%v", err)
	}
	if manifest.CollectorSchemaVersion == "" {
		return nil, validationError(ErrInvalidManifest, manifestPath, "collector_schema_version is missing")
	}
	if manifest.CollectorSchemaVersion != SchemaVersion {
		return nil, validationError(ErrSchemaMismatch, manifestPath, "got %q, want %q", manifest.CollectorSchemaVersion, SchemaVersion)
	}
	return &Bundle{Dir: abs, Manifest: manifest}, nil
}

// OpenAndValidate opens dir and performs full integrity verification.
func OpenAndValidate(dir string) (*Bundle, error) {
	bundle, err := Open(dir)
	if err != nil {
		return nil, err
	}
	if err := bundle.Validate(); err != nil {
		return nil, err
	}
	return bundle, nil
}

// Validate verifies schema, path safety, required artifacts, and size/SHA-256 digests for every
// sealed file in the bundle.
func (b *Bundle) Validate() error {
	if b == nil {
		return validationError(ErrMissingManifest, "", "bundle is nil")
	}
	if b.Manifest.CollectorSchemaVersion != SchemaVersion {
		return validationError(ErrSchemaMismatch, ManifestFile, "got %q, want %q", b.Manifest.CollectorSchemaVersion, SchemaVersion)
	}
	if err := b.validateRequiredPaths(); err != nil {
		return err
	}
	if len(b.Manifest.Files) == 0 {
		return validationError(ErrInvalidManifest, ManifestFile, "files inventory is empty")
	}
	for _, entry := range b.Manifest.Files {
		if err := b.validateFileEntry(entry); err != nil {
			return err
		}
	}
	return nil
}

func (b *Bundle) validateRequiredPaths() error {
	for _, pair := range []struct {
		name string
		rel  string
		dir  bool
	}{
		{"archive_rel", b.Manifest.ArchiveRel, true},
		{"probe_rel", b.Manifest.ProbeRel, true},
		{"pdf_rel", b.Manifest.PDFRel, false},
		{"artifacts.pdf", b.Manifest.Artifacts.PDF, false},
	} {
		if pair.rel == "" {
			return validationError(ErrInvalidManifest, pair.name, "required field is empty")
		}
		resolved, err := b.Resolve(pair.rel)
		if err != nil {
			return err
		}
		info, err := os.Stat(resolved)
		if err != nil {
			return validationError(ErrMissingArtifact, pair.rel, "not found")
		}
		if pair.dir && !info.IsDir() {
			return validationError(ErrMissingArtifact, pair.rel, "expected directory")
		}
		if !pair.dir && !info.Mode().IsRegular() {
			return validationError(ErrMissingArtifact, pair.rel, "expected regular file")
		}
	}
	archiveManifestRel := path.Join(b.Manifest.ArchiveRel, "inventory.json")
	archiveManifest, err := b.Resolve(archiveManifestRel)
	if err != nil {
		return err
	}
	info, err := os.Stat(archiveManifest)
	if err != nil || !info.Mode().IsRegular() {
		return validationError(ErrMissingArtifact, archiveManifestRel, "archive inventory missing")
	}
	return nil
}

func (b *Bundle) validateFileEntry(entry FileEntry) error {
	resolved, err := b.Resolve(entry.Path)
	if err != nil {
		return err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return validationError(ErrMissingArtifact, entry.Path, "file missing")
	}
	if !info.Mode().IsRegular() {
		return validationError(ErrCorruptArtifact, entry.Path, "not a regular file")
	}
	if info.Size() != entry.Size {
		return validationError(ErrCorruptArtifact, entry.Path, "size mismatch: got %d, want %d", info.Size(), entry.Size)
	}
	sum, _, err := fileSHA256(resolved)
	if err != nil {
		return validationError(ErrCorruptArtifact, entry.Path, "%v", err)
	}
	if sum != entry.SHA256 {
		return validationError(ErrCorruptArtifact, entry.Path, "sha256 mismatch")
	}
	return nil
}

// ReuseOptions specifies the parameters that must match for a cached bundle to be reused.
type ReuseOptions struct {
	RelatexVersion  string
	CollectorDigest string
	SearchEnvHash   string
	Engine          string
	AuthorMath      bool
	Main            string
	InputSHA256     string
	// Changed says what else the bundle was made from is no longer as it was, "" when nothing is.
	Changed func(*Bundle) string
}

// IsReusable opens and validates dir, verifies matching build/collector identity, search
// environment, parameters, and .fls dependency hashes (or InputSHA256 for archive inputs),
// and touches dir's mtime on a cache hit.
func IsReusable(dir string, opts ReuseOptions) (*Bundle, bool, string) {
	bundle, err := OpenAndValidate(dir)
	if err != nil {
		return nil, false, err.Error()
	}
	if reason := matchReuseMetadata(bundle.Manifest, opts); reason != "" {
		return nil, false, reason
	}
	if reason := changedInputs(bundle, opts); reason != "" {
		return nil, false, reason
	}
	_ = Touch(bundle.Dir)
	return bundle, true, ""
}

// InPlace is whether the directory still holds this bundle and not one another conversion sealed since.
func (b *Bundle) InPlace() bool {
	now, err := Open(b.Dir)
	if err != nil {
		return false
	}
	ours, oursErr := json.Marshal(b.Manifest)
	found, foundErr := json.Marshal(now.Manifest)
	return oursErr == nil && foundErr == nil && bytes.Equal(ours, found)
}

// changedInputs names the first input of the bundle that is no longer as it was, "" when all are.
func changedInputs(bundle *Bundle, opts ReuseOptions) string {
	if opts.InputSHA256 != "" {
		if bundle.Manifest.InputSHA256 != opts.InputSHA256 {
			return "archive input sha256 changed"
		}
	} else {
		if len(bundle.Manifest.FLSDeps) == 0 {
			return "bundle has no recorded .fls dependencies"
		}
		if ok, reason := DependenciesMatch(bundle.Manifest.FLSDeps); !ok {
			return reason
		}
	}
	if opts.Changed == nil {
		return ""
	}
	return opts.Changed(bundle)
}

func matchReuseMetadata(manifest Manifest, opts ReuseOptions) string {
	if opts.RelatexVersion != "" && manifest.RelatexVersion != opts.RelatexVersion {
		return "relatex version changed: " + manifest.RelatexVersion + " != " + opts.RelatexVersion
	}
	if opts.CollectorDigest != "" && manifest.CollectorDigest != opts.CollectorDigest {
		return "collector build/tex digest changed"
	}
	if opts.SearchEnvHash != "" && manifest.SearchEnvHash != opts.SearchEnvHash {
		return "search environment hash changed"
	}
	if opts.Engine != "" && manifest.Engine != opts.Engine {
		return "engine path changed: " + manifest.Engine + " != " + opts.Engine
	}
	if manifest.AuthorMath != opts.AuthorMath {
		return "author_math option changed"
	}
	if opts.Main != "" && manifest.Main != opts.Main {
		return "main file changed: " + manifest.Main + " != " + opts.Main
	}
	return ""
}

func copyDirectory(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if entry.Type()&fs.ModeSymlink != 0 {
			return validationError(ErrPathEscape, path, "symlink is not permitted in collector bundle")
		}
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		return copyRegularFile(path, target, info.Mode().Perm())
	})
}

func copyRegularFile(src, dst string, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("create parent for %s: %w", dst, err)
	}
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return fmt.Errorf("copy %s to %s: %w", src, dst, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("close %s: %w", dst, err)
	}
	return nil
}

func replaceDirectory(stage, dest string) error {
	backup := ""
	if _, err := os.Lstat(dest); err == nil {
		backup = dest + ".old-" + strconv.FormatInt(time.Now().UnixNano(), 10)
		if err := os.Rename(dest, backup); err != nil {
			return fmt.Errorf("move previous bundle %s: %w", dest, err)
		}
	}
	if err := os.Rename(stage, dest); err != nil {
		if backup != "" {
			_ = os.Rename(backup, dest)
		}
		return fmt.Errorf("publish bundle %s: %w", dest, err)
	}
	if backup != "" {
		_ = os.RemoveAll(backup)
	}
	return nil
}
