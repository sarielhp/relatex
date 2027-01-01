package cli

import (
	"os"
	"slices"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/overload"
)

// The "tools" section (decision 129, amendment 2): explicit paths for the programs relatex
// starts, for a machine where they are not on PATH (a Windows laptop with MuPDF unpacked from a
// zip). A RELATEX_<NAME> variable (RELATEX_ENGINE for lualatex, RELATEX_CHROMIUM for the browser)
// still overrides a path set here; a path that names no program is reported missing, never
// replaced by another program. Global file only: a paper's file that chose the programs relatex
// runs would run what the paper ships.

// toolDefaults is the "tools" section of the defaults: every program unset.
func toolDefaults() ojson.Object {
	section := ojson.Object{}
	for _, name := range command.ToolNames {
		section = append(section, ojson.Pair{name, nil})
	}
	return section
}

// validateTools checks the "tools" section: only the known programs, each null or a path.
func validateTools(value any, path string) {
	section, ok := value.(ojson.Object)
	if !ok {
		failRuntime("%s: \"tools\" must be an object", path)
	}
	for _, pair := range section {
		if !slices.Contains(command.ToolNames, pair.Key()) {
			failRuntime("%s: unknown setting \"tools.%s\"", path, pair.Key())
		}
		if text, isString := pair.Value().(string); pair.Value() != nil && (!isString || text == "") {
			failRuntime("%s: \"tools.%s\" must be null or the program's path", path, pair.Key())
		}
	}
}

// refuseProjectTools stops a paper's own file from choosing programs.
func refuseProjectTools(values ojson.Object, path string) {
	if values.Has("tools") {
		failRuntime("%s: \"tools\" may be set only in the global configuration (%s)", path, globalConfigPath())
	}
}

// configureTools hands the global file's "tools" paths to the tool lookup, and its "cache" and
// "texlive" settings to the directory lookup (decision 129, amendment 6), before a command looks
// for any program. Without a global file nothing changes. It returns the file's settings.
func configureTools() ojson.Object {
	path := globalConfigPath()
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		configureBrowser(nil)
		return nil
	}
	values := readConfig(path)
	configureBrowser(values)
	section, _ := values.Get("tools").(ojson.Object)
	paths := map[string]string{}
	for _, pair := range section {
		if text, isString := pair.Value().(string); isString {
			paths[pair.Key()] = fspath.ExpandHome(text)
		}
	}
	command.ConfigureTools(paths)
	cache, _ := values.Get("cache").(string)
	texlive, _ := values.Get("texlive").(string)
	command.ConfigureDirectories(cache, texlive)
	return values
}

// ConfigureEarly is configureTools for the program's start, before it unpacks its resources into
// the cache: a global file that does not read leaves the defaults, and the command reports it
// when it reads the file again.
func ConfigureEarly() {
	overload.SetHooks(overload.Hooks{Clean: stopping.cleanAfterOverload})
	defer func() {
		if recovered := recover(); recovered != nil {
			if _, failure := anyFailureMessage(recovered); !failure {
				panic(recovered)
			}
		}
	}()
	configureTools()
}

// The "cache" and "texlive" settings (amendment 6): the cache root and the TeX Live tree, each
// null or a directory, global file only (a paper's file may not choose the TeX relatex runs or
// where it writes).
var directorySettings = []string{"cache", "texlive"}

// validateDirectory checks a "cache" or "texlive" setting: null or a directory name.
func validateDirectory(values ojson.Object, path string) {
	for _, name := range directorySettings {
		if !values.Has(name) {
			continue
		}
		if text, isString := values.Get(name).(string); values.Get(name) != nil && (!isString || text == "") {
			failRuntime("%s: \"%s\" must be null or a directory", path, name)
		}
	}
}

// refuseProjectDirectories stops a paper's own file from choosing the cache or the TeX Live tree.
func refuseProjectDirectories(values ojson.Object, path string) {
	for _, name := range directorySettings {
		if values.Has(name) {
			failRuntime("%s: \"%s\" may be set only in the global configuration (%s)", path, name, globalConfigPath())
		}
	}
}
