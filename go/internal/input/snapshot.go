package input

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/fspath"
)

// Capture is SourceSnapshot.capture: a ZIP checked into directory/input, or a paper directory
// zipped into directory/directory-source.zip first; then the main file selected.
func Capture(input, directory, main string, exclude, ignore []string) *Archive {
	return CaptureWithProducts(input, directory, main, exclude, ignore, nil)
}

// DirectoryProducts returns names relative to a directory snapshot that match the
// publication record for its main file. The hashes are those checked by directoryZIP.
type DirectoryProducts func(directory, main string, digests map[string]string) []string

// CaptureWithProducts excludes verified products before writing the build's source ZIP.
func CaptureWithProducts(input, directory, main string, exclude, ignore []string, products DirectoryProducts) *Archive {
	resolved, err := fspath.RealAbs(input)
	check(err)
	path := resolved
	var skipped []any
	selected := main
	if info, statErr := os.Stat(resolved); statErr == nil && info.IsDir() {
		path, skipped = directoryZIP(resolved, directory, exclude, func(names []string, digests map[string]string) []string {
			if products == nil {
				return nil
			}
			if selected == "" {
				selected, _, _ = sourceDirectory(resolved).selectMain(names, "", ignore)
			}
			return products(resolved, selected, digests)
		})
	}
	archive := NewArchive(path, filepath.Join(directory, "input"))
	if len(skipped) > 0 {
		archive.Manifest["skipped"] = skipped
	}
	if archived := archive.SelectMain(main, ignore); selected != "" && archived != selected {
		fail("Main file changed during snapshot")
	}
	return archive
}

func within(path, root string) bool { return fspath.Within(root, path) }

// WriteAtomicNamed stages each published product as .relatex-pub-<product>.<nonce>.tmp.
var publicationTemp = regexp.MustCompile(`^\.relatex-pub-.+\.(?:pdf|synctex\.gz|bbl)\.(0|[1-9][0-9]{0,9})\.tmp$`)

// os.CreateTemp formats a uint32 nonce in decimal without padding.
func publicationStagingFile(name string) bool {
	match := publicationTemp.FindStringSubmatch(name)
	if match == nil {
		return false
	}
	_, err := strconv.ParseUint(match[1], 10, 32)
	return err == nil
}

// excludedPaths normalizes exclusion paths for comparison against the symlink-resolved input root.
// Both the absolute path and the path with any symlinked ancestor resolved are kept, so an output
// directory reached through a symlink matches entries walked under the real input root without
// dereferencing a symlink at the excluded leaf itself.
func excludedPaths(exclude []string) []string {
	excluded := make([]string, 0, len(exclude)*2)
	add := func(path string) {
		if !slices.Contains(excluded, path) {
			excluded = append(excluded, path)
		}
	}
	for _, path := range exclude {
		if path == "" {
			continue // no path; made absolute, it would be the current directory
		}
		absolute, err := filepath.Abs(path)
		check(err)
		add(absolute)
		if resolved := realAncestorPath(absolute); resolved != "" {
			add(resolved)
		}
	}
	return excluded
}

