package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/overload"
)

func TestOverloadSettingsAreValidated(t *testing.T) {
	for text, want := range map[string]string{
		`{"overload_stop": {"enabled": true, "load_per_core": 2.5, "free_memory_percent": 12}}`: "",
		`{"overload_stop": {"enabled": true, "load_per_core": null}}`:                           "",
		`{"overload_stop": true}`:                         `"overload_stop" must be an object`,
		`{"overload_stop": {"enabled": 1}}`:               `"overload_stop.enabled" must be true or false`,
		`{"overload_stop": {"load_per_core": 0}}`:         `"overload_stop.load_per_core" must be null or a number above 0`,
		`{"overload_stop": {"free_memory_percent": 100}}`: `"overload_stop.free_memory_percent" must be null or a number between`,
		`{"overload_stop": {"load": 50}}`:                 `unknown setting "overload_stop.load"`,
	} {
		path := writeConfig(t, text)
		got := failure(func() { readConfig(path) })
		if want == "" && got != "" || want != "" && !strings.Contains(got, want) {
			t.Errorf("%s: got %q, want %q", text, got, want)
		}
	}
}

// The check is off unless the user turns it on: in the defaults and in the template.
func TestOverloadStopIsOffByDefault(t *testing.T) {
	for _, values := range []ojson.Object{configDefaults(), readConfig(writeConfig(t, configTemplate))} {
		section, _ := values.Get(overload.Setting).(ojson.Object)
		if section.Get("enabled") != false {
			t.Errorf("overload_stop is %v", section)
		}
	}
}

func TestPaperMayNotChangeTheOverloadStop(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), projectConfig)
	if err := authordir.Ensure(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"overload_stop": {"enabled": false}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	directory := strings.TrimSuffix(path, projectConfig)
	if got := failure(func() { loadConfig(directory) }); !strings.Contains(got, "may be set only in the global configuration") {
		t.Errorf("the paper's setting was accepted: %q", got)
	}
	if template := projectTemplate(); strings.Contains(template, "overload") {
		t.Error("the project template offers overload_stop")
	}
}
