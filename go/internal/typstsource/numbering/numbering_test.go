package numbering

import (
	"strings"
	"testing"
)

// A book's appendix chapter set as a paragraph ("Appendix A") above an unnumbered title
// leaves its first section, A.1, to start the lettered segment (books/0006, 0007): Typst then
// prints A.1, not 1.1.
func TestAppendixSectionStartsTheLetteredSegment(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := PlanHeadings([]HeadingEntry{
		{Level: 1, Printed: printed("1")},
		{Level: 2, Printed: printed("1.1")},
		{Level: 1},
		{Level: 2, Printed: printed("A.1")},
		{Level: 2, Printed: printed("A.2")},
	})
	appendix := plan[3]
	if !appendix.HasSegment || appendix.Numbering != `"A.1"` {
		t.Errorf("A.1 directive = %+v, want the segment's numbering \"A.1\"", appendix)
	}
	if plan[4].Numbering != "" || plan[4].Update != nil {
		t.Errorf("A.2 directive = %+v, want none", plan[4])
	}
	// REVTeX's subsection prints only its own letter (II, then A): no new segment.
	revtex := PlanHeadings([]HeadingEntry{{Level: 1, Printed: printed("II")}, {Level: 2, Printed: printed("A")}})
	if revtex[1].Numbering != "" {
		t.Errorf("REVTeX subsection directive = %+v, want no numbering", revtex[1])
	}
}

// A run-in heading steps no counter (imsart's sections, papers5/1213): its directive sets
// the counter to its printed number, and a following element heading counts on from there.
func TestRuninHeadingsSetTheCounter(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := PlanHeadings([]HeadingEntry{
		{Level: 1, Printed: printed("1"), Runin: true},
		{Level: 2, Printed: printed("1.1")},
		{Level: 1, Printed: printed("2"), Runin: true},
		{Level: 2, Printed: printed("2.1"), Runin: true},
	})
	want := []string{"1", "", "2", "2.1"}
	for index, directive := range plan {
		got := ""
		for _, value := range directive.Update {
			if got != "" {
				got += "."
			}
			got += value.String()
		}
		if got != want[index] {
			t.Errorf("plan[%d].update = %q, want %q", index, got, want[index])
		}
	}
}

// A class that sets its sections below a title heading (llncs: level 2) switches to the lettered
// segment at its appendix section, A, and at the subsections of one deeper, C.1 (papers6/0261, 4/1090).
func TestAppendixBelowATitleLevelStartsTheLetteredSegment(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := PlanHeadings([]HeadingEntry{
		{Level: 2, Printed: printed("1")},
		{Level: 3, Printed: printed("1.1")},
		{Level: 2, Printed: printed("A")},
		{Level: 3, Printed: printed("A.1")},
	})
	if !plan[2].HasSegment || plan[2].Segment != "upper" || plan[3].Numbering != "" {
		t.Errorf("appendix A directive = %+v, A.1 = %+v, want the lettered segment from A", plan[2], plan[3])
	}
	deeper := PlanHeadings([]HeadingEntry{
		{Level: 2, Printed: printed("1")},
		{Level: 3, Printed: printed("1.1")},
		{Level: 3, Printed: printed("C.1")},
	})
	if !deeper[2].HasSegment || deeper[2].Segment != "upper" {
		t.Errorf("C.1 directive = %+v, want the lettered segment", deeper[2])
	}
}

// A run-in heading at a level deeper than any heading before it (papers4/0877's level-4
// \paragraph{a.} under a section, with no subsection stepped yet): the plan must pad the
// counter state with zeros instead of slicing past it, and set the counter to the padded
// printed state.
func TestRuninDeepHeadingPadsTheCounterState(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := PlanHeadings([]HeadingEntry{
		{Level: 1, Printed: printed("1")},
		{Level: 2, Printed: printed("1.1")},
		{Level: 4, Printed: printed("a"), Runin: true},
	})
	update := plan[2].Update
	want := []string{"1", "1", "0", "1"}
	if len(update) != len(want) {
		t.Fatalf("update = %v, want %v", update, want)
	}
	for index, value := range update {
		if value.String() != want[index] {
			t.Errorf("update[%d] = %q, want %q", index, value.String(), want[index])
		}
	}
}

