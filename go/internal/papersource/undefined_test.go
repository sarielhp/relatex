package papersource

import (
	"os"
	"path/filepath"
	"testing"
)

// controlLog: a probe whose ordinary (control) build ran 2 passes and left log as its last pass's log.
func controlLog(t *testing.T, log string) *Source {
	t.Helper()
	directory := t.TempDir()
	name := "control/output/pass-2.log"
	if err := os.MkdirAll(filepath.Join(directory, "control/output"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, name), []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	return &Source{
		directory: directory,
		manifest:  map[string]string{name: digest([]byte(log))},
		report:    ProbeReport{Results: map[string]StrategyResult{"control": {Passes: 2, HasPasses: true}}},
	}
}

const shippedBibliographyLog = "LaTeX Warning: Citation `liu2016delving' on page 19 undefined on input line 599.\n" +
	"LaTeX Warning: Citation `isola2017image' on page 19 undefined on input line 599.\n" +
	"LaTeX Warning: There were undefined references.\n"

// A shipped .bbl that lacks two cited keys (papers6/0912): the ordinary build prints them «?», so the
// collector's build leaving the same citations undefined on the same page is what TeX printed (decision 196).
func TestUndefinedCitationsTheOrdinaryBuildPrintsAreAccepted(t *testing.T) {
	s := controlLog(t, shippedBibliographyLog)
	// TeX wraps its log at 79 columns: the same warning broken elsewhere is the same use.
	wrapped := "LaTeX Warning: Citation `liu2016delving' on page 19 undefined on input li\nne 599.\n" +
		"LaTeX Warning: Citation `isola2017image' on page 19 undefined on input line 599.\n"
	if got, err := s.undefinedAsPrinted(wrapped); err != nil || !got {
		t.Error("the ordinary build's undefined citations refused")
	}
}

// Undefined uses the ordinary build does not have (another key, another page, one more), or no ordinary
// build at all, still refuse.
func TestUndefinedCitationsTheOrdinaryBuildLacksAreRefused(t *testing.T) {
	s := controlLog(t, shippedBibliographyLog)
	for _, log := range []string{
		"LaTeX Warning: Citation `liu2016delving' on page 19 undefined on input line 599.\n",
		shippedBibliographyLog + "LaTeX Warning: Reference `sec:x' on page 3 undefined on input line 10.\n",
		"LaTeX Warning: Citation `liu2016delving' on page 20 undefined on input line 599.\n" +
			"LaTeX Warning: Citation `isola2017image' on page 19 undefined on input line 599.\n",
		"",
	} {
		if got, err := s.undefinedAsPrinted(log); err != nil || got {
			t.Errorf("accepted: %q", log)
		}
	}
	s.report = ProbeReport{Results: map[string]StrategyResult{}}
	if got, err := s.undefinedAsPrinted(shippedBibliographyLog); err != nil || got {
		t.Error("accepted without an ordinary build")
	}
}
