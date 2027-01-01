package evidence

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// With biblatex's reference sections a key leads to the first entry of its own section, whatever was printed; a document whose lists are
// all of one section is read as before.
func TestAKeyOfSeveralReferenceSections(t *testing.T) {
	c := &citationEvidence{bySection: true, calls: omap.New[int64, CitationEvent](), sameKey: map[string][]bibTarget{
		"c": {{entry: 1, bibliography: 1, section: 2}, {entry: 2, bibliography: 2, section: 3}, {entry: 3, bibliography: 3, section: 3}},
	}, byKey: map[string]bibTarget{"c": {entry: 3, bibliography: 3, section: 3}}, links: omap.New[int64, CitationEvent]()}
	for id, section := range []int64{0, 2, 3, 4} {
		c.calls.Set(int64(id), CitationEvent{Section: section})
	}
	for citation, want := range []int64{0, 1, 2, 0} { // 0: refused
		if got, err := c.targetOf(int64(citation), "c"); got.entry != want || (err != nil) != (want == 0) {
			t.Errorf("citation %d: entry %d, %v; want %d", citation, got.entry, err, want)
		}
	}
	for citation, want := range []bool{false, false, false, true} { // section 4 has no list with the key
		if got := c.nowhere(int64(citation), "c"); got != want {
			t.Errorf("citation %d leads nowhere: %v, want %v", citation, got, want)
		}
	}
	c.bySection = false
	if section := c.callSection(1); section != 0 {
		t.Errorf("section %d where the sections do not matter", section)
	}
}

func TestWhenTheReferenceSectionsMatter(t *testing.T) {
	type entry struct {
		key           string
		list, section int64
	}
	for name, test := range map[string]struct {
		entries []entry
		want    bool
	}{
		"one list":                   {[]entry{{"a", 1, 1}, {"b", 1, 1}}, false},
		"two lists of other works":   {[]entry{{"a", 1, 1}, {"b", 2, 1}}, false},
		"the books, then all works":  {[]entry{{"a", 1, 1}, {"a", 2, 1}, {"b", 2, 1}}, true},
		"the lists of two chapters":  {[]entry{{"a", 1, 2}, {"b", 2, 3}}, true},
		"two lists without biblatex": {[]entry{{"a", 1, 0}, {"a", 2, 0}}, false},
	} {
		entries, frames := omap.New[int64, CitationEvent](), omap.New[int64, CitationEvent]()
		for index, row := range test.entries {
			entries.Set(int64(index+1), CitationEvent{Key: row.key, Bibliography: row.list})
			frames.Set(row.list, CitationEvent{Section: row.section})
		}
		if got := sectionsMatter(entries, frames); got != test.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// A key that stands in two bibliographies leads to its last entry only where the number of that one was printed, and no other has it.
func TestAKeyOfSeveralBibliographies(t *testing.T) {
	entry := func(id, bibliography int64, counter string) bibTarget {
		return bibTarget{entry: id, bibliography: bibliography, number: counter, counter: counter}
	}
	c := &citationEvidence{sameKey: map[string][]bibTarget{
		"c":    {entry(1, 1, "2"), entry(2, 2, "1")},
		"d":    {entry(7, 1, "1"), entry(8, 2, "3")},
		"same": {entry(3, 1, "4"), entry(4, 2, "4")},
		"one":  {entry(5, 1, "5"), entry(6, 1, "6")},
	}, byKey: map[string]bibTarget{}, links: omap.New[int64, CitationEvent]()}
	for key, entries := range c.sameKey {
		c.byKey[key] = entries[len(entries)-1]
	}
	c.links.Set(1, CitationEvent{Citation: 1, Key: "c", Number: "2"})
	c.links.Set(3, CitationEvent{Citation: 1, Key: "d", Number: "3"})
	c.links.Set(2, CitationEvent{Citation: 1, Key: "same", Number: "4"})
	for _, test := range []struct {
		citation int64
		key      string
		want     int64 // 0: refused
	}{{1, "c", 0}, {2, "c", 0}, {1, "d", 8}, {1, "same", 0}, {1, "one", 6}, {1, "none", 0}} {
		got, err := c.targetOf(test.citation, test.key)
		if got.entry != test.want || (err != nil) != (test.want == 0) {
			t.Errorf("citation %d of %q: entry %d, %v; want %d", test.citation, test.key, got.entry, err, test.want)
		}
	}
}
