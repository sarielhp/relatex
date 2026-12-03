package texsandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
)

// The install prefix is the directory holding the program's bin/, else its own directory; it never
// grows to the root or to the home directory (decision 129, amendment 6).
func TestInstallPrefix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix paths")
	}
	home := "/home/someone"
	cases := map[string]string{
		"/opt/qpdf/bin/qpdf":             "/opt/qpdf",
		"/opt/poppler/pdfinfo":           "/opt/poppler",
		"/home/someone/.local/bin/qpdf":  "/home/someone/.local",
		"/home/someone/bin/qpdf":         "/home/someone/bin",
		"/home/someone/qpdf":             "/home/someone/qpdf",
		"/bin/gs":                        "/bin",
		"/gs":                            "/gs",
		"/home/someone/tools/gs/bin/gs":  "/home/someone/tools/gs",
		"/home/someone/tools/gs-10/gs":   "/home/someone/tools/gs-10",
		"/srv/home/someone/../x/bin/gsx": "/srv/home/x",
	}
	for program, want := range cases {
		if got := InstallPrefix(filepath.Clean(program), home); got != want {
			t.Errorf("InstallPrefix(%q) = %q, want %q", program, got, want)
		}
	}
	if got := InstallPrefix("/home/bin/qpdf", ""); got != "/home" {
		t.Errorf("without a home directory: %q", got)
	}
}

// A prefix the sandbox already shows (/usr for /usr/local/bin/gs) is not mounted again, and helpers
// sharing a prefix mount it once.
func TestMountsForSkipsWhatIsMounted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix paths")
	}
	programs := []string{"/usr/local/bin/gs", "/opt/poppler/bin/pdfinfo", "/opt/poppler/bin/pdftotext",
		"/home/someone/.texlive/bin/x86_64-linux/qpdf", "/home/someone/bin/qpdf"}
	mounted := []string{"/usr", "/bin", "/home/someone/.texlive"}
	got := mountsFor(programs, mounted, "/home/someone")
	want := []string{"/opt/poppler", "/home/someone/bin"}
	if !slices.Equal(got, want) {
		t.Errorf("mountsFor = %q, want %q", got, want)
	}
}

// scriptProgram writes an executable shell script.
func scriptProgram(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+text), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// isolatedTools gives the test its own cache and an empty tools section, restored afterwards.
func isolatedTools(t *testing.T, tools map[string]string) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("RELATEX_CACHE_ROOT", "")
	for _, name := range SandboxHelpers {
		t.Setenv(command.ToolVariable(name), "")
	}
	command.ConfigureTools(tools)
	t.Cleanup(func() { command.ConfigureTools(nil) })
}

// The recorded helper is found as every program is: the configuration's path before PATH.
func TestHelperIdentityHonoursTheConfiguration(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script")
	}
	configured := scriptProgram(t, filepath.Join(t.TempDir(), "bin", "pdfinfo"), "echo pdfinfo version 99\n")
	isolatedTools(t, map[string]string{"pdfinfo": configured})
	identity := HelperIdentity("pdfinfo", "-v")
	if identity["path"] != configured || identity["version"] != "pdfinfo version 99" {
		t.Errorf("identity %v, want the configured %s", identity, configured)
	}
}

// Ghostscript reaches epstopdf (--gscmd) only when chosen explicitly; on PATH epstopdf finds it itself.
func TestSandboxGhostscriptIsTheExplicitOne(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script")
	}
	directory := t.TempDir()
	scriptProgram(t, filepath.Join(directory, "path", "gs"), "")
	configured := scriptProgram(t, filepath.Join(directory, "opt", "bin", "gs"), "")
	t.Setenv("PATH", filepath.Join(directory, "path"))
	isolatedTools(t, nil)
	if got, chosen := SandboxGhostscript(); got != "" || chosen {
		t.Errorf("gs on PATH: %q (chosen %v), want none", got, chosen)
	}
	command.ConfigureTools(map[string]string{"ghostscript": configured})
	if got, chosen := SandboxGhostscript(); got != configured || !chosen {
		t.Errorf("configured gs: %q (chosen %v)", got, chosen)
	}
	// A configured path that names no program is missing, never replaced by the gs on PATH.
	command.ConfigureTools(map[string]string{"ghostscript": filepath.Join(directory, "gone", "gs")})
	if got, chosen := SandboxGhostscript(); got != "" || !chosen {
		t.Errorf("absent configured gs: %q (chosen %v), want missing", got, chosen)
	}
}

// sandboxDoctor is the doctor of the installed lualatex, or a skip without bubblewrap or TeX Live.
func sandboxDoctor(t *testing.T) *Doctor {
	t.Helper()
	engine := command.Executable("lualatex")
	if command.Executable("bwrap") == "" || engine == "" {
		t.Skip("no bubblewrap or lualatex")
	}
	return Current(engine)
}

// Inside the sandbox openout_any is "a" whatever the caller's is: luaotfload writes its absolute
// TEXMFCACHE path, which TeX Live's default "p" refuses (amendment 6).
func TestSandboxSetsOpenoutAny(t *testing.T) {
	doctor := sandboxDoctor(t)
	t.Setenv("openout_any", "p")
	root := t.TempDir()
	environment := map[string]string{"TEXMFVAR": filepath.Join(root, "var"), "TEXMFCACHE": filepath.Join(root, "cache"),
		"PATH": command.ToolPath(doctor.Engine)}
	source := filepath.Join(root, "src")
	wrapped := doctor.Wrap([]string{command.Sibling(doctor.Engine, "kpsewhich"), "-var-value=openout_any"}, source, source,
		environment)
	if !strings.Contains(strings.Join(wrapped, " "), "--setenv openout_any a") {
		t.Fatalf("the sandbox does not set openout_any: %v", wrapped)
	}
	log := filepath.Join(root, "kpsewhich.log")
	stage := command.Run(wrapped, source, log, 30e9, environment)
	text, _ := os.ReadFile(log)
	if stage["exit"] != int64(0) || strings.TrimSpace(string(text)) != "a" {
		t.Errorf("openout_any inside the sandbox: %q (exit %v)", text, stage["exit"])
	}
}

