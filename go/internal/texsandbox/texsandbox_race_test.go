package texsandbox

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/command"
)

// TestMalformedSandboxPathsNeverMountTheHomeOrRoot: a program under the author's home or at the
// file system's root narrows to a directory that is never the home directory or the root.
func TestMalformedSandboxPathsNeverMountTheHomeOrRoot(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home", "example")
	root := string(filepath.Separator)
	for _, program := range []string{
		filepath.Join(home, "bin", "qpdf"),
		filepath.Join(home, "opt", "qpdf", "bin", "qpdf"),
		filepath.Join(home, "qpdf"),
		filepath.Join(root, "opt", "qpdf", "bin", "qpdf"),
		filepath.Join(root, "qpdf"),
		"",
		".",
	} {
		prefix := InstallPrefix(program, home)
		if prefix == home || prefix == root || prefix == filepath.Dir(home) {
			t.Errorf("InstallPrefix(%q, home) = %q", program, prefix)
		}
	}
	if got := InstallPrefix(filepath.Join(home, "bin", "qpdf"), home); got == home {
		t.Errorf("a program under home/bin mounted the whole home: %q", got)
	}
	if got := InstallPrefix(filepath.Join(home, "qpdf"), home); got != filepath.Join(home, "qpdf") {
		t.Errorf("a program directly under home must mount only itself: %q", got)
	}
}

// TestMountsForEmptyAndDuplicatePrograms: empty input stays empty, duplicates mount once, and an
// already mounted tree covers its programs.
func TestMountsForEmptyAndDuplicatePrograms(t *testing.T) {
	if got := mountsFor(nil, nil, ""); len(got) != 0 {
		t.Fatalf("mountsFor(nil) = %v", got)
	}
	home := filepath.Join(t.TempDir(), "home", "example")
	program := filepath.Join(home, "opt", "qpdf", "bin", "qpdf")
	mounts := mountsFor([]string{program, program, ""}, nil, home)
	if len(mounts) != 2 {
		t.Fatalf("mounts = %v", mounts)
	}
	covered := mountsFor([]string{program}, []string{filepath.Join(home, "opt")}, home)
	if len(covered) != 0 {
		t.Fatalf("a covered program mounted %v", covered)
	}
	for _, mount := range mounts {
		if mount == home {
			t.Fatalf("mounts = %v", mounts)
		}
	}
}

// TestSandboxTemporaryEdgeCases: empty environments and relative paths still name a directory,
// and a workspace build's TMPDIR is its own and stable.
func TestSandboxTemporaryEdgeCases(t *testing.T) {
	previous := command.Workspace()
	t.Cleanup(func() { command.SetWorkspace(previous) })
	command.SetWorkspace("")
	base, _ := filepath.Abs(filepath.Join("relative", "texmf-var"))
	for _, environment := range []map[string]string{
		nil,
		{},
		{"TEXMFVAR": ""},
		{"TEXMFVAR": filepath.Join("relative", "texmf-var")},
	} {
		got := sandboxTemporary(environment, filepath.Join("out", "main.pdf"))
		if got == "" || got != sandboxTemporary(environment, filepath.Join("out", "main.pdf")) {
			t.Fatalf("temporary = %q from %v", got, environment)
		}
	}
	if got := sandboxTemporary(map[string]string{"TEXMFVAR": base}, "out/main.pdf"); got != filepath.Join(filepath.Dir(base), "tmp") {
		t.Fatalf("temporary beside TEXMFVAR = %q", got)
	}
	if got := sandboxTemporary(map[string]string{"TMPDIR": "explicit"}, "out/main.pdf"); got != "explicit" {
		t.Fatalf("explicit TMPDIR = %q", got)
	}
	command.SetWorkspace(t.TempDir())
	first := sandboxTemporary(map[string]string{"TEXMFVAR": "var"}, "out/main.pdf")
	if again := sandboxTemporary(map[string]string{"TEXMFVAR": "var"}, "out/main.pdf"); first != again || !strings.HasPrefix(first, command.Workspace()) {
		t.Fatalf("workspace temporary = %q, then %q", first, again)
	}
}

// TestWithGeneratedFontsOwnsItsEnvironment: nil and empty environments both gain the aux tree
// without changing the caller's map.
func TestWithGeneratedFontsOwnsItsEnvironment(t *testing.T) {
	for _, original := range []map[string]string{nil, {}, {"TEXMFVAR": "var"}} {
		before := maps.Clone(original)
		merged := WithGeneratedFonts(original)
		if merged["TEXMFAUXTREES"] == "" {
			t.Fatalf("no aux tree in %v", merged)
		}
		if len(original) != len(before) || (original != nil && original["TEXMFAUXTREES"] != "") {
			t.Fatalf("the caller's environment changed: %v", original)
		}
	}
}

// TestMalformedMissingMetricFonts: truncated, binary and unsafe font errors name no unsafe TFM.
func TestMalformedMissingMetricFonts(t *testing.T) {
	for _, text := range []string{
		"",
		"\x00\xff\xfe",
		"! Font \\a=larm1000 at 10pt not loadable: metric",
		"! Font \\a=../escape at 10pt not loadable: metric data not found or bad.",
		"! Font \\a=larm1000 at 10pt not loadable: metric data not found or bad.\n" +
			"! Font \\b=larm1000 at 10pt not loadable: metric data not found or bad.\n",
	} {
		for _, name := range MissingMetricFonts(text) {
			if !safeTFMName.MatchString(name) {
				t.Errorf("unsafe TFM %q from %q", name, text)
			}
		}
	}
	names := MissingMetricFonts("! Font \\a=larm1000 at 10pt not loadable: metric data not found or bad.")
	if !slices.Equal(names, []string{"larm1000"}) {
		t.Fatalf("names = %v", names)
	}
	var none *FontGenerator
	if none.RecoverLog(filepath.Join(t.TempDir(), "missing.log"), time.Now()) {
		t.Fatal("a nil generator read a log")
	}
}

// TestConcurrentSandboxBuilders: path, mount, temporary and font-cache construction share no
// mutable state across goroutines.
func TestConcurrentSandboxBuilders(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	home := filepath.Join(t.TempDir(), "home", "example")
	programs := []string{filepath.Join(home, "opt", "qpdf", "bin", "qpdf"), filepath.Join(home, "bin", "gs")}
	environment := map[string]string{"TEXMFVAR": filepath.Join(t.TempDir(), "var")}
	text := "! Font \\a=larm1000 at 10pt not loadable: metric data not found or bad."
	var workers sync.WaitGroup
	for range 12 {
		workers.Go(func() {
			for range 40 {
				_ = InstallPrefix(programs[0], home)
				_ = mountsFor(programs, nil, home)
				_ = sandboxTemporary(environment, "out/main.pdf")
				if merged := WithGeneratedFonts(environment); merged["TEXMFAUXTREES"] == "" {
					t.Error("no aux tree")
					return
				}
				if got := MissingMetricFonts(text); len(got) != 1 {
					t.Errorf("fonts = %v", got)
					return
				}
			}
		})
	}
	workers.Wait()
	if len(environment) != 1 {
		t.Fatalf("the shared environment changed: %v", environment)
	}
}
