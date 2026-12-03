package pipeline

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// The engine stage's key records the helpers the sandbox mounts from outside its usual trees, so a
// cached build made without a helper's prefix is not reused once it is mounted; a machine whose
// helpers live under /usr records nothing and keeps its keys (decision 129, amendment 6).
func TestSandboxHelpersEnterTheEngineKey(t *testing.T) {
	engine := command.Executable("lualatex")
	if command.Executable("bwrap") == "" || engine == "" || !texsandbox.Sandboxed {
		t.Skip("no bubblewrap or lualatex")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	doctor := texsandbox.Current(engine)
	t.Setenv("PATH", "/usr/bin:/bin")
	for _, name := range texsandbox.SandboxHelpers {
		t.Setenv(command.ToolVariable(name), "")
	}
	t.Cleanup(func() { command.ConfigureTools(nil) })
	command.ConfigureTools(nil)
	c := &conversion{}
	if helpers := c.sandboxHelpers(doctor); helpers != nil {
		t.Fatalf("helpers under /usr entered the key: %v", helpers)
	}
	prefix := filepath.Join(t.TempDir(), "qpdf-12")
	program := filepath.Join(prefix, "bin", "qpdf")
	if err := os.MkdirAll(filepath.Dir(program), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	command.ConfigureTools(map[string]string{"qpdf": program})
	helpers := c.sandboxHelpers(doctor)
	mounts, _ := helpers.Get("mounts").([]any)
	qpdf, _ := helpers.Get("qpdf").(ojson.Object)
	if len(mounts) != 1 || mounts[0] != prefix || qpdf.Get("path") != program {
		t.Fatalf("helpers record %v, want the mount %s and the configured qpdf", helpers, prefix)
	}
	before := digest(helpers)
	if err := os.WriteFile(program, []byte("#!/bin/sh\necho 12.1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if digest(c.sandboxHelpers(doctor)) == before {
		t.Error("a changed helper keeps the key")
	}
	// A chosen Ghostscript changes what epstopdf runs (--gscmd) even when it needs no mount.
	command.ConfigureTools(map[string]string{"ghostscript": "/usr/bin/gs"})
	if helpers := c.sandboxHelpers(doctor); helpers == nil || helpers.Get("ghostscript") == nil {
		t.Errorf("a chosen Ghostscript is not in the key: %v", helpers)
	}
}