// mktextfm runs in the sandbox (amendment 7): openout_any is the sandbox's "a" under the caller's "p",
// it writes its scratch (also its TMPDIR) and the generated-fonts tree, and nothing beside them is visible.
func TestMetafontRunsInTheSandbox(t *testing.T) {
	doctor := sandboxDoctor(t)
	t.Setenv("openout_any", "p")
	root := t.TempDir()
	scratch, generated := filepath.Join(root, "scratch"), filepath.Join(root, "generated")
	secret := filepath.Join(root, "outside.txt")
	if err := os.WriteFile(secret, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	environment := map[string]string{"PATH": command.ToolPath(doctor.Engine), "TEXMFVAR": generated, "TEXMFCACHE": scratch,
		"TMPDIR": "/missing"}
	kpse := command.Sibling(doctor.Engine, "kpsewhich")
	script := `printf '%s ' "$(` + kpse + ` -var-value=openout_any)"; touch "$TMPDIR/t" "` + generated + `/g" && echo written; ` +
		`test -e "` + secret + `" && echo visible || echo hidden`
	wrapped := metafontCommand(doctor.Engine, []string{"/bin/sh", "-c", script}, scratch, generated, environment)
	log := filepath.Join(root, "metafont.log")
	stage := command.Run(wrapped, root, log, 30e9, environment)
	text, _ := os.ReadFile(log)
	if stage["exit"] != int64(0) || strings.TrimSpace(string(text)) != "a written\nhidden" {
		t.Errorf("mktextfm's sandbox: %q (exit %v)", text, stage["exit"])
	}
	if _, err := os.Stat(filepath.Join(scratch, "t")); err != nil {
		t.Errorf("the scratch directory is not mktextfm's TMPDIR: %v", err)
	}
}

// A helper from a prefix outside the sandbox's trees (here under /tmp, which the sandbox replaces
// with an empty tmpfs) runs once the configuration names it: its prefix is mounted read-only, its
// bin/ and lib/ visible, and the mount is part of the helpers' record.
func TestHelperFromAnotherPrefixRunsInTheSandbox(t *testing.T) {
	doctor := sandboxDoctor(t)
	prefix := filepath.Join(t.TempDir(), "prefix")
	if err := os.MkdirAll(filepath.Join(prefix, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prefix, "lib", "pages.sh"), []byte("PAGES=7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	helper := scriptProgram(t, filepath.Join(prefix, "bin", "pdfinfo"),
		". \"$(dirname \"$0\")/../lib/pages.sh\"\necho \"Pages: $PAGES\"\n")
	isolatedTools(t, map[string]string{"pdfinfo": helper})
	mounts := doctor.HelperMounts()
	if !slices.Contains(mounts, prefix) {
		t.Fatalf("HelperMounts = %q, want %s", mounts, prefix)
	}
	root := t.TempDir()
	environment := map[string]string{"TEXMFVAR": filepath.Join(root, "var"), "TEXMFCACHE": filepath.Join(root, "cache"),
		"PATH": command.ToolPath(doctor.Engine)}
	wrapped := doctor.WrapHelper([]string{command.Resolve("pdfinfo"), "input.pdf"}, root, root, environment)
	log := filepath.Join(root, "pdfinfo.log")
	stage := command.Run(wrapped, root, log, 30e9, environment)
	text, _ := os.ReadFile(log)
	if stage["exit"] != int64(0) || strings.TrimSpace(string(text)) != "Pages: 7" {
		t.Errorf("the helper did not run in the sandbox: %q (exit %v)", text, stage["exit"])
	}
	// Without the mount the same program is not there: the sandbox hides /tmp.
	bare := doctor.Wrap([]string{helper, "input.pdf"}, root, root, environment)
	if err := exec.Command(bare[0], bare[1:]...).Run(); err == nil {
		t.Error("the helper ran without its prefix mounted; the test proves nothing")
	}
}

// A helper outside the public trees, with an engine whose TeX tree cannot be told (a test engine, or
// tqed's PATH reaching a source-built pdfinfo): the helper's prefix is still mounted, and computing
// the mounts does not stop the run (the sandbox itself refuses a bad TeX tree when it is built).
func TestHelperMountsWithoutATeXTree(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script")
	}
	prefix := filepath.Join(t.TempDir(), "tools")
	configured := scriptProgram(t, filepath.Join(prefix, "bin", "pdfinfo"), "echo pdfinfo version 99\n")
	isolatedTools(t, map[string]string{"pdfinfo": configured})
	engine := scriptProgram(t, filepath.Join(t.TempDir(), "bin", "lualatex"), "exit 0\n")
	scriptProgram(t, filepath.Join(filepath.Dir(engine), "kpsewhich"), "echo /nonexistent\n")
	mounts := (&Doctor{Engine: engine}).HelperMounts()
	if !slices.Contains(mounts, prefix) {
		t.Errorf("mounts %v, want the helper's prefix %s", mounts, prefix)
	}
}
