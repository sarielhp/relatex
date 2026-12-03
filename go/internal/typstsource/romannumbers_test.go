package typstsource

import (
	"strings"
	"testing"
)

func TestSeriesContinuesAmbiguousOrdinals(t *testing.T) {
	section := "2"
	for _, pair := range [][2]string{{"IV", "V"}, {"H", "I"}, {"iv", "v"}, {"2.ix", "2.x"}} {
		s := newSeries("%s")
		s.setSection(&section)
		s.next(pair[0])
		if d := s.next(pair[1]); d != (seriesDirective{}) {
			t.Errorf("%s after %s required a directive: mode %v, update %v, override %v", pair[1], pair[0], d.mode, d.update, d.override)
		}
	}
}

// Roman section V and its subsections are numerals, not the letter V (papers2/0280: E.1 for V.1).
func TestRomanFiveSubsectionStaysRoman(t *testing.T) {
	printed := func(text string) *string { return &text }
	plan := planHeadings([]headingEntry{
		{level: 1, printed: printed("IV")},
		{level: 1, printed: printed("V")},
		{level: 2, printed: printed("V.1")},
	})
	if plan[2].numbering != "" || plan[2].update != nil {
		t.Errorf("V.1 directive = %+v, want none (the roman segment goes on)", plan[2])
	}
}

func TestEquationSeriesAfterRomanFiveIsRoman(t *testing.T) {
	section := "V"
	s := newSeries("(%s)")
	s.setSection(&section)
	s.romanSection = true
	s.next("(V.3)")
	if got := s.mode.pattern; got != "I|1" {
		t.Errorf("pattern = %q, want I|1", got)
	}
}

func TestReferenceToRomanFiveIsRoman(t *testing.T) {
	section := "V"
	five := component{value: intValue(5), kind: roman}
	e := &exporter{topSection: &five, currentSection: &section}
	if got := e.romanLetter(component{value: intValue(22), kind: upper}, "V"); got.kind != roman {
		t.Errorf("kind = %v, want roman", got.kind)
	}
}

// A section at heading level 2 (llncs) with a subsection reference prints its own numeral only
// (papers2/0273: 0.2 for 2).
func TestHeadingReferenceUsesTheLevelsOwnCounterParts(t *testing.T) {
	dot := "."
	e := &exporter{headingFormats: map[headingKey]headingFormat{
		{level: 2, segment: "arabic"}: {parts: []formatPart{{kind: arabic}}},
		{level: 3, segment: "arabic"}: {parts: []formatPart{{kind: arabic, separator: &dot}, {kind: arabic}}},
	}}
	got := e.headingReferences()
	for _, want := range []string{
		`n.len() == 2 and segment == "arabic" { numbering("1", n.at(1)) }`,
		`n.len() == 3 and segment == "arabic" { numbering("1", n.at(1)) + "." + numbering("1", n.at(2)) }`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}

// REVTeX's "II 1" below a numbered top level starts at the top-level counter (papers2/0355).
func TestShortNumberBelowATopLevelStartsAtTheTop(t *testing.T) {
	space := " "
	e := &exporter{headingFormats: map[headingKey]headingFormat{
		{level: 3, segment: "roman"}: {rooted: true, parts: []formatPart{{kind: roman, separator: &space}, {kind: arabic}}},
	}}
	want := `numbering("I", n.at(0)) + " " + numbering("1", n.at(2))`
	if got := e.headingReferences(); !strings.Contains(got, want) {
		t.Errorf("missing %q in %s", want, got)
	}
}
