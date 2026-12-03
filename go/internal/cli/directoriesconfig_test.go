package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/command"
)

// The "cache" and "texlive" settings (decision 129, amendment 6) are null or a directory.
func TestDirectorySettingsAreValidated(t *testing.T) {
	cases := map[string]string{
		`{"cache": "/var/cache/relatex", "texlive": "~/texlive/2026"}`: "",
		`{"cache": null, "texlive": null}`:                             "",
		`{"cache": ""}`:                                                `"cache" must be null or a directory`,
		`{"texlive": 2026}`:                                            `"texlive" must be null or a directory`,
	}
	for text, want := range cases {
		path := writeConfig(t, text)
		got := failure(func() { readConfig(path) })
		if want == "" && got != "" || want != "" && !strings.Contains(got, want) {
			t.Errorf("%s: got %q, want %q", text, got, want)
		}
	}
	values := readConfig(writeConfig(t, configTemplate))
	if values.Get("cache") != nil || values.Get("texlive") != nil {
		t.Error("the template does not leave cache and texlive at null")
	}
}

// A paper's own file chooses neither where relatex writes nor the TeX it runs, and the project
// template does not offer them.
func TestPaperMayNotChooseDirectories(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, text := range []string{`{"cache": "/tmp/elsewhere"}`, `{"texlive": "./tl"}`} {
		paper := t.TempDir()
		if err := authordir.Ensure(filepath.Join(paper, projectConfig)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(paper, projectConfig), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := failure(func() { loadConfig(paper) }); !strings.Contains(got, "may be set only in the global configuration") {
			t.Errorf("%s was accepted: %q", text, got)
		}
	}
	template := projectTemplate()
	for _, key := range []string{`"cache":`, `"texlive":`, "The directory relatex keeps", "The TeX Live tree"} {
		if strings.Contains(template, key) {
			t.Errorf("the project template offers %s", key)
		}
	}
	if !strings.Contains(template, `"jobs"`) {
		t.Error("the project template lost the ordinary settings")
	}
}

// The cache root: RELATEX_CACHE_ROOT, then XDG_CACHE_HOME/relatex, then the configuration's
// "cache", then the platform's default.
func TestCacheRootPrecedence(t *testing.T) {
	directory := t.TempDir()
	configured, variable, xdg := filepath.Join(directory, "configured"), filepath.Join(directory, "variable"),
		filepath.Join(directory, "xdg")
	t.Setenv("RELATEX_CACHE_ROOT", "")
	t.Setenv("XDG_CACHE_HOME", "")
	defaultRoot := command.CacheRoot()
	globalConfig(t, `{"cache": `+jsonPath(configured)+`}`)
	if got := command.CacheRoot(); got != configured {
		t.Errorf("configured: CacheRoot = %q, want %q (default %q)", got, configured, defaultRoot)
	}
	t.Setenv("XDG_CACHE_HOME", xdg)
	if got := command.CacheRoot(); got != filepath.Join(xdg, "relatex") {
		t.Errorf("XDG_CACHE_HOME: CacheRoot = %q", got)
	}
	t.Setenv("RELATEX_CACHE_ROOT", variable)
	if got := command.CacheRoot(); got != variable {
		t.Errorf("RELATEX_CACHE_ROOT: CacheRoot = %q", got)
	}
	command.ConfigureDirectories("", "")
	t.Setenv("RELATEX_CACHE_ROOT", "")
	t.Setenv("XDG_CACHE_HOME", "")
	if got := command.CacheRoot(); got != defaultRoot || !strings.HasSuffix(got, "relatex") {
		t.Errorf("default: CacheRoot = %q, want %q", got, defaultRoot)
	}
}

// The TeX Live tree: RELATEX_TEXLIVE, then the configuration's "texlive", then the tree of the
// configured lualatex, then the platform's default; the default engine follows the tree.
func TestTeXLiveRootPrecedence(t *testing.T) {
	directory := t.TempDir()
	engineTree, configured, variable := filepath.Join(directory, "engine"), filepath.Join(directory, "configured"),
		filepath.Join(directory, "variable")
	engine := fakeProgram(t, filepath.Join(engineTree, "bin", "x86_64-linux"), "lualatex")
	t.Setenv("RELATEX_TEXLIVE", "")
	globalConfig(t, `{"tools": {"lualatex": `+jsonPath(engine)+`}}`)
	if got := command.TeXLiveRoot(); got != engineTree {
		t.Errorf("configured lualatex: TeXLiveRoot = %q, want %q", got, engineTree)
	}
	globalConfig(t, `{"tools": {"lualatex": `+jsonPath(engine)+`}, "texlive": `+jsonPath(configured)+`}`)
	if got := command.TeXLiveRoot(); got != configured {
		t.Errorf("configured texlive: TeXLiveRoot = %q, want %q", got, configured)
	}
	t.Setenv("RELATEX_TEXLIVE", variable)
	if got := command.TeXLiveRoot(); got != variable {
		t.Errorf("RELATEX_TEXLIVE: TeXLiveRoot = %q", got)
	}
}

// ConfigureEarly takes the global file's settings before the program unpacks its resources, and a
// file that does not read leaves the defaults without stopping the program.
func TestConfigureEarly(t *testing.T) {
	configured := filepath.Join(t.TempDir(), "cache")
	t.Setenv("RELATEX_CACHE_ROOT", "")
	t.Setenv("XDG_CACHE_HOME", "")
	globalConfig(t, `{"cache": `+jsonPath(configured)+`}`)
	command.ConfigureDirectories("", "")
	ConfigureEarly()
	if got := command.CacheRoot(); got != configured {
		t.Errorf("CacheRoot = %q, want %q", got, configured)
	}
	command.ConfigureDirectories("", "")
	globalConfig(t, `{"cache": `+jsonPath(configured)+`}`)
	path := globalConfigPath()
	if err := os.WriteFile(path, []byte(`{"cache": `), 0o644); err != nil {
		t.Fatal(err)
	}
	command.ConfigureDirectories("", "")
	ConfigureEarly()
	if got := command.CacheRoot(); got == configured {
		t.Error("a broken file still configured the cache")
	}
}
