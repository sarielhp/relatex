package texsandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
)

// A sandboxed program's TMPDIR is the run's own: Ghostscript (epstopdf) cannot start without a
// writable one, and relatex's /tmp/USER/relatex does not exist inside the sandbox's /tmp.
func TestSandboxTemporaryIsTheRunsOwn(t *testing.T) {
	previous := command.Workspace()
	defer func() { command.SetWorkspace(previous) }()
	command.SetWorkspace("")
	attempt, _ := filepath.Abs(filepath.FromSlash("/attempt/eps"))
	output := filepath.Join(attempt, "output")
	if got := sandboxTemporary(map[string]string{"TEXMFVAR": filepath.Join(attempt, "texmf-var")}, output); got != filepath.Join(attempt, "tmp") {
		t.Errorf("without a workspace: %q", got)
	}
	command.SetWorkspace(filepath.FromSlash("/workspace"))
	environment := map[string]string{"TEXMFVAR": "/attempt/eps/texmf-var"}
	got := sandboxTemporary(environment, output)
	if filepath.Dir(got) != filepath.Join(command.Workspace(), "_tmp") {
		t.Errorf("with a workspace: %q", got)
	}
	if again := sandboxTemporary(environment, output); again != got {
		t.Errorf("one build's TMPDIR moved: %q, then %q", got, again)
	}
}

// Two builds of one workspace never share a TMPDIR: every sandbox has its own process ids, so both
// builds' mktexpk would name $TMPDIR/mt3.tmp, and the loser of the mkdir removes the winner's on exit
// (papers5/1289: I can't write on file `bbm9.log').
func TestSandboxTemporaryIsEachBuildsOwn(t *testing.T) {
	previous := command.Workspace()
	defer func() { command.SetWorkspace(previous) }()
	command.SetWorkspace(filepath.FromSlash("/workspace"))
	environment := map[string]string{"TEXMFVAR": "/attempt/texmf-var"}
	control := sandboxTemporary(environment, "/attempt/control/output")
	external := sandboxTemporary(environment, "/attempt/external/output")
	if control == external {
		t.Fatalf("the control and external builds share TMPDIR %q", control)
	}
}

// More readable directories are mounted after the sandbox's /tmp (so one under /tmp stays visible),
// read-only, and only when they exist.
func TestWrapWithMountsExtraDirectoriesReadOnly(t *testing.T) {
	engine := command.Executable("lualatex")
	if command.Executable("bwrap") == "" || engine == "" {
		t.Skip("no bubblewrap or lualatex")
	}
	root := t.TempDir()
	extra := filepath.Join(root, "styles")
	if err := os.Mkdir(extra, 0o755); err != nil {
		t.Fatal(err)
	}
	environment := map[string]string{"TEXMFVAR": filepath.Join(root, "var"), "TEXMFCACHE": filepath.Join(root, "cache")}
	source := filepath.Join(root, "src")
	wrapped := strings.Join(Current(engine).WrapWith([]string{"true"}, source, filepath.Join(root, "out"), source,
		environment, []string{extra, filepath.Join(root, "missing")}), " ")
	mount := "--ro-bind " + extra + " " + extra
	if !strings.Contains(wrapped, mount) || strings.Index(wrapped, mount) < strings.Index(wrapped, "--tmpfs /tmp") {
		t.Fatalf("the extra directory is not mounted after /tmp: %s", wrapped)
	}
	if strings.Contains(wrapped, "missing") {
		t.Fatal("a missing directory is not mounted")
	}
}

func TestSandboxUsesVariantTemporaryInsideWorkspace(t *testing.T) {
	previous := command.Workspace()
	command.SetWorkspace(t.TempDir())
	t.Cleanup(func() { command.SetWorkspace(previous) })
	variant := filepath.Join(command.Workspace(), "external")
	temporary := filepath.Join(variant, "tmp")
	if got := sandboxTemporary(map[string]string{"TMPDIR": temporary}, filepath.Join(variant, "output")); got != temporary {
		t.Fatalf("variant requested %q, sandbox used %q", temporary, got)
	}
}
