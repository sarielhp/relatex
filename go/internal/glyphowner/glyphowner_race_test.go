package glyphowner

import (
	"compress/gzip"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// raceOwners is two pages with a shared owner list, an unknown glyph and a valid picture.
func raceOwners() *Owners {
	return &Owners{
		SchemaVersion: Version,
		Leaves:        []string{"n-a", "n-b"},
		Pages: []Page{
			{Number: 1, X: []float64{10, 20, 30}, Y: []float64{5, 5, 5}, Text: []string{"a", "b", "c"},
				Leaf: []int{1, 0, 2}, Unknown: []int{2}},
			{Number: 2, X: []float64{1}, Y: []float64{1}, Text: []string{"z"}, Leaf: []int{0}},
		},
		Pictures: []Picture{{Node: "n-fig", Page: 2, Box: [4]float64{1, 2, 3, 4}}},
	}
}

// TestConcurrentOwnerAndOwnersFile reads one Owners while every worker writes and reads its own
// file, so sharing the model and the gzip round trip are both exercised.
func TestConcurrentOwnerAndOwnersFile(t *testing.T) {
	owners := raceOwners()
	if err := owners.Validate(); err != nil {
		t.Fatal(err)
	}
	page := owners.Pages[0]
	directories := make([]string, 8)
	for index := range directories {
		directories[index] = t.TempDir()
	}
	var wait sync.WaitGroup
	for worker := range 8 {
		wait.Go(func() {
			for range 10 {
				if got := owners.Owner(page, 0); got != "n-a" {
					t.Errorf("owner 0 = %q", got)
					return
				}
				if owners.Owner(page, 1) != "" || owners.Owner(page, 9) != "" || owners.Owner(page, -1) != "" {
					t.Error("an unowned or out-of-range glyph has an owner")
					return
				}
				if err := owners.Validate(); err != nil {
					t.Errorf("Validate: %v", err)
					return
				}
				if err := Write(filepath.Join(directories[worker], File), owners); err != nil {
					t.Errorf("Write: %v", err)
					return
				}
				read, err := Read(directories[worker])
				if err != nil {
					t.Errorf("Read: %v", err)
					return
				}
				if read.Owner(read.Pages[0], 2) != "n-b" || read.Owner(read.Pages[1], 0) != "" || len(read.Pictures) != 1 {
					t.Errorf("round trip lost owners: %+v", read)
					return
				}
			}
		})
	}
	wait.Wait()
}

// TestOwnersMalformedInputs: Validate names each broken column or box, and Read reports a missing,
// corrupt or wrongly encoded file instead of returning a half model.
func TestOwnersMalformedInputs(t *testing.T) {
	broken := []struct {
		name   string
		owners *Owners
	}{
		{"schema", &Owners{SchemaVersion: "other"}},
		{"columns", &Owners{SchemaVersion: Version, Pages: []Page{{Number: 1, X: []float64{1},
			Y: []float64{1, 2}, Text: []string{"a"}, Leaf: []int{0}}}}},
		{"unknown", &Owners{SchemaVersion: Version, Pages: []Page{{Number: 1, X: []float64{1},
			Y: []float64{1}, Text: []string{"a"}, Leaf: []int{0}, Unknown: []int{1}}}}},
		{"picture node", &Owners{SchemaVersion: Version, Pictures: []Picture{{Page: 1}}}},
		{"picture box", &Owners{SchemaVersion: Version, Pictures: []Picture{{Node: "n", Box: [4]float64{3, 2, 1, 4}}}}},
	}
	for _, test := range broken {
		if err := test.owners.Validate(); err == nil {
			t.Errorf("%s: Validate accepted a broken model", test.name)
		}
	}
	if err := (&Owners{SchemaVersion: Version}).Validate(); err != nil {
		t.Errorf("an empty model: %v", err)
	}
	owners := &Owners{Leaves: []string{"only"}}
	page := Page{Leaf: []int{-1, 0, 1, 2}}
	for index, want := range []string{"", "", "only", ""} {
		if got := owners.Owner(page, index); got != want {
			t.Errorf("Owner(%d) = %q, want %q", index, got, want)
		}
	}
	if _, err := Read(t.TempDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing file: %v", err)
	}
	corrupt := t.TempDir()
	if err := os.WriteFile(filepath.Join(corrupt, File), []byte("not gzip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(corrupt); err == nil {
		t.Error("Read accepted a file that is not gzip")
	}
	notJSON := t.TempDir()
	writeGzip(t, filepath.Join(notJSON, File), "{")
	if _, err := Read(notJSON); err == nil {
		t.Error("Read accepted gzipped text that is not JSON")
	}
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Write(filepath.Join(blocker, File), owners); err == nil {
		t.Error("Write created a file below a regular file")
	}
}

func writeGzip(t *testing.T, path, text string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := gzip.NewWriter(file)
	if _, err := writer.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
