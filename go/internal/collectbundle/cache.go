package collectbundle

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/lockfile"
)

const bytesPerGB = 1024 * 1024 * 1024

// CacheRoot resolves the managed collect-bundle cache directory.
// Precedence: explicit base, RELATEX_COLLECT_CACHE_DIR, $RELATEX_PROJECTS_DIR/_collect-bundles,
// then fallbackCacheRoot/collect-bundles.
func CacheRoot(base, fallbackCacheRoot string) string {
	if base != "" {
		return base
	}
	if env := os.Getenv(CacheDirEnvVar); env != "" {
		return env
	}
	if projects := os.Getenv("RELATEX_PROJECTS_DIR"); projects != "" {
		return filepath.Join(projects, "_collect-bundles")
	}
	return filepath.Join(fallbackCacheRoot, "collect-bundles")
}

// CacheMaxBytes returns the configured LRU cache ceiling from RELATEX_COLLECT_CACHE_GB,
// defaulting to DefaultCacheGB (2 GB) when unset, invalid, or non-positive.
func CacheMaxBytes() int64 {
	raw := strings.TrimSpace(os.Getenv(CacheEnvVar))
	if raw == "" {
		return DefaultCacheGB * bytesPerGB
	}
	gb, err := strconv.ParseFloat(raw, 64)
	if err != nil || gb <= 0 {
		return DefaultCacheGB * bytesPerGB
	}
	return int64(gb * float64(bytesPerGB))
}

// CacheDir returns the single overwritten bundle directory for (canonicalInput, mainFile).
func CacheDir(root, canonicalInput, mainFile string) string {
	sum := sha256.Sum256([]byte(canonicalInput + "\x00" + mainFile))
	return filepath.Join(root, hex.EncodeToString(sum[:])[:16])
}

func lockPath(dir string) string {
	return filepath.Join(filepath.Dir(dir), "."+filepath.Base(dir)+".lock")
}

// WithDirLock executes fn while holding an exclusive lock beside dir.
func WithDirLock(dir string, fn func() error) error {
	path := lockPath(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create lock parent %s: %w", filepath.Dir(path), err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("open lock %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	if err := lockfile.Lock(file); err != nil {
		return err
	}
	defer func() { _ = lockfile.Unlock(file) }()
	return fn()
}

// Touch updates dir's access and modification timestamps to now for LRU tracking.
func Touch(dir string) error {
	now := time.Now()
	return os.Chtimes(dir, now, now)
}

// PruneReport summarizes one LRU cache pruning pass.
type PruneReport struct {
	Scanned        int
	Removed        []string
	FreedBytes     int64
	RemainingBytes int64
	SkippedActive  int
}

// PruneLRU removes oldest bundle directories under root until total size <= maxBytes,
// skipping entries modified within MinPruneAge or currently locked.
func PruneLRU(root string, maxBytes int64) (PruneReport, error) {
	return PruneLRUWithOptions(root, maxBytes, MinPruneAge, time.Now())
}

type pruneCandidate struct {
	path    string
	size    int64
	modTime time.Time
}

// PruneLRUWithOptions runs LRU pruning with explicit minAge and reference clock.
func PruneLRUWithOptions(root string, maxBytes int64, minAge time.Duration, now time.Time) (PruneReport, error) {
	var report PruneReport
	if maxBytes < 0 {
		return report, nil
	}
	candidates, total, err := scanCacheCandidates(root)
	if err != nil {
		return report, err
	}
	report.Scanned = len(candidates)
	report.RemainingBytes = total
	if total <= maxBytes {
		return report, nil
	}
	sort.Slice(candidates, func(i, j int) bool {
		if !candidates[i].modTime.Equal(candidates[j].modTime) {
			return candidates[i].modTime.Before(candidates[j].modTime)
		}
		return candidates[i].path < candidates[j].path
	})
	for _, item := range candidates {
		if report.RemainingBytes <= maxBytes {
			break
		}
		if now.Sub(item.modTime) < minAge {
			report.SkippedActive++
			continue
		}
		removed, err := tryRemoveBundle(item.path)
		if err != nil {
			return report, err
		}
		if !removed {
			report.SkippedActive++
			continue
		}
		report.Removed = append(report.Removed, item.path)
		report.FreedBytes += item.size
		report.RemainingBytes -= item.size
	}
	return report, nil
}

func scanCacheCandidates(root string) ([]pruneCandidate, int64, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, nil
		}
		return nil, 0, fmt.Errorf("read collect cache root %s: %w", root, err)
	}
	var candidates []pruneCandidate
	var total int64
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") || !entry.IsDir() {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		if info, statErr := os.Stat(filepath.Join(dir, ManifestFile)); statErr != nil || !info.Mode().IsRegular() {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		size := dirSize(dir)
		total += size
		candidates = append(candidates, pruneCandidate{path: dir, size: size, modTime: info.ModTime()})
	}
	return candidates, total, nil
}

func tryRemoveBundle(dir string) (bool, error) {
	path := lockPath(dir)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return false, nil
	}
	defer func() { _ = file.Close() }()
	locked, err := lockfile.TryLock(file)
	if err != nil || !locked {
		return false, nil
	}
	defer func() { _ = lockfile.Unlock(file) }()
	if err := os.RemoveAll(dir); err != nil {
		return false, fmt.Errorf("remove cached bundle %s: %w", dir, err)
	}
	_ = os.Remove(path)
	return true, nil
}

func dirSize(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		if info, infoErr := entry.Info(); infoErr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}
