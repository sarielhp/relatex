//go:build !windows

package command

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestUseTempRootReplacesTheSystemTemporaryDirectories(t *testing.T) {
	root, ok := TempRoot()
	if !ok || !regexp.MustCompile(`^/tmp/[^/]+/relatex$`).MatchString(root) {
		t.Fatalf("TempRoot() = %q, %v", root, ok)
	}
	for _, chosen := range []string{"", "/tmp", "/tmp/", "/var/tmp"} {
		t.Setenv("TMPDIR", chosen)
		UseTempRoot()
		if got := tmpdir(); got != root {
			t.Errorf("TMPDIR %q became %q, want %q", chosen, got, root)
		}
	}
}

func TestUseTempRootKeepsADirectoryTheCallerChose(t *testing.T) {
	t.Setenv("TMPDIR", "/home/someone/run/_tmp")
	UseTempRoot()
	if got := tmpdir(); got != "/home/someone/run/_tmp" {
		t.Errorf("TMPDIR = %q, want the caller's", got)
	}
}

func tmpdir() string { return os.Getenv("TMPDIR") }

// On Unix the search lists use ":", siblings have no suffix, and helpers see /usr/bin and /bin.
func TestUnixSearchListsAndSiblings(t *testing.T) {
	if got := SearchList(".", "/collector", ""); got != ".:/collector:" {
		t.Errorf("SearchList = %q", got)
	}
	if got := Sibling("/tl/bin/x86_64-linux/lualatex", "kpsewhich"); got != "/tl/bin/x86_64-linux/kpsewhich" {
		t.Errorf("Sibling = %q", got)
	}
	if got := ToolPath("/tl/bin/x86_64-linux/lualatex"); got != "/tl/bin/x86_64-linux:/usr/bin:/bin" {
		t.Errorf("ToolPath = %q", got)
	}
}

