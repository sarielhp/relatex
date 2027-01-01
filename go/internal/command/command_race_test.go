package command

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// raceLogs are the mutool logs the concurrent readers classify: a recovered page with its
// syntax errors, empty, warning-only, mixed and truncated logs, and garbage that is not a log.
var raceLogs = []struct {
	name string
	log  string
	ok   bool
}{
	{"recovered", "syntax error: too many sub-functions in stitching function\n" + recoveredWarning + "\n", true},
	{"duplicate errors", "syntax error: same\n" + recoveredWarning + "\nsyntax error: same\n" + recoveredWarning + "\n", true},
	{"mixed error", "syntax error: bad operator\nerror: cannot draw page\n" + recoveredWarning + "\n", false},
	{"empty", "", false},
	{"warning only", recoveredWarning + "\n", false},
	{"syntax errors without a recovered page", "syntax error: bad operator\n", false},
	{"mixed error", "syntax error: bad operator\nerror: cannot draw page\n" + recoveredWarning + "\n", false},
	{"truncated", "syntax error: too many sub-functions in stitching fun", false},
	{"garbage", "\x00\x01not a mutool log\n", false},
}

// TestRecoveredMalformedLogs pins the classification of the malformed, empty, truncated and mixed
// logs read concurrently elsewhere: only a log whose every error was recovered is accepted.
func TestRecoveredMalformedLogs(t *testing.T) {
	for _, entry := range raceLogs {
		messages, ok := Recovered([]byte(entry.log))
		if ok != entry.ok {
			t.Errorf("%s: Recovered ok = %v, want %v", entry.name, ok, entry.ok)
		}
		if ok && len(messages) == 0 {
			t.Errorf("%s: Recovered returned no messages", entry.name)
		}
	}
	messages, ok := Recovered([]byte("syntax error: same\n" + recoveredWarning + "\nsyntax error: same\n" + recoveredWarning + "\n"))
	if !ok || !slices.Equal(messages, []string{"same"}) {
		t.Fatalf("duplicate errors = %v, %v", messages, ok)
	}
}

// TestConcurrentReadOnlyHelpers calls the pure helpers and Environment from many goroutines over
// read-only inputs: every goroutine must see the same args, variable names and log verdicts.
func TestConcurrentReadOnlyHelpers(t *testing.T) {
	old := Workspace()
	t.Cleanup(func() { SetWorkspace(old) })
	SetWorkspace(t.TempDir())
	t.Setenv("BIBINPUTS", "leaked")
	extra := map[string]string{"EXTRA": "value", "TEXINPUTS": "mine"}
	wantArgs := []string{"draw", "-q", "-N", "-F", "trace", "paper.pdf"}
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 20 {
				values := map[string]string{}
				for _, entry := range Environment(extra) {
					name, value, _ := strings.Cut(entry, "=")
					values[name] = value
				}
				if values["EXTRA"] != "value" || values["TEXINPUTS"] != "mine" {
					t.Errorf("Environment = %v", values)
					return
				}
				if _, leaked := values["BIBINPUTS"]; leaked {
					t.Errorf("BIBINPUTS leaked: %v", values)
					return
				}
				if got := ToolVariable("rsvg-convert"); got != "RELATEX_RSVG_CONVERT" {
					t.Errorf("ToolVariable = %q", got)
					return
				}
				if got := MutoolDrawArgs("-F", "trace", "paper.pdf"); !slices.Equal(got, wantArgs) {
					t.Errorf("MutoolDrawArgs = %v", got)
					return
				}
				if got := MutoolDrawCommand("mutool", "-F", "trace", "paper.pdf"); !slices.Equal(got, append([]string{"mutool"}, wantArgs...)) {
					t.Errorf("MutoolDrawCommand = %v", got)
					return
				}
				for _, entry := range raceLogs {
					if messages, ok := Recovered([]byte(entry.log)); ok != entry.ok || (ok && len(messages) == 0) {
						t.Errorf("%s: Recovered = %v, %v", entry.name, messages, ok)
						return
					}
				}
			}
		})
	}
	wait.Wait()
}

// TestScratchTempDirUniquenessConcurrent creates scratch directories from many goroutines: each
// call under one workspace must return its own existing directory.
func TestScratchTempDirUniquenessConcurrent(t *testing.T) {
	old := Workspace()
	t.Cleanup(func() { SetWorkspace(old) })
	SetWorkspace(t.TempDir())
	const workers = 16
	paths := make([]string, 0, workers*4)
	var mutex sync.Mutex
	var wait sync.WaitGroup
	for range workers {
		wait.Go(func() {
			for range 4 {
				directory := Scratch("race-")
				mutex.Lock()
				paths = append(paths, directory)
				mutex.Unlock()
			}
		})
	}
	wait.Wait()
	seen := map[string]bool{}
	for _, directory := range paths {
		if seen[directory] {
			t.Errorf("Scratch reused %q", directory)
		}
		seen[directory] = true
		if info, err := os.Stat(directory); err != nil || !info.IsDir() {
			t.Errorf("Scratch directory %q: %v", directory, err)
		}
		if !strings.HasPrefix(filepath.Base(directory), "race-") {
			t.Errorf("Scratch directory %q lost its prefix", directory)
		}
	}
}

// A program may be started while the run changes to another root (the question about the machine beside a collection):
// its environment is that of one root.
func TestEnvironmentWhileTheRootChanges(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	old := SetWorkspace(first)
	t.Cleanup(func() { SetWorkspace(old) })
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 200 {
			SetWorkspace(second)
			SetWorkspace(first)
		}
	}()
	for range 50 {
		roots := map[string]bool{}
		for _, entry := range Environment(nil) {
			for _, root := range []string{first, second} {
				if strings.Contains(entry, "="+root+string(filepath.Separator)) {
					roots[root] = true
				}
			}
		}
		if len(roots) != 1 {
			t.Fatalf("an environment of %d roots", len(roots))
		}
	}
	<-done
}
