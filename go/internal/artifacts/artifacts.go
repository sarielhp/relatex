// Package artifacts is the Go port of Relatex::ArtifactResolver: logical artifact names
// resolved inside an immutable root against their inventoried digests, and producer path
// prefixes mapped to the directories that hold them now.
package artifacts

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/fspath"
)

// SourceInfo is a source file's identity record.
type SourceInfo struct {
	ID     string
	File   string
	SHA256 string
	Bytes  int64
}

// ToMap converts SourceInfo into its JSON object form.
func (s SourceInfo) ToMap() map[string]any {
	return map[string]any{"id": s.ID, "file": s.File, "sha256": s.SHA256, "bytes": s.Bytes}
}

func fail(format string, args ...any) { panic(fmt.Errorf(format, args...)) }

// Resolver is ArtifactResolver: a root, its inventory (name to SHA-256) and the prefixes of
// a producer's paths.
type Resolver struct {
	Root     string
	Files    map[string]string
	prefixes map[string]string
	order    []string
}

// New is ArtifactResolver.new(root:, files:, prefixes:); root is resolved to its real path.
func New(root string, files, prefixes map[string]string) *Resolver {
	resolved, err := fspath.Real(root)
	if err != nil {
		fail("%v", err)
	}
	r := &Resolver{Root: resolved, Files: files, prefixes: map[string]string{}}
	for old, current := range prefixes {
		r.prefixes[ExpandPath(old, "")] = ExpandPath(current, "")
	}
	for prefix := range r.prefixes {
		r.order = append(r.order, prefix)
	}
	// The longest prefix first (Ruby's sort_by is not stable; equal lengths are distinct paths).
	sort.SliceStable(r.order, func(i, j int) bool { return len(r.order[i]) > len(r.order[j]) })
	return r
}

// Canonical collapses doubled slashes: an author's "figures//a.pdf" names the inventoried
// "figures/a.pdf". Escapes and absolute names stay for Relative to refuse.
func Canonical(name string) string {
	for strings.Contains(name, "//") {
		name = strings.ReplaceAll(name, "//", "/")
	}
	return name
}

// Relative is ArtifactResolver.relative!: a logical name without escapes.
func Relative(name string) string {
	return fspath.Relative(name)
}

// Resolve is ArtifactResolver#resolve: the inventoried file, unchanged, inside the root.
func (r *Resolver) Resolve(name string) string {
	name = Canonical(name)
	Relative(name)
	expected, ok := r.Files[name]
	if !ok {
		fail("Uninventoried artifact: %s", name)
	}
	path, err := fspath.Real(filepath.Join(r.Root, name))
	if err != nil {
		fail("%v", err)
	}
	if !fspath.Inside(r.Root, path) {
		fail("Artifact escapes immutable root")
	}
	if command.FileDigest(path) != expected {
		fail("Changed artifact: %s", name)
	}
	return path
}

// SourceRecord is ArtifactResolver#source as a typed SourceInfo.
func (r *Resolver) SourceRecord(name string) SourceInfo {
	path := r.Resolve(name)
	hash := command.FileDigest(path)
	info, err := os.Stat(path)
	if err != nil {
		fail("%v", err)
	}
	identity, err := canonjson.Marshal([]any{name, hash})
	if err != nil {
		fail("%v", err)
	}
	sum := sha256.Sum256(identity)
	return SourceInfo{ID: "source:" + hex.EncodeToString(sum[:]), File: name, SHA256: hash, Bytes: info.Size()}
}

// Source is ArtifactResolver#source: a source file's identity record.
func (r *Resolver) Source(name string) map[string]any {
	return r.SourceRecord(name).ToMap()
}

// Translate is ArtifactResolver#translate: a path under a producer prefix, mapped to the
// directory that holds it now.
func (r *Resolver) Translate(path, relativeTo string) string {
	absolute := ExpandPath(path, relativeTo)
	for _, prefix := range r.order {
		if fspath.Within(prefix, absolute) {
			rest := fspath.Name(prefix, absolute)
			if fspath.Equal(prefix, absolute) {
				return r.prefixes[prefix] + string(filepath.Separator) // File.join(dir, "")
			}
			return filepath.Join(r.prefixes[prefix], filepath.FromSlash(rest))
		}
	}
	return absolute
}

// ExpandPath is File.expand_path(path, base); an empty base is the working directory.
func ExpandPath(path, base string) string {
	return fspath.ExpandPath(path, base)
}

// FileManifest is file_manifest(root, '**/*') (or '{top,...}/**/*'): every file under root,
// or under each top directory of it, named relative to root, with its SHA-256. Dir.glob skips
// dot files and dot directories and does not descend into linked directories.
func FileManifest(root string, tops ...string) map[string]any {
	return fileInventory(root, func(path string) any { return command.FileDigest(path) }, tops)
}

// FileDigests inventories the same paths as FileManifest, with typed SHA-256 values.
func FileDigests(root string, tops ...string) map[string]string {
	return fileInventory(root, command.FileDigest, tops)
}

// A digest refusal is a stage failure. Inventory walk errors have their own class.
func fileInventory[T any](root string, digest func(string) T, tops []string) map[string]T {
	files, err := readFileManifest(root, func(path string) (T, error) {
		return digest(path), nil
	}, tops...)
	if err != nil {
		fail("%v", err)
	}
	return files
}

// ReadFileManifest returns the file inventory or the first walk or digest error.
func ReadFileManifest(root string, tops ...string) (map[string]any, error) {
	return readFileManifest(root, func(path string) (any, error) { return command.DigestFile(path) }, tops...)
}

func readFileManifest[T any](root string, digestFile func(string) (T, error), tops ...string) (map[string]T, error) {
	files := map[string]T{}
	if len(tops) == 0 {
		tops = []string{"."}
	}
	for _, top := range tops {
		start := filepath.Join(root, top)
		err := filepath.WalkDir(start, func(path string, entry os.DirEntry, err error) error {
			name, digest, keep, err := manifestEntry(root, start, path, entry, err, digestFile)
			if err != nil {
				return err
			}
			if keep {
				files[name] = digest
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

// manifestEntry is the inventory record of one walked path: the file's name and digest, or no
// record. A missing top directory and a link that does not resolve are no files of the tree; a
// dot file or dot directory is skipped (Dir.glob skips them), and so is anything not a regular file.
func manifestEntry[T any](root, start, path string, entry os.DirEntry, walkErr error, digestFile func(string) (T, error)) (string, T, bool, error) {
	var zero T
	if walkErr != nil {
		if path == start && os.IsNotExist(walkErr) {
			return "", zero, false, nil
		}
		return "", zero, false, walkErr
	}
	if path != start && strings.HasPrefix(entry.Name(), ".") {
		if entry.IsDir() {
			return "", zero, false, filepath.SkipDir
		}
		return "", zero, false, nil
	}
	info, statErr := os.Stat(path)
	if statErr != nil {
		// A link that does not resolve is no file of the tree; another stat error is.
		if errors.Is(statErr, os.ErrNotExist) {
			return "", zero, false, nil
		}
		return "", zero, false, statErr
	}
	if !info.Mode().IsRegular() {
		return "", zero, false, nil
	}
	name, _ := filepath.Rel(root, path)
	digest, err := digestFile(path)
	if err != nil {
		return "", zero, false, err
	}
	return fspath.Slash(name), digest, true, nil
}
