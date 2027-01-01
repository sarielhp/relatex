package pipeline

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
)

func TestOnlyTheOwnOldProductIsRetired(t *testing.T) {
	directory := t.TempDir()
	file, record := filepath.Join(directory, "main.synctex.gz"), filepath.Join(directory, "record")
	put := func(text string) string {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return command.FileDigest(file)
	}
	digest := put("old")
	there := func() bool { _, err := os.Stat(file); return err == nil }
	owned := productOwnership{"main.synctex.gz": digest}
	if owned.retire(file, map[string]any{"main.synctex.gz": digest}, record); !there() {
		t.Error("a product of this build went")
	}
	put("another program's")
	if owned.retire(file, nil, record); !there() {
		t.Error("another program's file went")
	}
	put("old")
	if productOwnership(nil).retire(file, nil, record); !there() {
		t.Error("a file without a record went")
	}
	link := filepath.Join(t.TempDir(), "main.synctex.gz")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	linked := productOwnership{"main.synctex.gz": digest}
	linked.retire(link, nil, record)
	if _, err := os.Lstat(link); err != nil || there() {
		t.Errorf("the author's link went (%v), or the file it leads to stayed (%v)", err, there())
	}
	put("old")
	job := filepath.Join(directory, "main")
	if owned.retireSynctex(job, "same", map[string]any{"main.pdf": "same"}, record); !there() {
		t.Error("the file of the very same PDF went")
	}
	owned.retireSynctex(job, "old", map[string]any{"main.pdf": "new"}, record)
	if kept, _ := readJSONMap(record); there() || kept["main.synctex.gz"] != nil {
		t.Errorf("the old product stays: %v", kept)
	}
}
