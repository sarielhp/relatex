package pageverify

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The facts of the formulas of two public arXiv papers (2026-12-25) with their findings, which were those of
// the Ruby prototype at its last version (tag ruby-page-tester-formulas-final): what the print holds, what the
// page shows. A rule that changes them says so here.
func TestTheFindingsOnTheReferenceFormulas(t *testing.T) {
	files, err := filepath.Glob("testdata/*.json.gz")
	if err != nil || len(files) != 2 {
		t.Fatalf("reference facts %v %v", files, err)
	}
	for _, path := range files {
		var facts struct {
			Print    map[int]*PrintedFormula
			Page     []DrawnFormula
			Numbers  map[string]int
			OnPage   map[string]bool
			Findings []Finding
		}
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		plain, err := gzip.NewReader(file)
		if err == nil {
			err = json.NewDecoder(plain).Decode(&facts)
		}
		if err != nil || file.Close() != nil {
			t.Fatal(path, err)
		}
		told := func(found []Finding) []string {
			var lines []string
			for _, one := range found {
				lines = append(lines, fmt.Sprint(one.Formula, " ", one.Kind, ": ", one.Text))
			}
			slices.Sort(lines)
			return lines
		}
		got, want := told(Compare(facts.Print, facts.Page, facts.Numbers, facts.OnPage).Findings), told(facts.Findings)
		if len(want) == 0 || !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", path, got, want)
		}
	}
}
