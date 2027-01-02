package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/globalconfig"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/overload"
)

// UserConfig: the user's defaults for conversions, ~/.config/relatex/config.jsonc
// ($XDG_CONFIG_HOME aware), then a paper directory's own relatex/config.jsonc, each over the
// built-in defaults. Command-line flags override both. The files are JSON with // and /* */
// comments and trailing commas (JSONC); an unknown key or a wrong type stops the conversion
// with the file named, so a typo never silently changes a conversion.

const projectConfig = authordir.Config

// exportFormats is BundleExport::FORMATS.
var exportFormats = []string{"json", "json.gz", "html", "markdown", "typst", "typst-source", "pdf", "epub", "pdf-ua"}

// separateBuilds are the formats --all leaves out: each is a LuaLaTeX build of its own (the
// tagged PDF, decision 097), asked for by name.
var separateBuilds = []string{"pdf-ua"}

// configTemplate is UserConfig::TEMPLATE.
const configTemplate = `// relatex configuration. Global: ~/.config/relatex/config.jsonc; a paper directory's
// relatex/config.jsonc overrides it, and command-line flags override both.
{
  "main": {
    // Files never taken as the main .tex file: the preamble and preliminaries beside it.
    "ignore": ["prefix.tex", "prelim.tex"]
  },
  // Formats written by default: markdown, html, typst-source, typst, json, json.gz, pdf, epub, pdf-ua.
  // Explicit format flags such as --html or --format replace them.
  "formats": ["html", "epub", "markdown"],
  // The author's TeX in Markdown math (decision 064): true, false, or null for "with Markdown, HTML or EPUB".
  "author_math": null,
  // Where results go, relative to the directory relatex runs in: "." puts markdown/, html/, typst/ and
  // NAME.epub right there, and nothing else (relatex keeps its records in the project cache).
  "output": ".",
  // Build layers and the stage cache (for --resume and fast reruns): "cache" keeps them under
  // ~/.cache/relatex/p/, so the output holds only results; "output" keeps attempts in _work/,
  // the stage cache in _cache/stages/, and the full product in _product/ of an output directory
  // given with -o (never in the paper's own directory, which uses the cache).
  "work": "cache",
  // Parallel LaTeX builds.
  "jobs": 2,
  // Link the paper's own fonts in HTML and Markdown.
  "source_fonts": true,
  // Fold long derivations in the web page: of A = … ≤ … < … = B it shows A < B, and a click shows every step.
  "fold_steps": false,
  // In the web page a button opens a long formula on lines of its own, and a display wider than the window breaks into its steps.
  "open_formulas": false,
  // Your own macros that take a picture's description as an argument they do not print, each with the
  // number of that argument in the macro's definition (#2 is 2; an optional argument is #1): with
  // {"mypicture": 2}, \mypicture{file}{A red square.} describes its picture as "A red square."
  "description_macros": {},
  // The browser that verifies the HTML (--verify-browser). Without an endpoint relatex starts the
  // local Chromium; an endpoint is a remote Chrome's DevTools address, by IP, such as
  // "http://192.0.2.10:9223" (RELATEX_BROWSER_ENDPOINT overrides it). "sessions" caps the
  // concurrent pages (default 6 remote, half the processors locally); "token_file" names a file
  // holding a bearer token, for an endpoint that requires one (sent to ace_endpoint too).
  // "ace_endpoint" is DAISY Ace as a service (ace-http) for the development tools' EPUB checks,
  // such as "http://192.0.2.10:9223/ace" (RELATEX_ACE_ENDPOINT overrides it); without it, or
  // when the service fails, the local Ace runs.
  "browser": {"endpoint": null, "sessions": null, "token_file": null, "ace_endpoint": null},
  // Figure descriptions (relatex alt draft). "command" is the program that describes one figure:
  // a list, the program and its arguments; relatex appends the figure's file and passes the
  // prompt on its standard input. "uploads": true when it sends figures off this machine (each
  // paper then needs your approval once: relatex alt draft --allow-upload); false for a local
  // model. "model" is the name the drafts record (default: the first of "models").
  // "endpoint", "models" and "key_file" are the describing service's settings, handed to the
  // command as RELATEX_DESCRIBER_ENDPOINT, RELATEX_DESCRIBER_MODELS (comma-separated) and
  // RELATEX_DESCRIBER_KEY_FILE, for example "http://tqed:4000/v1/chat/completions",
  // ["lumen/qwen3.8-flash"] and "~/.config/auth/litellm_api_key". The API key stays in its own
  // file, yours alone (chmod 600), so this file can be shared; relatex checks that file's mode
  // and never reads it. Global file only: a paper's file may not set it.
  "alt_text": {"command": null, "uploads": true, "drawings_first": false, "model": null, "timeout_seconds": 120},
  // Math meanings (relatex math draft): the describing service's settings for math, the same keys
  // as alt_text. Each unset key falls back to alt_text's value; "models" defaults to the math model.
  // Global file only: a paper's file may not set it.
  "math_meanings": {},
  // Programs relatex starts, by path, when PATH and TeX Live's own directory do not find them
  // (on Windows "C:\\Users\\me\\mupdf\\mutool.exe": backslashes doubled). null finds the program
  // as usual; a path that names no program is missing, never replaced by another one. "verapdf" is the
  // PDF/UA validator (its launcher script, such as "/opt/verapdf/verapdf"); without it the PDF/UA-2 claim
  // is withdrawn. "ghostscript" is the gs that epstopdf runs. pdfinfo, qpdf and ghostscript run inside the
  // TeX sandbox, which then shows their install directory (/opt/x for /opt/x/bin/qpdf), read-only.
  // RELATEX_ENGINE, RELATEX_CHROMIUM and RELATEX_<NAME> (RELATEX_MUTOOL, RELATEX_VERAPDF,
  // RELATEX_RSVG_CONVERT, ...) override these; relatex doctor shows
  // where each program came from, and relatex doctor --fix-tools sets a path that names no program to the
  // installed one. Global file only: a paper's file may not set it.
  "tools": {"lualatex": null, "mutool": null, "qpdf": null, "pdfinfo": null, "pdftocairo": null, "pdftotext": null, "pdftoppm": null, "tesseract": null, "typst": null, "browser": null, "verapdf": null, "ghostscript": null, "rsvg-convert": null, "zstd": null, "fc-list": null, "bwrap": null},
  // The directory relatex keeps its caches in (the stage cache, the font-name database, the unpacked
  // resources). null is ~/.cache/relatex (%LOCALAPPDATA%\\relatex on Windows). RELATEX_CACHE_ROOT, then
  // XDG_CACHE_HOME (as XDG_CACHE_HOME/relatex), override it. Global file only.
  "cache": null,
  // The TeX Live tree, the directory holding bin/ and texmf-dist/. null is the tree of the lualatex in
  // "tools", else ~/.texlive (on Windows the tree of the lualatex on PATH, else the newest texlive\\YYYY).
  // RELATEX_TEXLIVE overrides it. Global file only.
  "texlive": null,
  // Stop when the computer is overloaded (Linux). When it is "enabled", relatex looks at the computer once a
  // second and before every program it starts, and stops, with an explanation and exit status 75, as soon as
  // the load average over the last minute is above "load_per_core" for each processor (2.5 on 20 processors:
  // above 50) or less than "free_memory_percent" of the memory is available. null leaves one of the two out.
  // It also does not start until both are fine again. Global file only.
  "overload_stop": {"enabled": false, "load_per_core": 2.5, "free_memory_percent": 12}
}
`

