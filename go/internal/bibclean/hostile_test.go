package bibclean

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// cleanOne cleans a file with one entry and gives what is written and why it was not converted.
func cleanOne(t *testing.T, data string) (string, []Reason) {
	t.Helper()
	out, report, err := CleanInputs([]Input{{Name: "one.bib", Data: data}}, Options{All: true})
	if err != nil || len(report.Entries) != 1 {
		t.Fatalf("%q: %v, %d entries", data, err, len(report.Entries))
	}
	return out, report.Entries[0].Reasons
}

// Macros that each name the next one twice would double the text with every step.
func TestDoublingMacrosAreBounded(t *testing.T) {
	var data strings.Builder
	for step := range 24 {
		fmt.Fprintf(&data, "@preamble{\"\\def\\q%c{\\q%c\\q%c}\"}\n", 'a'+step, 'b'+step, 'b'+step)
	}
	data.WriteString("@preamble{\"\\def\\qy{x}\"}\n@misc{k, title = {\\qa}}\n")
	start := time.Now()
	_, reasons := cleanOne(t, data.String())
	if len(reasons) == 0 || reasons[0].Kind != "non_plain_macro" {
		t.Errorf("reasons %v", reasons)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("it took %v", took)
	}
}

// A } that closes nothing is an error of TeX, which goes on without it: kept, it would end the field and spoil the whole file.
func TestAStrayBraceIsReportedAndLeftOut(t *testing.T) {
	for _, field := range []string{"title", "url"} {
		out, reasons := cleanOne(t, "@misc{k, "+field+" = \"a } b\"}")
		if strings.Count(out, "{") != strings.Count(out, "}") || len(reasons) != 1 || reasons[0].Kind != "unbalanced_braces" {
			t.Errorf("%s: %q %v", field, out, reasons)
		}
	}
}

// BibTeX takes nothing for an unknown name inside @string; its name is no text.
func TestAnUnknownNameInAStringIsNothing(t *testing.T) {
	if out, _ := cleanOne(t, "@string{a = b # \"x\"}\n@misc{k, title = a}"); !strings.Contains(out, "title = {x}") {
		t.Errorf("%q", out)
	}
}
