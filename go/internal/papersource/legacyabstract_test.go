package papersource

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The export never writes the retired source reader's abstract_source (decision 196): the code that builds the record
// (this package and the role reading) names no such field, and the record it writes is checked with
// frontpage.ValidateNew, which refuses one. Only frontpage names it, to ignore it in a stored product.
func TestTheRecordNeverWritesTheLegacyAbstractSource(t *testing.T) {
	for _, pattern := range []string{"*.go", "../frontmatter/*.go"} {
		files, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			text, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(text), `"abstract_source"`) || strings.Contains(string(text), "LegacySourceKey") {
				t.Errorf("%s names the legacy abstract_source", file)
			}
		}
	}
}
