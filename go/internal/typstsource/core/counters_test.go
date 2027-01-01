package core

import "testing"

// A series created before a section takes it when the section starts; one created after starts in it.
func TestSeriesFollowTheSection(t *testing.T) {
	counters := newCounters()
	early := counters.SeriesFor("theorem")
	if counters.SeriesFor("theorem") != early {
		t.Fatal("SeriesFor made a second series for the same kind")
	}
	two := "2"
	counters.EnterSection(&two)
	if counters.Section() != &two || counters.SectionIsRoman() || !counters.SectionPrefixMatches("2") || counters.SectionPrefixMatches("3") {
		t.Fatalf("section %v top %v", counters.Section(), counters.Top())
	}
	if counters.Sectioned() {
		t.Fatal("a counter restarts before any was registered")
	}
	if line := counters.ResetBySection("counter(x)"); line != "#ltd-reset.update(a => a + (counter(x),))" || !counters.Sectioned() {
		t.Fatalf("ResetBySection = %q", line)
	}
	// \counterwithout: the sections restart it no more, and the document still has the list of those they restart.
	if line := counters.KeepOverSections("counter(y)"); line != "" {
		t.Fatalf("a counter no section restarts: %q", line)
	}
	if line := counters.KeepOverSections("counter(x)"); line != "#ltd-reset.update(a => a.filter(c => c != counter(x)))" || !counters.Sectioned() {
		t.Fatalf("KeepOverSections = %q", line)
	}
}

// A lone V after IV is roman; outside any section nothing matches a prefix, and Reset forgets the section.
func TestRomanSectionsAndReset(t *testing.T) {
	counters := newCounters()
	if counters.SectionPrefixMatches("") {
		t.Fatal("a prefix matched outside any section")
	}
	four, five := "IV", "V"
	counters.EnterSection(&four)
	counters.EnterSection(&five)
	if !counters.SectionIsRoman() || !counters.SectionPrefixMatches("V") {
		t.Fatalf("V after IV: top %+v", counters.Top())
	}
	counters.Reset()
	if counters.Section() != nil || counters.Top() != nil || counters.Equations() == nil {
		t.Fatal("Reset kept the section or lost the equation numbering")
	}
}
