package a11ylint

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/fspath"
)

// Destination is the real place of a directory a review is written to, which may not exist yet. A review replaces
// what an earlier one left there, so the callers compare this place with the paper's, and a destination that
// is itself a symbolic link is refused.
func Destination(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if info, err := os.Lstat(absolute); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return "", fmt.Errorf("%s is a symbolic link; name the directory itself", path)
	}
	return Resolved(absolute), nil
}

// Resolved is an absolute path with the symbolic links of the part that exists followed.
func Resolved(absolute string) string {
	if actual, err := fspath.Real(absolute); err == nil {
		return actual
	}
	parent := filepath.Dir(absolute)
	if parent == absolute {
		return absolute
	}
	return filepath.Join(Resolved(parent), filepath.Base(absolute))
}
