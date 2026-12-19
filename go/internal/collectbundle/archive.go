package collectbundle

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/command"
)

const (
	// maxArchiveBytes caps total uncompressed bytes extracted from one .rlx archive (2 GiB).
	maxArchiveBytes int64 = 2 << 30
	// maxArchiveFiles caps total tar entries extracted from one .rlx archive.
	maxArchiveFiles = 200_000
	// maxTrailingBytes caps gzip bytes allowed after tar's end-of-archive zero blocks.
	maxTrailingBytes int64 = 1 << 20
)

// ErrInvalidArchive is returned when a single-file .rlx archive is malformed, unsafe, or exceeds limits.
var ErrInvalidArchive = errors.New("invalid collector bundle archive")

var gzipMagic = [2]byte{0x1f, 0x8b}

// IsArchivePath reports whether path ends with a supported collector bundle archive suffix
// (.rlx, .tar.gz, or .tgz), case-insensitively.
func IsArchivePath(filePath string) bool {
	lower := strings.ToLower(strings.TrimSpace(filePath))
	return strings.HasSuffix(lower, ".rlx") || strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz")
}

// IsArchiveFile reports whether path is an existing regular file beginning with gzip magic bytes
// (0x1f, 0x8b), or matches IsArchivePath when path does not yet exist (e.g., an output target).
func IsArchiveFile(filePath string) bool {
	info, err := os.Stat(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return IsArchivePath(filePath)
		}
		return false
	}
	if !info.Mode().IsRegular() {
		return false
	}
	return hasGzipMagic(filePath)
}

func hasGzipMagic(filePath string) bool {
	f, err := os.Open(filePath)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var buf [2]byte
	n, err := io.ReadFull(f, buf[:])
	if err != nil && n < 2 {
		return false
	}
	return buf == gzipMagic
}

// Pack validates bundleDir and writes a deterministic gzip-compressed tar archive (.rlx)
// atomically via a sibling temporary file and rename.
func Pack(bundleDir, archivePath string) error {
	if strings.TrimSpace(archivePath) == "" {
		return validationError(ErrInvalidArchive, "", "archive output path is required")
	}
	bundle, err := OpenAndValidate(bundleDir)
	if err != nil {
		return err
	}
	entries, err := sortedArchiveEntries(bundle)
	if err != nil {
		return err
	}
	absArchive, err := filepath.Abs(archivePath)
	if err != nil {
		return fmt.Errorf("resolve archive path %s: %w", archivePath, err)
	}
	parent := filepath.Dir(absArchive)
	if mkErr := os.MkdirAll(parent, 0o755); mkErr != nil {
		return fmt.Errorf("create archive parent %s: %w", parent, mkErr)
	}
	return writeArchiveAtomic(bundle, entries, parent, absArchive)
}

func sortedArchiveEntries(bundle *Bundle) ([]string, error) {
	seen := map[string]struct{}{ManifestFile: {}}
	paths := make([]string, 0, len(bundle.Manifest.Files))
	for _, entry := range bundle.Manifest.Files {
		rel := path.Clean(entry.Path)
		if rel == ManifestFile {
			continue
		}
		if _, dup := seen[rel]; dup {
			return nil, validationError(ErrInvalidArchive, entry.Path, "duplicate file entry in manifest")
		}
		seen[rel] = struct{}{}
		paths = append(paths, entry.Path)
	}
	slices.Sort(paths)
	result := make([]string, 0, len(paths)+1)
	result = append(result, ManifestFile)
	return append(result, paths...), nil
}