// configDefaults is UserConfig::DEFAULTS, in its order.
func configDefaults() ojson.Object {
	return ojson.Object{{"main", ojson.Object{{"ignore", []any{"prefix.tex", "prelim.tex"}}}}, {"formats", []any{"html", "epub", "markdown"}},
		{"author_math", nil}, {"output", "."}, {"work", "cache"}, {"jobs", int64(2)}, {"source_fonts", true}, {"fold_steps", false}, {"open_formulas", false}, {describerSetting, ojson.Object{}},
		{"browser", ojson.Object{{"endpoint", nil}, {"sessions", nil}, {"token_file", nil}, {"ace_endpoint", nil}}},
		{"alt_text", ojson.Object{{"command", nil}, {"uploads", true}, {"drawings_first", false}, {"model", nil}, {"timeout_seconds", int64(120)}}},
		{"math_meanings", ojson.Object{}},
		{"tools", toolDefaults()}, {"cache", nil}, {"texlive", nil}, {overload.Setting, overloadDefaults()}}
}

// globalConfigPath is UserConfig.global_path.
func globalConfigPath() string { return globalconfig.Path() }

func expandPath(path string) string { return globalconfig.ExpandPath(path) }

func stripComments(content string) string { return globalconfig.StripComments(content) }

// projectHeader opens a paper's relatex/config.jsonc.
const projectHeader = `// relatex settings for this paper. They override the global configuration
// (~/.config/relatex/config.jsonc), and command-line flags override both. Every setting below is
// commented out, so this file changes nothing: uncomment a setting to set it for this paper.
`

