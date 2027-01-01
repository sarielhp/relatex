package pageverify

import (
	"strings"
	"testing"
)

// MuPDF 1.23 (Ubuntu 24.04) writes no page numbers in its trace.
func TestATraceWithoutPageNumbersIsNumbered(t *testing.T) {
	line := `<stroke_path linewidth="0.4" transform="1 0 0 1 0 0">` + "\n<moveto x=\"10\" y=\"20\"/>\n<lineto x=\"60\" y=\"20\"/>\n</stroke_path>\n"
	trace := "<document>\n<page mediabox=\"0 0 9 9\">\n" + line + "</page>\n<page mediabox=\"0 0 9 9\">\n" + line + "</page>\n</document>\n"
	rules, err := ReadRules(strings.NewReader(string(NumberPages([]byte(trace)))))
	if err != nil || len(rules) != 2 || rules[0].Page != 1 || rules[1].Page != 2 {
		t.Errorf("rules %v, %v", rules, err)
	}
	if numbered := `<page number="3" mediabox="0 0 9 9">`; string(NumberPages([]byte(numbered))) != numbered {
		t.Error("a numbered trace changed")
	}
}
