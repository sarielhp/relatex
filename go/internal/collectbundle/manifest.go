// Package collectbundle owns the sealed CollectorBundle directory boundary between
// relatex's collect phase (stages 01-input and 02-engine) and its export phase
// (stages 03-reconcile through 07-publish), per decision 206.
package collectbundle

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// ManifestFile is the manifest file stored at the root of a sealed bundle directory.
	ManifestFile = "bundle-manifest.json"
	// SchemaVersion identifies the layout and manifest schema of a CollectorBundle.
	SchemaVersion = "relatex.collect-bundle/v1"
	// DefaultCacheGB is the default LRU cap for the managed collect bundle cache.
	DefaultCacheGB = 2
	// CacheEnvVar overrides DefaultCacheGB (in gigabytes, positive float allowed).
	CacheEnvVar = "RELATEX_COLLECT_CACHE_GB"
	// CacheDirEnvVar overrides the root directory of the managed collect bundle cache.
	CacheDirEnvVar = "RELATEX_COLLECT_CACHE_DIR"
	// MinPruneAge prevents LRU pruning from removing recently created or touched bundles.
	MinPruneAge = 60 * time.Second
)

var (
	// ErrMissingManifest is returned when a bundle directory lacks bundle-manifest.json.
	ErrMissingManifest = errors.New("missing collector bundle manifest")
	// ErrInvalidManifest is returned when bundle-manifest.json cannot be parsed or lacks required fields.
	ErrInvalidManifest = errors.New("invalid collector bundle manifest")
	// ErrSchemaMismatch is returned when collector_schema_version does not match SchemaVersion.
	ErrSchemaMismatch = errors.New("collector bundle schema mismatch")
	// ErrMissingArtifact is returned when a manifest-listed file or required artifact is absent.
	ErrMissingArtifact = errors.New("missing collector bundle artifact")
	// ErrCorruptArtifact is returned when a sealed file fails its size or SHA-256 check.
	ErrCorruptArtifact = errors.New("corrupt collector bundle artifact")
	// ErrPathEscape is returned when a bundle path escapes the bundle directory or traverses a symlink.
	ErrPathEscape = errors.New("collector bundle path escapes root")
)

// ValidationError describes a typed bundle integrity or schema failure.
type ValidationError struct {
	Kind   error
	Path   string
	Detail string
}

// Error implements error.
func (e *ValidationError) Error() string {
	if e.Path != "" && e.Detail != "" {
		return fmt.Sprintf("%s: %s: %s", e.Kind, e.Path, e.Detail)
	}
	if e.Path != "" {
		return fmt.Sprintf("%s: %s", e.Kind, e.Path)
	}
	if e.Detail != "" {
		return fmt.Sprintf("%s: %s", e.Kind, e.Detail)
	}
	return e.Kind.Error()
}

// Unwrap returns the sentinel error category for errors.Is.
func (e *ValidationError) Unwrap() error { return e.Kind }

func validationError(kind error, path, format string, args ...any) error {
	return &ValidationError{Kind: kind, Path: path, Detail: fmt.Sprintf(format, args...)}
}

// Dependency records an input file observed via LuaLaTeX -recorder (.fls).
type Dependency struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// FileEntry records one sealed regular file inside the bundle directory.
type FileEntry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Degradation records a non-fatal collect-phase degradation carried into export.
type Degradation struct {
	Layer  string `json:"layer"`
	Level  string `json:"level"`
	Reason string `json:"reason"`
	Effect string `json:"effect"`
}

// Artifacts indexes the key collector outputs inside the sealed bundle using slash-separated relative paths.
type Artifacts struct {
	Events  []string `json:"events,omitempty"`
	Glyphs  []string `json:"glyphs,omitempty"`
	Tree    string   `json:"tree,omitempty"`
	PDF     string   `json:"pdf"`
	Synctex string   `json:"synctex,omitempty"`
	FLS     []string `json:"fls,omitempty"`
	Probe   string   `json:"probe"`
	Archive string   `json:"archive"`
	Figs    []string `json:"figs,omitempty"`
}

// Manifest is the versioned metadata written to bundle-manifest.json.
type Manifest struct {
	CollectorSchemaVersion string        `json:"collector_schema_version"`
	CollectorDigest        string        `json:"collector_digest,omitempty"`
	SearchEnvHash          string        `json:"search_env_hash,omitempty"`
	RelatexVersion         string        `json:"relatex_version"`
	InputPath              string        `json:"input_path"`
	InputSHA256            string        `json:"input_sha256,omitempty"`
	Main                   string        `json:"main,omitempty"`
	Engine                 string        `json:"engine,omitempty"`
	AuthorMath             bool          `json:"author_math"`
	CreatedAt              string        `json:"created_at"`
	ArchiveRel             string        `json:"archive_rel"`
	ProbeRel               string        `json:"probe_rel"`
	PDFRel                 string        `json:"pdf_rel"`
	FLSDeps                []Dependency  `json:"fls_deps"`
	Artifacts              Artifacts     `json:"artifacts"`
	Files                  []FileEntry   `json:"files"`
	Degradations           []Degradation `json:"degradations,omitempty"`
	// TexSearchPath is the caller TEXINPUTS as written, the home directory shown as ~, empty for a hermetic run.
	TexSearchPath string `json:"tex_search_path,omitempty"`
	// Kept is what a later run compares before it uses the collection again.
	Kept *Kept `json:"kept,omitempty"`
}

// Bundle is an opened CollectorBundle backed by a directory on disk.
type Bundle struct {
	Dir      string
	Manifest Manifest
}

// PDFPath returns the absolute path to the sealed ordinary PDF.
func (b *Bundle) PDFPath() string {
	return filepath.Join(b.Dir, filepath.FromSlash(b.Manifest.PDFRel))
}

// ProbeDir returns the absolute path to the sealed probe directory.
func (b *Bundle) ProbeDir() string {
	return filepath.Join(b.Dir, filepath.FromSlash(b.Manifest.ProbeRel))
}

// ArchiveDir returns the absolute path to the sealed stage-01 archive directory.
func (b *Bundle) ArchiveDir() string {
	return filepath.Join(b.Dir, filepath.FromSlash(b.Manifest.ArchiveRel))
}

// ArchiveManifestPath returns the absolute path to archive/inventory.json inside the bundle.
func (b *Bundle) ArchiveManifestPath() string {
	return filepath.Join(b.ArchiveDir(), "inventory.json")
}

// Resolve converts a slash-separated bundle-relative path to an absolute path, rejecting
// traversal, absolute paths, and symlink components escaping the bundle directory.
func (b *Bundle) Resolve(rel string) (string, error) {
	if rel == "" || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) || filepath.IsAbs(rel) {
		return "", validationError(ErrPathEscape, rel, "must be a non-empty relative path")
	}
	cleaned := filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.ContainsRune(cleaned, 0) {
		return "", validationError(ErrPathEscape, rel, "path escapes bundle directory")
	}
	root := filepath.Clean(b.Dir)
	candidate := filepath.Join(root, filepath.FromSlash(cleaned))
	current := root
	for part := range strings.SplitSeq(cleaned, "/") {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", validationError(ErrPathEscape, rel, "symlink inside bundle is not allowed")
		}
	}
	relCheck, err := filepath.Rel(root, candidate)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return "", validationError(ErrPathEscape, rel, "path escapes bundle directory")
	}
	return candidate, nil
}