// globalComments open the global template's global-only settings, and globalKeys close them.
var (
	globalComments = []string{"// Figure descriptions", "// Math meanings", "// Programs relatex starts", "// The directory relatex keeps", "// The TeX Live tree", "// Stop when the computer is overloaded"}
	globalKeys     = []string{`"alt_text"`, `"math_meanings"`, `"tools"`, `"cache"`, `"texlive"`, `"overload_stop"`}
)

// projectTemplate is the global template with every setting commented out: a paper's file
// overrides the global one key by key, so a setting written out would hide the global value.
func projectTemplate() string {
	lines := strings.Split(configTemplate, "\n")
	var builder strings.Builder
	builder.WriteString(projectHeader)
	globalOnly := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		// alt_text, tools, cache and texlive belong to the global file only: their comments and lines are left out.
		globalOnly = globalOnly || slices.ContainsFunc(globalComments, func(prefix string) bool { return strings.HasPrefix(trimmed, prefix) })
		if globalOnly {
			globalOnly = !slices.ContainsFunc(globalKeys, func(prefix string) bool { return strings.HasPrefix(trimmed, prefix) })
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "//") && !strings.HasPrefix(line, " "):
			continue // the global template's own header
		case trimmed == "" || trimmed == "{" || trimmed == "}" && line == "}" || strings.HasPrefix(trimmed, "//"):
			builder.WriteString(line)
		default:
			indent := line[:len(line)-len(strings.TrimLeft(line, " "))]
			builder.WriteString(indent + "// " + trimmed)
		}
		builder.WriteString("\n")
	}
	return strings.TrimSuffix(builder.String(), "\n")
}

// writeTemplate writes a commented template; an existing file is never replaced.
func writeTemplate(path, template string) string {
	if _, err := os.Stat(path); err == nil {
		failRuntime("%s already exists", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		panic(systemCall(err))
	}
	if err := os.WriteFile(path, []byte(template), 0o644); err != nil {
		panic(systemCall(err))
	}
	return path
}

// loadConfig is UserConfig.load: the merged settings and the files they came from.
func loadConfig(directory string) (ojson.Object, []any) {
	files := []any{}
	candidates := []string{globalConfigPath()}
	if info, err := os.Stat(directory); directory != "" && err == nil && info.IsDir() {
		candidates = append(candidates, filepath.Join(directory, projectConfig))
	}
	settings := configDefaults()
	for _, path := range candidates {
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, path)
		values := readConfig(path)
		if path != candidates[0] {
			refuseProjectAltText(values, path)
			refuseProjectMathMeanings(values, path)
			refuseProjectTools(values, path)
			refuseProjectDirectories(values, path)
			refuseProjectOverload(values, path)
		}
		settings = mergeSettings(settings, values)
	}
	return settings, files
}