// An appendix whose top heading carries no printed number (papers4/1126: "Appendix D:" set
// unnumbered, its subsections "1."/"2.", their subsubsections "a."/"b."): the first heading
// whose own numeral kind leaves its level's recorded format starts the new segment, so
// Typst prints "a." there, not the main matter's "1.".
func TestAppendixShortFormsStartTheirSegment(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := PlanHeadings([]HeadingEntry{
		{Level: 1, Printed: printed("I")},
		{Level: 2, Printed: printed("A")},
		{Level: 3, Printed: printed("1")},
		{Level: 1},
		{Level: 2, Printed: printed("1")},
		{Level: 3, Printed: printed("a")},
		{Level: 3, Printed: printed("b")},
	})
	// The switch lands on the first appendix subsection ("1." against the recorded
	// lettered "A."), and its numbering already covers the "a." subsubsections.
	start := plan[4]
	if !start.HasSegment {
		t.Fatalf("appendix subsection directive = %+v, want a segment switch", start)
	}
	if start.Numbering == "" || !strings.Contains(start.Numbering, `"a"`) || !strings.Contains(start.Numbering, `"1"`) {
		t.Errorf("segment numbering = %q, want it to print 1 subsections and a subsubsections", start.Numbering)
	}
	if plan[5].Numbering != "" || plan[6].Numbering != "" {
		t.Errorf("appendix subsubsection directives = %+v, %+v, want no switch", plan[5], plan[6])
	}
	// The main matter's own "1." subsection starts nothing.
	if plan[2].Numbering != "" {
		t.Errorf("main subsection directive = %+v, want no switch", plan[2])
	}
}

// Figures numbered 1, 2 that become section-relative (A.1) at an appendix keep counting in Typst: the
// switch itself puts the counter right, the headings before it restart nothing (papers5/1246).
func TestSectionRelativeSwitchSetsTheCounter(t *testing.T) {
	section := "A"
	figures := NewSeries("%s")
	figures.Next("1")
	figures.Next("2")
	figures.SetSection(&section)
	directive := figures.Next("A.1")
	if directive.Mode == nil || directive.Mode.Kind != "sectioned" || directive.Update == nil || directive.Update.String() != "0" {
		t.Errorf("switch directive = %+v, want sectioned mode and counter update to 0", directive)
	}
}

// A section printed 0 (\setcounter{section}{-1}) cannot be a negative Typst counter update: the
// heading carries the number itself and the counter is set to it, so the next section is 1.
func TestSectionPrintedZeroIsNotANegativeUpdate(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := PlanHeadings([]HeadingEntry{
		{Level: 1, Printed: printed("0")},
		{Level: 1, Printed: printed("1")},
	})
	if plan[0].Update != nil || len(plan[0].Shifted) != 1 || plan[0].Shifted[0].String() != "0" {
		t.Errorf("section 0 directive = %+v, want shifted [0] and no update", plan[0])
	}
	if plan[1].Update != nil || plan[1].Shifted != nil {
		t.Errorf("section 1 directive = %+v, want none", plan[1])
	}
}

// A custom tag prints exactly as recorded: "(P)" and "(4NLS)" keep their parentheses as an
// override and step no counter, so the next ordinary number counts on (papers5/1346, papers6/0836).
func TestCustomTagPrintsExactlyAndStepsNoCounter(t *testing.T) {
	series := NewSeries("(%s)")
	for _, tag := range []string{"(P)", "(4NLS)"} {
		directive := series.Next(tag)
		if directive.Override == nil || *directive.Override != tag || directive.Mode != nil {
			t.Errorf("%s directive = %+v, want override %q only", tag, directive, tag)
		}
	}
	if got := series.Next("(1)"); got.Override != nil {
		t.Errorf("(1) after custom tags = %+v, want the counter's first number", got)
	}
	// A bare tag (a \tag* symbol) prints bare, likewise as an override.
	bare := series.Next("†")
	if bare.Override == nil || *bare.Override != "†" {
		t.Errorf("bare tag directive = %+v, want override \"†\"", bare)
	}
	if got := series.Next("(2)"); got.Override != nil {
		t.Errorf("(2) = %+v, want a pattern number", got)
	}
}