func writeArchiveAtomic(bundle *Bundle, entries []string, parent, absArchive string) error {
	tmp, err := os.CreateTemp(parent, ".rlx-pack-*")
	if err != nil {
		return fmt.Errorf("create temporary archive: %w", err)
	}
	tmpPath := tmp.Name()
	keep := false
	defer func() {
		if !keep {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()
	if writeErr := writeTarGzip(tmp, bundle, entries); writeErr != nil {
		return writeErr
	}
	if chmodErr := os.Chmod(tmpPath, 0o644); chmodErr != nil {
		return fmt.Errorf("chmod temporary archive: %w", chmodErr)
	}
	if closeErr := tmp.Close(); closeErr != nil {
		return fmt.Errorf("close temporary archive: %w", closeErr)
	}
	if renameErr := os.Rename(tmpPath, absArchive); renameErr != nil {
		return fmt.Errorf("publish archive %s: %w", absArchive, renameErr)
	}
	keep = true
	return nil
}

func writeTarGzip(dst io.Writer, bundle *Bundle, entries []string) error {
	gw := gzip.NewWriter(dst)
	gw.Header = gzip.Header{OS: 255}
	tw := tar.NewWriter(gw)
	for _, rel := range entries {
		if err := appendRegularEntry(tw, bundle, rel); err != nil {
			_ = tw.Close()
			_ = gw.Close()
			return err
		}
	}
	if err := tw.Close(); err != nil {
		_ = gw.Close()
		return fmt.Errorf("finalize tar archive: %w", err)
	}
	if err := gw.Close(); err != nil {
		return fmt.Errorf("finalize gzip archive: %w", err)
	}
	return nil
}

func appendRegularEntry(tw *tar.Writer, bundle *Bundle, rel string) error {
	resolved, err := bundle.Resolve(rel)
	if err != nil {
		return err
	}
	info, err := os.Lstat(resolved)
	if err != nil {
		return validationError(ErrMissingArtifact, rel, "file missing during pack")
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return validationError(ErrPathEscape, rel, "symlink is not permitted in archive")
	}
	if !info.Mode().IsRegular() {
		return validationError(ErrInvalidArchive, rel, "not a regular file")
	}
	hdr := &tar.Header{
		Name:     rel,
		Mode:     0o644,
		Size:     info.Size(),
		Typeflag: tar.TypeReg,
		ModTime:  time.Unix(0, 0),
	}
	if copyErr := tw.WriteHeader(hdr); copyErr != nil {
		return fmt.Errorf("write tar header %s: %w", rel, copyErr)
	}
	in, err := os.Open(resolved)
	if err != nil {
		return fmt.Errorf("open %s: %w", rel, err)
	}
	defer func() { _ = in.Close() }()
	if _, copyErr := io.Copy(tw, in); copyErr != nil {
		return fmt.Errorf("write tar payload %s: %w", rel, copyErr)
	}
	return nil
}

// Unpack safely extracts a gzip-compressed tar collector bundle archive into destDir,
// verifies its manifest, schema version, and per-file SHA-256 digests, and returns the
// validated Bundle.
func Unpack(archivePath, destDir string) (*Bundle, error) {
	if strings.TrimSpace(destDir) == "" {
		return nil, validationError(ErrInvalidArchive, "", "destination directory is required")
	}
	destAbs, err := filepath.Abs(destDir)
	if err != nil {
		return nil, fmt.Errorf("resolve destination %s: %w", destDir, err)
	}
	parent := filepath.Dir(destAbs)
	if parent == destAbs {
		return nil, validationError(ErrInvalidArchive, destDir, "cannot unpack directly to filesystem root")
	}
	if mkErr := os.MkdirAll(parent, 0o755); mkErr != nil {
		return nil, fmt.Errorf("create destination parent %s: %w", parent, mkErr)
	}
	stage, err := os.MkdirTemp(parent, ".rlx-unpack-*")
	if err != nil {
		return nil, fmt.Errorf("create unpack staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(stage) }()

	if extractErr := extractArchiveFile(archivePath, stage); extractErr != nil {
		return nil, extractErr
	}
	bundle, err := OpenAndValidate(stage)
	if err != nil {
		return nil, err
	}
	if replaceErr := replaceDirectory(stage, destAbs); replaceErr != nil {
		return nil, replaceErr
	}
	return &Bundle{Dir: destAbs, Manifest: bundle.Manifest}, nil
}

func extractArchiveFile(archivePath, stage string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open archive %s: %w", archivePath, err)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat archive %s: %w", archivePath, err)
	}
	if !info.Mode().IsRegular() {
		return validationError(ErrInvalidArchive, archivePath, "archive path is not a regular file")
	}
	gr, err := gzip.NewReader(f)
	if err != nil {
		return validationError(ErrInvalidArchive, archivePath, "invalid gzip header: %v", err)
	}
	if err := extractTarStream(gr, stage, archivePath); err != nil {
		_ = gr.Close()
		return err
	}
	if err := gr.Close(); err != nil {
		return validationError(ErrInvalidArchive, archivePath, "invalid gzip stream: %v", err)
	}
	return nil
}

type unpackState struct {
	stage      string
	seenFiles  map[string]struct{}
	seenDirs   map[string]struct{}
	entryCount int
	totalBytes int64
}

func extractTarStream(gr *gzip.Reader, stage, archivePath string) error {
	tr := tar.NewReader(gr)
	state := &unpackState{
		stage:     stage,
		seenFiles: make(map[string]struct{}),
		seenDirs:  make(map[string]struct{}),
	}
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return validationError(ErrInvalidArchive, archivePath, "corrupt tar stream: %v", err)
		}
		if err := state.extractEntry(tr, hdr); err != nil {
			return err
		}
	}
	n, err := io.Copy(io.Discard, io.LimitReader(gr, maxTrailingBytes+1))
	if err != nil {
		return validationError(ErrInvalidArchive, archivePath, "corrupt gzip trailer: %v", err)
	}
	if n > maxTrailingBytes {
		return validationError(ErrInvalidArchive, archivePath, "excessive trailing bytes after tar archive")
	}
	return nil
}

