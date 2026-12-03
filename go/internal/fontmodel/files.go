package fontmodel

import (
	"os"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/command"
)

// FontsDirectory is the folder beside the page that holds the linked font files.
const FontsDirectory = "fonts"

// LinkedFont is one linked font file entry in document.json's fonts.items.
type LinkedFont struct {
	Name   string
	Source string
	SHA256 string
}

// WriteLinkedFiles writes each unique linked font file into directory/fonts/<name>,
// verifying its digest against the recorded SHA-256.
func WriteLinkedFiles(files []LinkedFont, directory string) error {
	written := map[string]bool{}
	for _, file := range files {
		if written[file.Name] {
			continue
		}
		written[file.Name] = true
		if err := copyFontFile(file, filepath.Join(directory, FontsDirectory)); err != nil {
			return err
		}
	}
	return nil
}

func readSourcePath(source string, fromSlash func(string) string) string {
	return fromSlash(source)
}

func copyFontFile(file LinkedFont, directory string) error {
	source := readSourcePath(file.Source, filepath.FromSlash)
	data, err := os.ReadFile(source)
	if err != nil || command.FileDigest(source) != file.SHA256 {
		return fontError("Linked font changed: " + filepath.Base(source))
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(directory, file.Name), data, 0o644)
}
