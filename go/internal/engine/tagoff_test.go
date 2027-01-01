package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func TestTagOffLine(t *testing.T) {
	if got := tagOffLine(true); got != "\\input{relatex-tagoff.tex}\n" {
		t.Fatalf("tagOffLine(true) = %q", got)
	}
	if got := tagOffLine(false); got != "" {
		t.Fatalf("tagOffLine(false) = %q, want empty", got)
	}
}

func TestWrapperStartsWithTagOff(t *testing.T) {
	for _, strategy := range []string{"control", "external"} {
		on := &Probe{main: "main.tex"}
		off := &Probe{main: "main.tex", options: Options{TagOff: true}}
		if strings.Contains(on.wrapper(strategy), "relatex-tagoff") {
			t.Fatalf("%s: tagging on loads relatex-tagoff", strategy)
		}
		if !strings.HasPrefix(off.wrapper(strategy), tagOffLine(true)) {
			t.Fatalf("%s: tag-off wrapper does not start with the tag-off line: %q", strategy, off.wrapper(strategy))
		}
	}
}

func TestStageTagOff(t *testing.T) {
	root, collector := t.TempDir(), filepath.Join(t.TempDir(), "_relatex_probe")
	check(os.MkdirAll(filepath.Join(root, "tex"), 0o755))
	check(os.WriteFile(filepath.Join(root, "tex", "relatex-tagoff.tex"), []byte("% off\n"), 0o644))
	(&Probe{options: Options{Root: root}}).stageTagOff(collector)
	if _, err := os.Stat(collector); err == nil {
		t.Fatal("tagging on staged the tag-off file")
	}
	(&Probe{options: Options{Root: root, TagOff: true}}).stageTagOff(collector)
	if data, err := os.ReadFile(filepath.Join(collector, "relatex-tagoff.tex")); err != nil || string(data) != "% off\n" {
		t.Fatalf("tag-off file not staged: %q %v", data, err)
	}
}

// A pass that runs out of time says so, and names the document's own tagging when that is on.
func TestOutOfTime(t *testing.T) {
	stopped := func(options Options, stage Stage, log string) (message string) {
		output := t.TempDir()
		check(os.WriteFile(filepath.Join(output, "pass-1.log"), []byte(log), 0o644))
		var err error
		func() {
			defer stagefail.RecoverError(&err)
			(&Probe{options: options}).outOfTime(build{output: output}, stage, 1, 20*time.Minute)
		}()
		if err != nil {
			message = err.Error()
		}
		return message
	}
	late := Stage{}
	late.Timeout = true
	tagged := "(/texmf-dist/tex/latex/tagpdf/tagpdf.sty\n(/texmf-dist/tex/latex/tagpdf/tagpdf-luatex.def))\n"
	if message := stopped(Options{}, Stage{}, tagged); message != "" {
		t.Errorf("a pass in time: %s", message)
	}
	if message := stopped(Options{}, late, tagged); !strings.Contains(message, "within 20 minutes") || !strings.Contains(message, "--tag-off") {
		t.Errorf("tagged: %s", message)
	}
	for name, test := range map[string]struct {
		options Options
		log     string
	}{"tagging is off": {Options{TagOff: true}, tagged}, "no such package": {Options{}, "(/texmf-dist/tex/latex/hyperref/hyperref.sty)\n"}} {
		if message := stopped(test.options, late, test.log); message == "" || strings.Contains(message, "--tag-off") {
			t.Errorf("%s: %s", name, message)
		}
	}
}
