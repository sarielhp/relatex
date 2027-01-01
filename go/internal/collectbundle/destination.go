package collectbundle

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
)

// bundleEntries are the names a collector bundle has at its top.
var bundleEntries = []string{ManifestFile, "archive", "probe"}

// CheckDestination refuses a directory or an archive file the user names for a bundle when it is anything but
// an earlier bundle: sealing replaces the whole directory, packing the file. A new or an empty one is fine.
func CheckDestination(path string, archive bool) error {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("the bundle cannot be written to %s: %w", path, err)
	}
	if archive {
		return checkArchiveDestination(path, info)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return fmt.Errorf("the bundle cannot be written to %s: %w", path, err)
	}
	if len(entries) == 0 {
		return nil
	}
	for _, entry := range entries {
		if !slices.Contains(bundleEntries, entry.Name()) {
			return fmt.Errorf("%s holds %s, which is not a collector bundle's; name a new directory", path, entry.Name())
		}
	}
	if _, err := Open(path); err != nil {
		return fmt.Errorf("%s is not empty and no collector bundle; name a new directory: %w", path, err)
	}
	return nil
}

func checkArchiveDestination(path string, info fs.FileInfo) error {
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s exists and is not a file; name a new one", path)
	}
	_, cleanup, err := OpenAny(path, "")
	cleanup()
	if err != nil {
		return fmt.Errorf("%s exists and is no collector bundle; name a new file: %w", path, err)
	}
	return nil
}