func readConfig(path string) ojson.Object {
	bytes, err := os.ReadFile(path)
	if err != nil {
		panic(systemCall(err))
	}
	value, err := ojson.Decode(strings.NewReader(stripComments(string(bytes))))
	if err != nil {
		failRuntime("%s: not valid JSONC (%s)", path, jsonMessage(err))
	}
	values, ok := value.(ojson.Object)
	if !ok {
		failRuntime("%s: the configuration must be a JSON object", path)
	}
	validateConfig(values, path)
	return values
}

// jsonMessage is the first line of a JSON parse error.
func jsonMessage(err error) string {
	text, _, _ := strings.Cut(strings.TrimPrefix(err.Error(), "decode json: "), "\n")
	return strings.TrimSpace(text)
}

var configChecks = []struct {
	name, expected string
	test           func(any) bool
}{
	{"formats", "a list of formats (" + strings.Join(exportFormats, ", ") + ")", func(value any) bool {
		list, ok := value.([]any)
		if !ok || len(list) == 0 {
			return false
		}
		for _, item := range list {
			text, isString := item.(string)
			if !isString || !slices.Contains(exportFormats, text) {
				return false
			}
		}
		return true
	}},
	{"author_math", "true, false or null", func(value any) bool { return value == true || value == false || value == nil }},
	{"output", "a directory name", func(value any) bool { text, ok := value.(string); return ok && text != "" }},
	{"work", `"cache" or "output"`, func(value any) bool { return value == "cache" || value == "output" }},
	{"jobs", "a number from 1 to 8", func(value any) bool { number, ok := value.(int64); return ok && number >= 1 && number <= 8 }},
	{"source_fonts", "true or false", func(value any) bool { return value == true || value == false }},
	{"fold_steps", "true or false", func(value any) bool { return value == true || value == false }},
	{"open_formulas", "true or false", func(value any) bool { return value == true || value == false }},
	{describerSetting, describerExpected, validDescriptionMacros},
}

func validateConfig(values ojson.Object, path string) {
	unknown := []string{}
	known := configDefaults()
	for _, pair := range values {
		if !known.Has(pair.Key()) {
			unknown = append(unknown, inspectString(pair.Key()))
		}
	}
	if len(unknown) > 0 {
		failRuntime("%s: unknown setting %s", path, strings.Join(unknown, ", "))
	}
	if values.Has("main") {
		validateMain(values.Get("main"), path)
	}
	if values.Has("browser") {
		validateBrowser(values.Get("browser"), path)
	}
	if values.Has("alt_text") {
		validateAltText(values.Get("alt_text"), path)
	}
	if values.Has("math_meanings") {
		validateMathMeanings(values.Get("math_meanings"), path)
	}
	if values.Has("tools") {
		validateTools(values.Get("tools"), path)
	}
	validateDirectory(values, path)
	if values.Has(overload.Setting) {
		validateOverload(values.Get(overload.Setting), path)
	}
	for _, pair := range values {
		for _, check := range configChecks {
			if check.name == pair.Key() && !check.test(pair.Value()) {
				failRuntime("%s: \"%s\" must be %s", path, check.name, check.expected)
			}
		}
	}
}

func validateMain(value any, path string) {
	main, ok := value.(ojson.Object)
	valid := ok
	for _, pair := range main {
		valid = valid && pair.Key() == "ignore"
	}
	if !valid {
		failRuntime("%s: \"main\" takes only \"ignore\"", path)
	}
	if !main.Has("ignore") {
		return
	}
	list, isList := main.Get("ignore").([]any)
	for _, item := range list {
		if _, isString := item.(string); !isString {
			isList = false
		}
	}
	if !isList {
		failRuntime("%s: \"main.ignore\" must be a list of file names", path)
	}
}

// mergeSettings is UserConfig.merge: nested objects merged, other values replaced.
func mergeSettings(base, override ojson.Object) ojson.Object {
	merged := append(ojson.Object{}, base...)
	for _, pair := range override {
		old, isObject := merged.Get(pair.Key()).(ojson.Object)
		if next, nested := pair.Value().(ojson.Object); isObject && nested {
			merged = merged.Set(pair.Key(), mergeSettings(old, next))
			continue
		}
		merged = merged.Set(pair.Key(), pair.Value())
	}
	return merged
}
