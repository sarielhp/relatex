package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func writeLogs(t *testing.T, logs map[string]string) *Probe {
	t.Helper()
	directory := t.TempDir()
	output := filepath.Join(directory, "external", "output")
	if err := os.MkdirAll(output, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range logs {
		if err := os.WriteFile(filepath.Join(output, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return &Probe{Directory: directory}
}

// The crash fallback reads the class the collector named after the error and switches it off in the wrapper.
func TestFailingHookClassAndSwitch(t *testing.T) {
	p := writeLogs(t, map[string]string{
		"pass-1.log": "(main.aux)\n! Undefined control sequence.\nl.5 \\section\nrelatex-hook-class: pdfstring\nThe control sequence ...\n",
	})
	class, cause := p.failingHookClass()
	if class != "pdfstring" || cause != "! Undefined control sequence." {
		t.Fatalf("class %q cause %q", class, cause)
	}
	p.hookFallbacks = []HookFallback{{Class: class}}
	if got, want := p.hookOffLine(), "\\expandafter\\def\\csname ltd@hookoff@pdfstring\\endcsname{}\n"; got != want {
		t.Fatalf("switch %q, want %q", got, want)
	}
	if !p.hookSwitchedOff("pdfstring") || p.hookSwitchedOff("@makecaption") {
		t.Fatal("only the class tried is switched off")
	}
}

// The terminal output of the latest pass is read first; the job's own log names the class when no pass log does.
func TestFailingHookClassReadsTheLatestPassThenTheJobLog(t *testing.T) {
	p := writeLogs(t, map[string]string{
		"pass-2.log":  "! Missing number, treated as zero.\nrelatex-hook-class: caption-head\n",
		"pass-10.log": "! Argument of \\ltd@makecaption@hand@ has an extra }.\nrelatex-hook-class: @makecaption\n",
		"main.log":    "! Undefined control sequence.\nrelatex-hook-class: pdfstring\n",
	})
	if class, _ := p.failingHookClass(); class != "@makecaption" {
		t.Fatalf("class %q, want the latest pass's", class)
	}
	p = writeLogs(t, map[string]string{
		"pass-1.log": "! Undefined control sequence.\n",
		"main.log":   "! Undefined control sequence.\nl.3 \\caption\nrelatex-hook-class: @lbibitem\n",
	})
	if class, cause := p.failingHookClass(); class != "@lbibitem" || cause != "! Undefined control sequence." {
		t.Fatalf("class %q cause %q, want the job log's", class, cause)
	}
}

// A collector failure outside every guarded hook names no class: no retry, the build fails as before.
func TestNonHookFailureNamesNoClass(t *testing.T) {
	p := writeLogs(t, map[string]string{"pass-1.log": "! Undefined control sequence.\n", "main.log": "! Emergency stop.\n"})
	if class, cause := p.failingHookClass(); class != "" || cause != "" {
		t.Fatalf("class %q cause %q", class, cause)
	}
	built := []BuildResult{{Compiled: true}, {Compiled: false}}
	if got := p.buildWithHookFallback(built); got[1].Compiled || len(p.hookFallbacks) != 0 {
		t.Fatalf("a non-hook failure was retried: %v %v", got, p.hookFallbacks)
	}
}

// A class already switched off is not retried again (the retry failed in the same class).
func TestClassAlreadyTriedIsNotRetried(t *testing.T) {
	p := writeLogs(t, map[string]string{"pass-1.log": "! Undefined control sequence.\nrelatex-hook-class: pdfstring\n"})
	p.hookFallbacks = []HookFallback{{Class: "pdfstring"}}
	built := []BuildResult{{Compiled: true}, {Compiled: false}}
	if got := p.buildWithHookFallback(built); got[1].Compiled || len(p.hookFallbacks) != 1 {
		t.Fatalf("retried a class already off: %v", p.hookFallbacks)
	}
}

// The fallback needs the ordinary build to have compiled, except in a collector-only probe, which has none.
func TestOrdinaryCompiled(t *testing.T) {
	p := &Probe{}
	if !p.ordinaryCompiled([]BuildResult{{Compiled: true}, {Compiled: false}}) {
		t.Fatal("the ordinary build compiled")
	}
	if p.ordinaryCompiled([]BuildResult{{Compiled: false}, {Compiled: false}}) {
		t.Fatal("the ordinary build failed: no fallback")
	}
	p.options.ExternalOnly = true
	if !p.ordinaryCompiled([]BuildResult{{Compiled: false}}) {
		t.Fatal("a collector-only probe falls back on the breadcrumb alone")
	}
}
