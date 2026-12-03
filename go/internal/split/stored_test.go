package split

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// TestStoredSplits proves the splits of stored exports faithful and measures their check pages:
// RELATEX_SPLIT_STORED names export directories (warm/product), separated by spaces. Offline only;
// skipped without it.
func TestStoredSplits(t *testing.T) {
	exports := strings.Fields(os.Getenv("RELATEX_SPLIT_STORED"))
	if len(exports) == 0 {
		t.Skip("RELATEX_SPLIT_STORED names no stored exports")
	}
	for _, export := range exports {
		page, files := storedSplit(t, export)
		if files == nil {
			t.Logf("%s: no split (one page)", export)
			continue
		}
		pages, err := CheckPages(page, files)
		if err != nil {
			t.Errorf("%s: %v", export, err)
			continue
		}
		for _, p := range pages {
			t.Logf("%s %s %d bytes %d elements", export, p.Name, len(p.HTML), countElements(p.HTML))
		}
	}
}

func storedSplit(t *testing.T, export string) (string, []File) {
	t.Helper()
	page, err := os.ReadFile(filepath.Join(export, "html", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	listing, err := os.ReadFile(filepath.Join(export, "split", "split.json"))
	if err != nil {
		return string(page), nil
	}
	var list struct {
		Files []struct{ Name, Title, Kind string } `json:"files"`
	}
	if err := json.Unmarshal(listing, &list); err != nil {
		t.Fatal(err)
	}
	files := make([]File, len(list.Files))
	for index, entry := range list.Files {
		data, err := os.ReadFile(filepath.Join(export, "split", entry.Name))
		if err != nil {
			t.Fatal(err)
		}
		files[index] = File{Name: entry.Name, Title: entry.Title, Kind: entry.Kind, HTML: string(data)}
	}
	return string(page), files
}

func countElements(source string) int {
	count := 0
	pagetree.Parse(source).Walk(func(*pagetree.Node) { count++ })
	return count
}
