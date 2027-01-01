package pagetext

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The facts of three public arXiv papers (2026-12-25) with the findings of the Ruby prototype on them, at its
// last version (tag ruby-page-tester-words-final): what the print holds, what the page shows.
func TestTheFindingsOnTheReferenceFacts(t *testing.T) {
	files, err := filepath.Glob("testdata/*.json.gz")
	if err != nil || len(files) != 3 {
		t.Fatalf("reference facts %v %v", files, err)
	}
	for _, file := range files {
		var facts struct {
			Print struct {
				Words    []PrintedWord
				Pictures Drawings
				Slanted  []SlantedLine
				Links    []PrintedLink
			}
			Page     Page
			Findings []struct{ Kind, Text string }
		}
		readGzipped(t, file, &facts)
		var want, got []string
		for _, one := range facts.Findings {
			want = append(want, one.Kind+": "+one.Text)
		}
		for _, one := range Compare(Print{Words: facts.Print.Words, Drawings: facts.Print.Pictures, Slanted: facts.Print.Slanted, Links: facts.Print.Links}, facts.Page) {
			got = append(got, one.Kind+": "+one.Text)
		}
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", file, got, want)
		}
	}
}

func readGzipped(t *testing.T, path string, into any) {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	plain, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(plain).Decode(into); err != nil {
		t.Fatal(path, err)
	}
}
