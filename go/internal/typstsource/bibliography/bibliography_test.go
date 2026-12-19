package bibliography

import (
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/bibstyle"
)

func TestNormalizedTextAndRuns(t *testing.T) {
	segments := []segment{{text: "[A]  \u201cOﬃce\u00A0"}, {text: "work", italic: true}, {text: " "}, {text: "plan", italic: true},
		{text: "\uE000x\uE000 it\uE001s "}, {text: foldMath("𝑘 − 1"), math: true}}
	runes := normalize(segments)
	if got := plainText(runes); got != "[A] “Office work plan”x” it’s -1k" {
		t.Errorf("text %q", got)
	}
	if got := runs(runes, italic); len(got) != 1 || got[0] != "work plan" {
		t.Errorf("italic runs %q", got)
	}
}

func TestPrintedEntrySegmentsAndPlaceholders(t *testing.T) {
	entry := printedEntry{Key: "k", Cells: [][][3]any{{{"[K]", false, false}},
		{{"A " + placeholder(1) + " and \uE002x\u2212y\uE003 " + placeholder(0), true, false}}}}
	if got := entry.placeholders(); len(got) != 2 || got[0] != 1 || got[1] != 0 {
		t.Errorf("placeholders %v", got)
	}
	segments := entry.segments()
	if !segments[len(segments)-2].math || segments[len(segments)-2].text != "-xy" {
		t.Errorf("segments %+v", segments)
	}
}

// A file in the sources is recorded by its path there, not by the run's work directory; a library
// style by its resource path.
func TestRecordedPathsNameTheSources(t *testing.T) {
	sources := t.TempDir()
	b := &Bibliography{Sources: sources, Databases: []string{filepath.Join(sources, "sub", "refs.bib")},
		Style: &bibstyle.Style{Name: "house", Path: "/elsewhere/house.typ", Origin: bibstyle.OriginLibrary}}
	if path := b.databaseRecords()[0].Path; path != "sub/refs.bib" {
		t.Errorf("database recorded as %v", path)
	}
	if path := b.styleRecord().Path; path != bibstyle.Library+"/house.typ" {
		t.Errorf("style recorded as %v", path)
	}
	if path := b.recorded("/outside/refs.bib"); path != "/outside/refs.bib" {
		t.Errorf("outside file recorded as %v", path)
	}
}
