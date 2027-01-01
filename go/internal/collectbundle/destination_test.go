package collectbundle

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOnlyANewDirectoryOrAnEarlierBundleTakesABundle(t *testing.T) {
	for name, row := range map[string]struct {
		files   []string
		refused bool
	}{
		"missing":             {nil, false},
		"a paper":             {[]string{"paper.zip", "notes.txt"}, true},
		"a bundle and a file": {[]string{ManifestFile, "archive/x", "notes.txt"}, true},
		"no manifest":         {[]string{"archive/x"}, true},
		"another's manifest":  {[]string{ManifestFile, "archive/x"}, true},
	} {
		directory := filepath.Join(t.TempDir(), "bundle")
		for _, file := range row.files {
			path := filepath.Join(directory, file)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := CheckDestination(directory, false); (err != nil) != row.refused {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := CheckDestination(t.TempDir(), false); err != nil {
		t.Errorf("an empty directory: %v", err)
	}
	mine := filepath.Join(t.TempDir(), "paper.tar.gz")
	if err := CheckDestination(mine, true); err != nil {
		t.Errorf("a new archive: %v", err)
	}
	if err := os.WriteFile(mine, []byte("my sources"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckDestination(mine, true); err == nil {
		t.Error("an archive of the author's would be replaced")
	}
}