// realAncestorPath resolves symlinks along the longest existing ancestor directory of absolute
// (starting at its parent so a symlink at the leaf keeps its own name), reattaching the remaining
// suffix. Returns "" if no ancestor resolves or the result equals absolute.
func realAncestorPath(absolute string) string {
	dir := filepath.Dir(absolute)
	if dir == absolute {
		return ""
	}
	tail := []string{filepath.Base(absolute)}
	for {
		if realDir, err := fspath.Real(dir); err == nil {
			joined := filepath.Join(append([]string{realDir}, tail...)...)
			if joined != absolute {
				return joined
			}
			return ""
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		tail = append([]string{filepath.Base(dir)}, tail...)
		dir = parent
	}
}

// directoryZIP is SourceSnapshot.directory_zip: the directory's files, outside the excluded
// paths, zipped as rubyzip zips them, and checked against the files after zipping.
func directoryZIP(input, output string, exclude []string, products func([]string, map[string]string) []string) (string, []any) {
	excluded := excludedPaths(exclude)
	if within(output, input) && !slices.ContainsFunc(excluded, func(path string) bool { return within(output, path) }) {
		fail("Snapshot output inside source must be explicitly excluded")
	}
	files, skipped := sourceFiles(input, excluded)
	expected := map[string]string{}
	names := []string{}
	for _, file := range files {
		name := fspath.Name(input, file)
		names = append(names, name)
		expected[name] = fileDigest(file)
	}
	slices.Sort(names)
	omit := products(names, expected)
	sourceNames := slices.DeleteFunc(slices.Clone(names), func(name string) bool { return slices.Contains(omit, name) })
	var total int64
	for _, name := range sourceNames {
		info, err := os.Stat(filepath.Join(input, name))
		check(err)
		total += info.Size()
	}
	if total > Limits["expanded_bytes"] {
		fail("Source expanded byte limit exceeded")
	}
	path := filepath.Join(output, "directory-source.zip")
	writeZip(path, sourceNames, func(name string) []byte {
		data, err := os.ReadFile(filepath.Join(input, name))
		check(err)
		return data
	})
	for _, name := range names {
		if fileDigest(filepath.Join(input, name)) != expected[name] {
			fail("Input changed during snapshot: %s", name)
		}
	}
	verifyZIP(path, expected)
	return path, skipped
}

// SourceNames are the files a snapshot of the directory would hold, by their sorted names relative to it.
func SourceNames(directory string, exclude []string) []string {
	files, _ := sourceFiles(directory, excludedPaths(exclude))
	for index, file := range files {
		files[index] = fspath.Name(directory, file)
	}
	slices.Sort(files)
	return files
}

// sourceFiles is SourceSnapshot.source_files: every regular file, plus every symbolic link to a
// regular file or a non-cyclic directory, kept under the link's name with the target's bytes,
// failing on more kept entries than the limit. Dangling links, links to an ancestor directory
// (a cycle), and special files are skipped and returned as {path, code, reason} records.
func sourceFiles(input string, excluded []string) (files []string, skipped []any) {
	root, err := fspath.Real(input)
	check(err)
	walker := snapshotWalker{input: input, excluded: excluded, ancestors: map[string]bool{root: true}}
	check(walker.walk(input, root))
	return walker.files, walker.skipped
}

// snapshotWalker is one directory walk. ancestors holds the actual paths of the directories on
// the current stack, so a symbolic link back to one is a cycle rather than an endless descent.
type snapshotWalker struct {
	input     string
	excluded  []string
	ancestors map[string]bool
	files     []string
	skipped   []any
	entries   int64
}

func (w *snapshotWalker) walk(directory, actual string) error {
	entries, err := os.ReadDir(actual)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := w.visit(filepath.Join(directory, entry.Name()), filepath.Join(actual, entry.Name()), entry); err != nil {
			return err
		}
	}
	return nil
}

func (w *snapshotWalker) skip(path string, entry fs.DirEntry, reason string) {
	w.skipped = append(w.skipped, skippedEntry(w.input, path, entry, reason))
}

func (w *snapshotWalker) visit(path, actual string, entry fs.DirEntry) error {
	if slices.ContainsFunc(w.excluded, func(excludedPath string) bool { return within(path, excludedPath) }) {
		return nil
	}
	mode := entry.Type()
	if mode.IsRegular() && publicationStagingFile(entry.Name()) {
		return nil
	}
	if unportableName(entry.Name()) {
		w.skip(path, entry, "file name with a backslash or control character cannot be stored portably in the snapshot")
		return nil
	}
	isDirectory, isRegular := entry.IsDir(), mode.IsRegular()
	if mode&fs.ModeSymlink != 0 {
		target, err := fspath.Real(path)
		if err != nil {
			w.skip(path, entry, "dangling symbolic link")
			return nil
		}
		info, err := os.Stat(target)
		if err != nil {
			w.skip(path, entry, "dangling symbolic link")
			return nil
		}
		actual, isDirectory, isRegular = target, info.IsDir(), info.Mode().IsRegular()
	}
	if !isDirectory && !isRegular {
		w.skip(path, entry, "special file (socket, FIFO or device)")
		return nil
	}
	if isDirectory && w.ancestors[actual] {
		w.skip(path, entry, "symbolic link cycle")
		return nil
	}
	w.entries++
	if w.entries > Limits["entries"] {
		fail("Source entry limit exceeded")
	}
	if !isDirectory {
		w.files = append(w.files, path)
		return nil
	}
	w.ancestors[actual] = true
	err := w.walk(path, actual)
	delete(w.ancestors, actual)
	return err
}

// skippedEntry is the record of a skipped entry: its relative path, diagnostic code and reason.
func skippedEntry(input, path string, entry fs.DirEntry, reason string) map[string]any {
	code := "input.special_skipped"
	switch {
	case unportableName(entry.Name()):
		code = "input.name_skipped"
	case entry.Type()&fs.ModeSymlink != 0:
		code = "input.symlink_skipped"
	}
	return map[string]any{"path": fspath.Name(input, path), "code": code, "reason": reason}
}

// verifyZIP is SourceSnapshot.verify_zip: every entry read back with the source file's digest.
func verifyZIP(path string, expected map[string]string) {
	data, err := os.ReadFile(path)
	check(err)
	for _, entry := range centralDirectory(data) {
		var content strings.Builder
		archive := &Archive{}
		archive.copyEntry(data, entry, &content)
		if digest([]byte(content.String())) != expected[entry.name] {
			fail("Directory ZIP differs from source snapshot")
		}
	}
}

// unportableName is a file name the snapshot ZIP cannot hold portably: a backslash or a control
// character (readers rewrite the former as a slash).
func unportableName(name string) bool { return unsafeName.MatchString(name) }
