//go:build !windows

package fspath

import (
	"os"
	"path/filepath"
)

// Real is the path with every symbolic link resolved: filepath.EvalSymlinks.
func Real(path string) (string, error) { return filepath.EvalSymlinks(path) }

// RealAbs resolves path to an absolute path with every symbolic link resolved, including
// symlinks in the working directory, without lexically collapsing ".." before symlinks.
func RealAbs(path string) (string, error) {
	if !filepath.IsAbs(path) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		realWD, err := Real(wd)
		if err != nil {
			return "", err
		}
		path = realWD + string(filepath.Separator) + path
	}
	return Real(path)
}