func (s *unpackState) extractEntry(tr *tar.Reader, hdr *tar.Header) error {
	s.entryCount++
	if s.entryCount > maxArchiveFiles {
		return validationError(ErrInvalidArchive, hdr.Name, "exceeds maximum archive entry count (%d)", maxArchiveFiles)
	}
	cleaned, err := validateTarPath(hdr.Name, hdr.Typeflag)
	if err != nil {
		return err
	}
	if cleaned == "." {
		return nil
	}
	target := filepath.Join(s.stage, filepath.FromSlash(cleaned))
	if !isWithin(s.stage, target) {
		return validationError(ErrPathEscape, hdr.Name, "archive entry escapes destination")
	}
	switch hdr.Typeflag {
	case tar.TypeDir:
		return s.extractDir(cleaned, target)
	case tar.TypeReg:
		return s.extractFile(tr, hdr, cleaned, target)
	case tar.TypeSymlink, tar.TypeLink:
		return validationError(ErrPathEscape, hdr.Name, "links are not permitted in collector bundle archive")
	default:
		return validationError(ErrInvalidArchive, hdr.Name, "unsupported tar entry type %q", hdr.Typeflag)
	}
}

func validateTarPath(raw string, typeflag byte) (string, error) {
	if raw == "" || strings.ContainsRune(raw, 0) || strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, `\`) || filepath.IsAbs(raw) {
		return "", validationError(ErrPathEscape, raw, "must be a non-empty relative path")
	}
	if strings.ContainsRune(raw, '\\') {
		return "", validationError(ErrPathEscape, raw, "backslash is not permitted in archive path")
	}
	for seg := range strings.SplitSeq(raw, "/") {
		if seg == ".." {
			return "", validationError(ErrPathEscape, raw, "path traversal is not permitted in archive")
		}
	}
	cleaned := path.Clean(raw)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", validationError(ErrPathEscape, raw, "archive entry escapes destination")
	}
	if cleaned == "." && typeflag != tar.TypeDir {
		return "", validationError(ErrPathEscape, raw, "non-directory entry cannot target archive root")
	}
	return cleaned, nil
}

func (s *unpackState) extractDir(cleaned, target string) error {
	if _, exists := s.seenFiles[cleaned]; exists {
		return validationError(ErrInvalidArchive, cleaned, "duplicate path collides with file entry")
	}
	if _, exists := s.seenDirs[cleaned]; exists {
		return validationError(ErrInvalidArchive, cleaned, "duplicate directory entry")
	}
	s.seenDirs[cleaned] = struct{}{}
	return os.MkdirAll(target, 0o755)
}

func (s *unpackState) extractFile(tr *tar.Reader, hdr *tar.Header, cleaned, target string) error {
	if _, exists := s.seenFiles[cleaned]; exists {
		return validationError(ErrInvalidArchive, cleaned, "duplicate file entry")
	}
	if _, exists := s.seenDirs[cleaned]; exists {
		return validationError(ErrInvalidArchive, cleaned, "duplicate path collides with directory entry")
	}
	if hdr.Size < 0 || hdr.Size > maxArchiveBytes-s.totalBytes {
		return validationError(ErrInvalidArchive, cleaned, "archive exceeds maximum unpacked size (%d bytes)", maxArchiveBytes)
	}
	s.seenFiles[cleaned] = struct{}{}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("create parent directory for %s: %w", cleaned, err)
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("create %s: %w", cleaned, err)
	}
	remaining := maxArchiveBytes - s.totalBytes
	written, copyErr := io.Copy(out, io.LimitReader(tr, remaining+1))
	closeErr := out.Close()
	if copyErr != nil {
		return fmt.Errorf("extract %s: %w", cleaned, copyErr)
	}
	if written > remaining {
		return validationError(ErrInvalidArchive, cleaned, "archive exceeds maximum unpacked size (%d bytes)", maxArchiveBytes)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", cleaned, closeErr)
	}
	s.totalBytes += written
	return nil
}

// OpenAny opens either a sealed CollectorBundle directory or a single-file .rlx/gzip archive.
// For archives, it unpacks into a temporary directory under scratchRoot (or command.ReadScratch
// when scratchRoot is empty) and returns a cleanup function that removes that temporary directory.
// On error, any temporary directory is cleaned up automatically and cleanup is a safe no-op.
func OpenAny(bundlePath, scratchRoot string) (bundle *Bundle, cleanup func(), err error) {
	noop := func() {}
	info, err := os.Stat(bundlePath)
	if err != nil {
		return nil, noop, fmt.Errorf("stat collector bundle %s: %w", bundlePath, err)
	}
	if info.IsDir() {
		bundle, err = OpenAndValidate(bundlePath)
		return bundle, noop, err
	}
	if !info.Mode().IsRegular() || (!IsArchivePath(bundlePath) && !hasGzipMagic(bundlePath)) {
		return nil, noop, validationError(ErrInvalidArchive, bundlePath, "expected bundle directory or .rlx archive file")
	}
	tmpDir, err := createUnpackScratch(scratchRoot)
	if err != nil {
		return nil, noop, err
	}
	bundle, err = Unpack(bundlePath, tmpDir)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, noop, err
	}
	return bundle, func() { _ = os.RemoveAll(tmpDir) }, nil
}

func createUnpackScratch(scratchRoot string) (string, error) {
	if scratchRoot == "" {
		return command.ReadScratch("rlx-bundle-*")
	}
	if err := os.MkdirAll(scratchRoot, 0o755); err != nil {
		return "", fmt.Errorf("create scratch root %s: %w", scratchRoot, err)
	}
	dir, err := os.MkdirTemp(scratchRoot, "rlx-bundle-*")
	if err != nil {
		return "", fmt.Errorf("create unpack temp dir: %w", err)
	}
	return dir, nil
}
