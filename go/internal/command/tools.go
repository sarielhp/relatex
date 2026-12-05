package command

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
)

// ToolNames are the programs the configuration's "tools" section may name by path (decision 129,
// amendment 2): the TeX engine, the PDF helpers, OCR, Typst, the browser, veraPDF (amendment 4), and
// the other programs relatex starts (amendment 6): Ghostscript (epstopdf's), rsvg-convert, zstd,
// fontconfig's fc-list and bubblewrap. TeX Live's own programs (kpsewhich, biber, makeindex,
// epstopdf, mktextfm) are taken from the engine's directory.
var ToolNames = []string{"lualatex", "mutool", "qpdf", "pdfinfo", "pdftocairo", "pdftotext", "pdftoppm", "tesseract",
	"typst", "browser", "verapdf", "ghostscript", "rsvg-convert", "zstd", "fc-list", "bwrap"}

// programNames are the file names of the tools whose setting is named otherwise: Ghostscript's
// program is gs.
var programNames = map[string]string{"ghostscript": "gs"}

// configuredTools are the "tools" section's paths, set once before a command starts its work.
var configuredTools = map[string]string{}

// configuredCache and configuredTeXLive are the configuration's "cache" and "texlive" settings
// (amendment 6), "" when unset.
var configuredCache, configuredTeXLive string

// ConfigureTools takes the "tools" section's paths by program; a program left out is found
// as before.
func ConfigureTools(paths map[string]string) { configuredTools = maps.Clone(paths) }

// ConfigureDirectories takes the configuration's "cache" (the cache root) and "texlive" (the TeX
// Live tree) settings; "" leaves the default.
func ConfigureDirectories(cache, texlive string) { configuredCache, configuredTeXLive = cache, texlive }

// ConfiguredTool is the path the configuration names for a program, or "".
func ConfiguredTool(name string) string { return configuredTools[name] }

// ToolVariable is the variable that names a tool's program: RELATEX_ and the name in capitals, with
// "_" for "-" (RELATEX_RSVG_CONVERT), since a shell cannot export a name with a dash.
func ToolVariable(name string) string {
	return "RELATEX_" + strings.ReplaceAll(strings.ToUpper(name), "-", "_")
}

// Locate is Resolve with where it found the program: its RELATEX_<NAME> variable, then the
// configuration's "tools" section, then PATH. A variable or a configured path that names no
// program finds nothing: an explicit choice never falls back to another program silently.
func Locate(name string) (path, source string) {
	variable := ToolVariable(name)
	if explicit := os.Getenv(variable); explicit != "" {
		return Executable(explicit), variable
	}
	if configured := configuredTools[name]; configured != "" {
		return Executable(configured), "config"
	}
	program := name
	if file, renamed := programNames[name]; renamed {
		program = file
	}
	if path := Executable(program); path != "" {
		return path, "PATH"
	}
	return "", ""
}

// configuredTree is the TeX Live tree of RELATEX_ENGINE or the configured lualatex
// (TREE/bin/PLATFORM/lualatex), or "" when none is set or it lies outside a bin directory.
func configuredTree() string {
	if engine := os.Getenv("RELATEX_ENGINE"); engine != "" {
		if resolved := Executable(engine); resolved != "" {
			if tree := treeOfEngine(resolved); tree != "" {
				return tree
			}
		}
		return treeOfEngine(engine)
	}
	return treeOfEngine(configuredTools["lualatex"])
}

// treeOfEngine is TREE for TREE/bin/PLATFORM/lualatex (following symlinks such as tlmgr path add),
// or "" outside a bin directory.
func treeOfEngine(engine string) string {
	if engine == "" {
		return ""
	}
	if tree := directEngineTree(engine); tree != "" {
		return tree
	}
	if target, err := filepath.EvalSymlinks(engine); err == nil && target != engine {
		return directEngineTree(target)
	}
	return ""
}

func directEngineTree(engine string) string {
	bin := filepath.Dir(filepath.Dir(engine))
	if !strings.EqualFold(filepath.Base(bin), "bin") {
		return ""
	}
	return filepath.Dir(bin)
}

func siblingProgram(engine, name string) string {
	if sibling := Sibling(engine, name); IsExecutable(sibling) {
		return sibling
	}
	if target, err := filepath.EvalSymlinks(engine); err == nil && target != engine {
		if sibling := Sibling(target, name); IsExecutable(sibling) {
			return sibling
		}
	}
	return ""
}

func explicitTeXLiveProgram(name string) string {
	engine := os.Getenv("RELATEX_ENGINE")
	if engine == "" {
		engine = configuredTools["lualatex"]
	}
	if engine == "" {
		return ""
	}
	resolved := Executable(engine)
	if name == "lualatex" {
		if resolved != "" {
			return resolved
		}
		return engine
	}
	if resolved == "" {
		return ""
	}
	return siblingProgram(resolved, name)
}

// TeXLiveProgram resolves a TeX Live executable (lualatex, kpsewhich, vftovp): explicit engine
// (RELATEX_ENGINE or configured tools.lualatex) or its sibling (following symlinks), else
// TeXLiveBin, else PATH.
func TeXLiveProgram(name string) string {
	if path := explicitTeXLiveProgram(name); path != "" {
		return path
	}
	bin := TeXLiveBin(name)
	if IsExecutable(bin) {
		return bin
	}
	if path := Executable(name); path != "" {
		return path
	}
	return bin
}
