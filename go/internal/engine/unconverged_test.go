package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A rerun request the pass before made too, on cross-reference files that stopped changing, is no
// unfinished build (breqn keeps "Label(s) may have changed" on a stable aux file; the plain build
// never settles either). A request that is new, or differs, still needs a pass.
func TestRepeatedRerunRequestOnStableFilesSettles(t *testing.T) {
	log := "text\nLaTeX Warning: Label(s) may have changed. Rerun to get cross-references right.\n"
	asked := rerunLines(log)
	if len(asked) != 1 || !settledRequest(asked, asked) {
		t.Errorf("a repeated request must settle: %q", asked)
	}
	if settledRequest(asked, nil) || settledRequest(asked, []string{"Rerun to get outlines right"}) {
		t.Error("a new or different request must not settle")
	}
	if !settledRequest(rerunLines("all fine\n"), asked) {
		t.Error("no request settles")
	}
	if persistentRerun([]Stage{{}}) || !persistentRerun([]Stage{{}, {PersistentRerun: true}}) {
		t.Error("persistent_rerun is read from the last stage only")
	}
}

// A build that still asks for a rerun did not converge; the failure names what it left undefined.
// (Undefined references alone, on stable aux files, are a draft that converged: the probe passes it.)
func TestUnconvergedBuildsNameTheUndefinedReferences(t *testing.T) {
	directory := t.TempDir()
	output := filepath.Join(directory, "control", "output")
	if err := os.MkdirAll(output, 0o755); err != nil {
		t.Fatal(err)
	}
	var log strings.Builder
	log.WriteString("LaTeX Warning: Reference `sec:gone' on page 1 undefined on input line 7.\n")
	log.WriteString("Package natbib Warning: Citation `knuth84' on page 1 undefined on input line 9.\n")
	log.WriteString("LaTeX Warning: Reference `sec:gone' on page 2 undefined on input line 12.\n")
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		log.WriteString("LaTeX Warning: Citation `" + name + "' on page 3 undefined on input line 20.\n")
	}
	log.WriteString("LaTeX Warning: There were undefined references.\n")
	log.WriteString("LaTeX Warning: Label(s) may have changed. Rerun to get cross-references right.\n")
	if err := os.WriteFile(filepath.Join(output, "pass-3.log"), []byte(log.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	built := BuildResult{Compiled: true, Passes: 3, UnresolvedReferencesOrRerun: true, Errors: []string{}}
	got := engineFailure(directory, map[string]BuildResult{"control": built, "external": built})
	want := "The builds did not converge: LaTeX still asked for another run after 3 LaTeX passes; undefined: " +
		"reference sec:gone, citation knuth84, citation a, citation b, citation c and 2 more"
	if got != want {
		t.Errorf("got %q", got)
	}
	if err := os.WriteFile(filepath.Join(output, "pass-3.log"), []byte("Rerun to get cross-references right.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got = engineFailure(directory, map[string]BuildResult{"control": built, "external": built})
	if got != "The builds did not converge: LaTeX still asked for another run after 3 LaTeX passes (see pass-3.log)" {
		t.Errorf("got %q", got)
	}
}