func makeExec(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func isolateSystemTeXLive(t *testing.T) {
	t.Helper()
	saved := systemTeXLiveDir
	systemTeXLiveDir = t.TempDir()
	t.Cleanup(func() { systemTeXLiveDir = saved })
}

func TestDefaultTeXLiveRootFindsPATHAndSymlinksOnUnix(t *testing.T) {
	restoreConfiguration(t)
	isolateSystemTeXLive(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("RELATEX_TEXLIVE", "")
	t.Setenv("RELATEX_ENGINE", "")

	// lualatex on PATH under <tree>/bin/<arch>/lualatex resolves TeXLiveRoot to <tree> when ~/.texlive is absent.
	optTree := filepath.Join(t.TempDir(), "opt-texlive")
	optBin := filepath.Join(optTree, "bin", "x86_64-linux")
	optLua := filepath.Join(optBin, "lualatex")
	optKpse := filepath.Join(optBin, "kpsewhich")
	makeExec(t, optLua)
	makeExec(t, optKpse)
	t.Setenv("PATH", optBin)

	if got := TeXLiveRoot(); got != optTree {
		t.Fatalf("TeXLiveRoot with PATH lualatex = %q, want %q", got, optTree)
	}
	if got := TeXLiveProgram("lualatex"); got != optLua {
		t.Fatalf("TeXLiveProgram(lualatex) = %q, want %q", got, optLua)
	}
	if got := TeXLiveProgram("kpsewhich"); got != optKpse {
		t.Fatalf("TeXLiveProgram(kpsewhich) = %q, want %q", got, optKpse)
	}

	// Symlinked lualatex on PATH (tlmgr path add: /usr/local/bin/lualatex -> <tree>/bin/<arch>/lualatex).
	symlinkDir := filepath.Join(t.TempDir(), "local", "bin")
	if err := os.MkdirAll(symlinkDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkLua := filepath.Join(symlinkDir, "lualatex")
	if err := os.Symlink(optLua, linkLua); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", symlinkDir)
	if got := TeXLiveRoot(); got != optTree {
		t.Fatalf("TeXLiveRoot with symlinked PATH lualatex = %q, want %q", got, optTree)
	}

	// ~/.texlive wins over PATH when present.
	homeTree := filepath.Join(home, ".texlive")
	makeExec(t, filepath.Join(homeTree, "bin", "x86_64-linux", "lualatex"))
	if got := TeXLiveRoot(); got != homeTree {
		t.Fatalf("TeXLiveRoot with ~/.texlive = %q, want %q", got, homeTree)
	}
}

func TestTeXLiveProgramEnvConfigSymlinkAndEmptyPATH(t *testing.T) {
	restoreConfiguration(t)
	isolateSystemTeXLive(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("RELATEX_TEXLIVE", "")

	// Flat distro directory (/usr/bin-style, not bin/<arch>): treeOfEngine returns "" and TeXLiveProgram uses PATH.
	flat := filepath.Join(t.TempDir(), "flatbin")
	flatLua := filepath.Join(flat, "lualatex")
	flatKpse := filepath.Join(flat, "kpsewhich")
	makeExec(t, flatLua)
	makeExec(t, flatKpse)
	t.Setenv("PATH", flat)
	t.Setenv("RELATEX_ENGINE", "")
	if got := treeOfEngine(flatLua); got != "" {
		t.Fatalf("treeOfEngine(flat) = %q, want empty", got)
	}
	if got := TeXLiveProgram("lualatex"); got != flatLua {
		t.Fatalf("distro TeXLiveProgram(lualatex) = %q, want %q", got, flatLua)
	}
	if got := TeXLiveProgram("kpsewhich"); got != flatKpse {
		t.Fatalf("distro TeXLiveProgram(kpsewhich) = %q, want %q", got, flatKpse)
	}

	// Bare command name in RELATEX_ENGINE resolves via PATH instead of returning bare "lualatex".
	t.Setenv("RELATEX_ENGINE", "lualatex")
	if got := TeXLiveProgram("lualatex"); got != flatLua {
		t.Fatalf("bare RELATEX_ENGINE lualatex = %q, want %q", got, flatLua)
	}

	// Symlinked RELATEX_ENGINE resolves TeXLiveRoot and sibling kpsewhich via target tree.
	explicitTree := filepath.Join(t.TempDir(), "tl2026")
	explicitBin := filepath.Join(explicitTree, "bin", "x86_64-linux")
	explicitLua := filepath.Join(explicitBin, "lualatex")
	explicitKpse := filepath.Join(explicitBin, "kpsewhich")
	makeExec(t, explicitLua)
	makeExec(t, explicitKpse)
	linkDir := filepath.Join(t.TempDir(), "links")
	if err := os.MkdirAll(linkDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkLua := filepath.Join(linkDir, "lualatex")
	if err := os.Symlink(explicitLua, linkLua); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RELATEX_ENGINE", linkLua)
	if got := TeXLiveRoot(); got != explicitTree {
		t.Fatalf("TeXLiveRoot with symlink RELATEX_ENGINE = %q, want %q", got, explicitTree)
	}
	if got := TeXLiveProgram("kpsewhich"); got != explicitKpse {
		t.Fatalf("symlink RELATEX_ENGINE sibling kpsewhich = %q, want %q", got, explicitKpse)
	}

	// Missing sibling beside RELATEX_ENGINE falls back to PATH.
	soloDir := filepath.Join(t.TempDir(), "solo")
	soloLua := filepath.Join(soloDir, "lualatex")
	makeExec(t, soloLua)
	t.Setenv("RELATEX_ENGINE", soloLua)
	if got := TeXLiveProgram("kpsewhich"); got != flatKpse {
		t.Fatalf("missing sibling fallback kpsewhich = %q, want %q", got, flatKpse)
	}

	// Configured tools.lualatex is used when RELATEX_ENGINE is unset.
	t.Setenv("RELATEX_ENGINE", "")
	ConfigureTools(map[string]string{"lualatex": explicitLua})
	if got := TeXLiveProgram("lualatex"); got != explicitLua {
		t.Fatalf("configured lualatex = %q, want %q", got, explicitLua)
	}
	if got := TeXLiveProgram("kpsewhich"); got != explicitKpse {
		t.Fatalf("configured sibling kpsewhich = %q, want %q", got, explicitKpse)
	}

	// Empty PATH with no config falls back cleanly to TeXLiveBin.
	ConfigureTools(nil)
	t.Setenv("PATH", "")
	homeTree := filepath.Join(home, ".texlive")
	wantFallback := texLiveBin(homeTree, "kpsewhich")
	if got := TeXLiveProgram("kpsewhich"); got != wantFallback {
		t.Fatalf("empty PATH TeXLiveProgram(kpsewhich) = %q, want %q", got, wantFallback)
	}
}

func TestNewestSystemTeXLiveSkipsEmptyAndPicksLatestYear(t *testing.T) {
	parent := t.TempDir()
	makeExec(t, filepath.Join(parent, "2024", "bin", "x86_64-linux", "lualatex"))
	makeExec(t, filepath.Join(parent, "2026", "bin", "x86_64-linux", "lualatex"))
	if err := os.MkdirAll(filepath.Join(parent, "2027", "bin", "x86_64-linux"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := newestSystemTeXLive(parent); got != filepath.Join(parent, "2026") {
		t.Fatalf("newestSystemTeXLive = %q, want 2026", got)
	}
}