func TestSeriesContinuesAmbiguousOrdinals(t *testing.T) {
	section := "2"
	for _, pair := range [][2]string{{"IV", "V"}, {"H", "I"}, {"iv", "v"}, {"2.ix", "2.x"}} {
		s := NewSeries("%s")
		s.SetSection(&section)
		s.Next(pair[0])
		if d := s.Next(pair[1]); d != (SeriesDirective{}) {
			t.Errorf("%s after %s required a directive: mode %v, update %v, override %v", pair[1], pair[0], d.Mode, d.Update, d.Override)
		}
	}
}

// Roman section V and its subsections are numerals, not the letter V (papers2/0280: E.1 for V.1).
func TestRomanFiveSubsectionStaysRoman(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := PlanHeadings([]HeadingEntry{
		{Level: 1, Printed: printed("IV")},
		{Level: 1, Printed: printed("V")},
		{Level: 2, Printed: printed("V.1")},
	})
	if plan[2].Numbering != "" || plan[2].Update != nil {
		t.Errorf("V.1 directive = %+v, want none (the roman segment goes on)", plan[2])
	}
}

func TestEquationSeriesAfterRomanFiveIsRoman(t *testing.T) {
	section := "V"
	s := NewSeries("(%s)")
	s.SetSection(&section)
	s.RomanSection = true
	s.Next("(V.3)")
	if got := s.Mode.Pattern; got != "I|1" {
		t.Errorf("pattern = %q, want I|1", got)
	}
}

// A REVTeX paper whose appendix chapters print no number and whose first appendix subsections print "1."
// (papers4/0996): the second pass starts a segment the first pass recorded no format for, so the plan
// must build that segment's format from the heading itself instead of dereferencing the missing one.
func TestSegmentStartedOnlyInTheSecondPassGetsItsOwnFormat(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := PlanHeadings([]HeadingEntry{
		{Level: 1, Printed: printed("I.")},
		{Level: 1, Printed: printed("II.")},
		{Level: 2, Printed: printed("A.")},
		{Level: 2, Printed: printed("B.")},
		{Level: 2, Printed: printed("C.")},
		{Level: 2, Printed: printed("D.")},
		{Level: 2, Printed: printed("E.")},
		{Level: 2, Printed: printed("F.")},
		{Level: 1, Printed: printed("III.")},
		{Level: 2, Printed: printed("A.")},
		{Level: 2, Printed: printed("B.")},
		{Level: 2, Printed: printed("C.")},
		{Level: 2, Printed: printed("D.")},
		{Level: 2, Printed: printed("E.")},
		{Level: 2, Printed: printed("F.")},
		{Level: 2, Printed: printed("G.")},
		{Level: 2, Printed: printed("H.")},
		{Level: 2, Printed: printed("I.")},
		{Level: 2, Printed: printed("J.")},
		{Level: 2, Printed: printed("K.")},
		{Level: 1, Printed: printed("IV.")},
		{Level: 1, Printed: printed("V.")},
		{Level: 1},
		{Level: 2, Printed: printed("1.")},
		{Level: 2, Printed: printed("2.")},
		{Level: 2, Printed: printed("3.")},
		{Level: 1},
		{Level: 1},
	})
	if len(plan) != 28 {
		t.Fatalf("plan has %d directives, want 28", len(plan))
	}
	if got := plan[18]; !got.HasSegment || got.Segment != "upper" || got.Numbering == "" {
		t.Errorf("J. directive = %+v, want a segment of its own with a numbering", got)
	}
}

func TestInvalidRomanNumeralsDoNotPanic(t *testing.T) {
	for _, bad := range []string{"IC", "IL", "VX", "ill", "iiv"} {
		if _, ok := ParseComponent(bad); ok {
			t.Errorf("ParseComponent(%q) = ok, want false", bad)
		}
		series := NewSeries("%s")
		d := series.Next(bad)
		if d.Override == nil || *d.Override != bad {
			t.Errorf("Series.Next(%q) = %+v, want override", bad, d)
		}
	}
}

// "01" is no 1: a counter does not print it.
func TestANumberWithAZeroInFrontIsPrintedAsItIs(t *testing.T) {
	if got, ok := ParseComponent("01"); ok {
		t.Errorf("01 is %v", got)
	}
	if _, ok := ParseComponent("0"); !ok {
		t.Error("0 is no number")
	}
}
