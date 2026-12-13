package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"slices"
	"sort"
	"strings"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/browser"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/pdfpaint"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// toolSpec is one program relatex starts: how it is found, the flag that prints its version, and
// how to install it on Linux and Windows.
type toolSpec struct {
	name, flag     string
	find           func(engine string) (path, source string)
	required       bool
	linux, windows string
}

// toolCheck is what doctor found for one tool.
type toolCheck struct {
	Name     string `json:"name"`
	Path     string `json:"path,omitempty"`
	Source   string `json:"source,omitempty"`
	Version  string `json:"version,omitempty"`
	Required bool   `json:"required"`
	Note     string `json:"note,omitempty"`
	Without  string `json:"without_it,omitempty"`
	Linux    string `json:"install_linux"`
	Windows  string `json:"install_windows"`
}

// doctorReport is relatex doctor's whole answer.
type doctorReport struct {
	Version     string            `json:"version"`
	Platform    string            `json:"platform"`
	Ready       bool              `json:"ready"`
	Tools       []toolCheck       `json:"tools"`
	TeXLive     string            `json:"texlive_root"`
	TeXInstall  string            `json:"install_tex,omitempty"`
	Missing     []string          `json:"missing_tex_files"`
	Sandbox     string            `json:"sandbox"`
	Directories map[string]string `json:"directories"`
	Notes       []string          `json:"platform_notes,omitempty"`
	Fixed       []string          `json:"fixed_tools,omitempty"`
}

const (
	texLiveLinux   = "TeX Live from https://tug.org/texlive/ (install-tl), or RELATEX_TEXLIVE / RELATEX_ENGINE"
	texLiveWindows = "TeX Live from https://tug.org/texlive/windows.html (install-tl-windows.exe), or RELATEX_TEXLIVE"
	popplerWindows = "scoop install poppler"
)

func doctorTools(d linuxDistro) []toolSpec {
	tex := d.texLive()
	poppler := d.packages("poppler-utils", "poppler-utils", "poppler")
	return []toolSpec{
		{"lualatex", "--version", findEngine, true, tex, texLiveWindows},
		{"kpsewhich", "--version", beside("kpsewhich"), true, tex, texLiveWindows},
		{"luaotfload-tool", "--version", beside("luaotfload-tool"), true, tex, texLiveWindows},
		{"biber", "--version", beside("biber"), false, d.biber(), texLiveWindows},
		{"bibtex", "--version", beside("bibtex"), false, tex, texLiveWindows},
		{"makeindex", "", beside("makeindex"), false, tex, texLiveWindows},
		{"epstopdf", "--version", beside("epstopdf"), false, tex, texLiveWindows},
		{"vftovp", "--version", findVFtoVP, true, tex, texLiveWindows},
		{"mutool", "-v", resolved("mutool"), true, d.mupdf(),
			"scoop install mupdf (MuPDF " + pinnedMuPDF() + ")"},
		{"qpdf", "--version", resolved("qpdf"), true, d.commonPackage("qpdf"), "scoop install qpdf"},
		{"pdfinfo", "-v", resolved("pdfinfo"), true, poppler, popplerWindows},
		{"pdftocairo", "-v", resolved("pdftocairo"), true, poppler, popplerWindows},
		{"pdftotext", "-v", resolved("pdftotext"), true, poppler, popplerWindows},
		{"pdftoppm", "-v", resolved("pdftoppm"), true, poppler, popplerWindows},
		{"typst", "--version", resolved("typst"), false, d.typst(), "scoop install typst"},
		{"browser", "", findBrowser, false, d.browser(),
			"Microsoft Edge (part of Windows), or RELATEX_CHROMIUM"},
		{"verapdf", "--version", resolved("verapdf"), false, d.veraPDF(), "https://verapdf.org/software/"},
		{"zstd", "--version", resolved("zstd"), false, d.commonPackage("zstd"), "scoop install zstd"},
		{"rsvg-convert", "--version", resolved("rsvg-convert"), false, d.packages("librsvg2-bin", "librsvg2-tools", "librsvg"), "scoop install rsvg-convert"},
		{"tesseract", "--version", resolved("tesseract"), false, d.ocr(), "scoop install tesseract"},
		{"mktextfm", "", beside("mktextfm"), false, tex, texLiveWindows},
		{"mf", "--version", findMetafont, false, tex, texLiveWindows},
	}
}

// doctorEffects is, for a program a conversion can do without, what it loses without it.
var doctorEffects = map[string]string{
	"biber":        "papers whose biblatex uses the biber backend (the default) cannot build their bibliography",
	"bibtex":       "papers with \\bibliography or biblatex backend=bibtex cannot build their bibliography",
	"makeindex":    "papers with an index (\\printindex) get no index entries",
	"epstopdf":     "EPS figures are not converted and their drawings are missing",
	"ghostscript":  "EPS figures are not converted (epstopdf runs Ghostscript) and their drawings are missing",
	"typst":        "no Typst output and no Typst check of the bibliography",
	"browser":      "no browser rendering of the HTML (screenshots, MathML checks)",
	"verapdf":      "no PDF/UA validation of the tagged PDF",
	"zstd":         "stage caches stay uncompressed (larger on disk)",
	"rsvg-convert": "the check that a redrawn SVG figure matches its source reports a render failure instead of a verdict",
	"tesseract":    "no OCR of text inside bitmap figures or drawn as pen strokes; their alt-text drafts rest on the picture alone",
	"mktextfm":     "fonts with no ready TFM metrics (Metafont fonts) cannot be generated and the build fails on them",
	"mf":           "Metafont fonts cannot be generated (mktextfm needs it)",
	"fc-list":      "installed system fonts are not found; papers that load them by name (fontspec) fall back to TeX Live fonts",
}

// findMetafont is Metafont beside the engine: mf, else the windowless mf-nowin TeX Live ships.
func findMetafont(engine string) (string, string) {
	if path, source := beside("mf")(engine); path != "" {
		return path, source
	}
	return beside("mf-nowin")(engine)
}

// extraTools are the programs only some platforms have: fontconfig on Unix (Windows scans its font folders),
// and Ghostscript as a program of its own (on Windows epstopdf runs TeX Live's).
func extraTools(d linuxDistro) []toolSpec {
	if runtime.GOOS == "windows" {
		return nil
	}
	return []toolSpec{{"ghostscript", "--version", resolved("ghostscript"), false, d.commonPackage("ghostscript"), ""},
		{"fc-list", "--version", resolved("fc-list"), false, d.commonPackage("fontconfig"), ""}}
}

// doctorSpec is relatex doctor: every program relatex starts, with its path, version and where it was
// found (a RELATEX_* variable, TeX Live, beside the engine or PATH), and how to install a missing
// one; then the TeX files, the sandbox and the directories relatex uses. It exits 1 when a
// required program is missing. With a paper it checks that paper's TeX files instead.
func doctorSpec(root string) commandSpec {
	asJSON, withTlmgr, fix, main := false, false, false, ""
	options := []clihelp.Option{
		switchFlag("--json", "Print the JSON form instead of the text form", func() { asJSON = true }),
		switchFlag("--tlmgr", "With a paper: ask tlmgr (slow, needs the network) which TeX Live package has each missing file",
			func() { withTlmgr = true }),
		switchFlag(fixToolsFlag, "Set each configured tool path that names no program to the installed one (the old file is kept beside it)",
			func() { fix = true }),
		textFlag("--main <file>", "With a paper: the main .tex file, a path inside the paper", &main),
	}
	return commandSpec{name: "doctor", description: "List the programs relatex starts and how to install a missing one; check a paper's TeX files",
		long: "Lists the programs relatex starts (path, version, where it was found, how to install a missing one).\n" +
			"With a paper (a .tex file, a directory or a ZIP, as convert takes) it instead reads the main file and the files it\n" +
			"inputs and looks up the document class, packages, themes, TikZ libraries and bibliography styles they name\n" +
			"(unless the paper has them itself) with kpsewhich, lists the missing ones with how to install them, and says\n" +
			"whether the bibliography needs biber or BibTeX and whether it is installed. It is not complete by design:\n" +
			"packages that other packages load are not followed, so a TeX Live without them can still fail later.\n" +
			"--fix-tools rewrites the global configuration's \"tools\" paths that name no program to the program found\n" +
			"without them (on PATH), keeping the old file as config.jsonc.bak-DATE.\n" +
			"Exits 1 when something is missing.",
		usage: Name + " doctor [PAPER] [--json] [--fix-tools] [--tlmgr] [--main FILE]", options: options, args: clihelp.MaximumNArgs(1),
		run: func(words []string) ojson.Object {
			if len(words) == 1 && fix {
				fail("--fix-tools takes no paper: relatex doctor --fix-tools")
			}
			if len(words) == 1 {
				doctorPaper(words[0], main, withTlmgr, asJSON)
			}
			if withTlmgr || main != "" {
				fail("--tlmgr and --main need a paper: relatex doctor PAPER")
			}
			return doctor(root, asJSON, fix)
		}}
}

func doctor(root string, asJSON, fix bool) ojson.Object {
	fixed := []string(nil)
	if fix {
		fixed = fixTools()
	}
	report := diagnose(root, hostDistro())
	report.Fixed = fixed
	status := 0
	if !report.Ready {
		status = 1
	}
	if asJSON {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			failRuntime("%v", err)
		}
		panic(&exitRequest{stdout: string(data) + "\n", status: status})
	}
	panic(&exitRequest{stdout: report.render(doctorStyleForOutput()), status: status})
}

func diagnose(root string, d linuxDistro) doctorReport {
	report := doctorReport{Version: version(root), Platform: runtime.GOOS + "/" + runtime.GOARCH, Ready: true,
		TeXLive: command.TeXLiveRoot(), Sandbox: sandboxMode(), Directories: doctorDirectories(),
		Notes: platformNotes()}
	engine, _ := findEngine("")
	for _, spec := range append(doctorTools(d), extraTools(d)...) {
		check := spec.check(engine)
		report.Ready = report.Ready && (check.Path != "" || !check.Required)
		report.Tools = append(report.Tools, check)
	}
	if runtime.GOOS != "windows" {
		check := toolSpec{"bwrap", "--version", resolved("bwrap"), true, d.commonPackage("bubblewrap"), ""}.check(engine)
		report.Ready = report.Ready && check.Path != ""
		report.Tools = append(report.Tools, check)
	}
	report.Missing = missingTeXFiles(engine)
	if d != "" && engine != "" && len(report.Missing) > 0 {
		report.TeXInstall = d.texLive()
	}
	report.Ready = report.Ready && len(report.Missing) == 0
	return report
}

func (spec toolSpec) check(engine string) toolCheck {
	check := toolCheck{Name: spec.name, Required: spec.required, Linux: spec.linux, Windows: spec.windows,
		Without: doctorEffects[spec.name]}
	check.Path, check.Source = spec.find(engine)
	if check.Path == "" {
		if check.Source != "" {
			check.Note = check.Source + " names no program here"
			if check.Source == "config" {
				check.Note = brokenToolNote(spec.name)
			}
		}
		return check
	}
	if spec.flag != "" {
		if line := texsandbox.FirstLine(check.Path, spec.flag); line != nil {
			check.Version = *line
		}
	}
	if spec.name == "mutool" && !pdfpaint.SupportedVersion(check.Version) {
		check.Note = "relatex needs MuPDF " + pinnedMuPDF() + "x; another release series changes figures and tables"
	}
	return check
}

func pinnedMuPDF() string { return strings.TrimPrefix(pdfpaint.ToolSeries, "mutool version ") }

// findEngine is papersource.DefaultEngine, with where it found the engine.
func findEngine(string) (string, string) {
	if engine := os.Getenv("RELATEX_ENGINE"); engine != "" {
		return command.Executable(engine), "RELATEX_ENGINE"
	}
	if engine := command.ConfiguredTool("lualatex"); engine != "" {
		return command.Executable(engine), "config"
	}
	if engine := command.TeXLiveBin("lualatex"); command.IsExecutable(engine) {
		return engine, "TeX Live"
	}
	return command.Executable("lualatex"), "PATH"
}

// beside is a TeX Live program relatex starts from the engine's own directory.
func beside(name string) func(string) (string, string) {
	return func(engine string) (string, string) {
		if engine == "" {
			return "", ""
		}
		if path := command.Sibling(engine, name); command.IsExecutable(path) {
			return path, "beside lualatex"
		}
		return "", ""
	}
}

func findVFtoVP(string) (string, string) {
	if path := command.Executable("vftovp"); path != "" {
		return path, "PATH"
	}
	if path := command.TeXLiveBin("vftovp"); command.IsExecutable(path) {
		return path, "TeX Live"
	}
	return "", ""
}

// resolved is command.Resolve: RELATEX_<NAME>, else the configuration's "tools" path, else PATH.
func resolved(name string) func(string) (string, string) {
	return func(string) (string, string) { return command.Locate(name) }
}

func onPath(name string) func(string) (string, string) {
	return func(string) (string, string) {
		if path := command.Executable(name); path != "" {
			return path, "PATH"
		}
		return "", ""
	}
}

func findBrowser(string) (string, string) {
	if source := browser.RemoteSource(); source != "" {
		return "remote browser", source
	}
	if path := os.Getenv("RELATEX_CHROMIUM"); path != "" {
		return command.Executable(path), "RELATEX_CHROMIUM"
	}
	if path := command.ConfiguredTool("browser"); path != "" {
		return command.Executable(path), "config"
	}
	if path := browser.DefaultBrowser(); command.IsExecutable(path) {
		return path, "default"
	}
	return "", ""
}

// missingTeXFiles are the TeX files relatex needs that kpsewhich does not find once (all of them
// without an engine).
func missingTeXFiles(engine string) (missing []string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if _, ok := anyFailureMessage(recovered); !ok {
				panic(recovered)
			}
			missing = []string{"(the TeX installation cannot be inspected)"}
		}
	}()
	if engine == "" {
		return []string{"(no lualatex)"}
	}
	for name, value := range requireMap(texsandbox.Current(engine).Report["files"]) {
		if value == nil {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	return missing
}

func sandboxMode() string {
	if texsandbox.Sandboxed {
		return "bubblewrap: TeX sees the source, its output and the TeX tree only"
	}
	return "none: TeX runs with its own file limits only (openin_any=p, openout_any=p)"
}

func doctorDirectories() map[string]string {
	return map[string]string{"cache": command.CacheRoot(), "temporary": doctorTemporaryRoot(), "config": globalConfigPath()}
}

// doctorTemporaryRoot is the temporary directory relatex uses: RELATEX_TMP_ROOT when set, else a
// TMPDIR the caller chose (not the system /tmp or /var/tmp, which relatex replaces at start-up),
// else its own temporary root, else the system temporary directory.
func doctorTemporaryRoot() string {
	if root := os.Getenv("RELATEX_TMP_ROOT"); strings.TrimSpace(root) != "" {
		return root
	}
	if directory := os.Getenv("TMPDIR"); directory != "" {
		switch strings.TrimRight(directory, "/") {
		case "", "/tmp", "/var/tmp":
		default:
			return directory
		}
	}
	if temporary, ok := command.TempRoot(); ok && temporary != "" {
		return temporary
	}
	return os.TempDir()
}

// doctorStyle is how the text form is drawn: colour on a terminal, wrapped to width columns.
// The zero style is the old plain, unwrapped text that pipes, scripts and tests read.
type doctorStyle struct {
	colour bool
	width  int
}

const (
	programsIndent = 28
	keyIndent      = 10
	paperIndent    = 36
)

// paint colours text when the style asks for it.
func (s doctorStyle) paint(text, code string) string { return paint(text, code, s.colour) }

// wrap puts text after prefix, later lines under cont, when there is a width to wrap to.
func (s doctorStyle) wrap(prefix, cont, text string) string {
	if s.width > 0 {
		return wrapHanging(prefix, cont, text, s.width)
	}
	return prefix + text
}

// doctorStyleForOutput reads the terminal behind the command's stdout.
func doctorStyleForOutput() doctorStyle {
	return doctorStyle{colour: colourfulOut(terminalOutput), width: terminalWidth(terminalOutput)}
}

// text is the report as doctor prints it on a pipe: plain and unwrapped.
func (r doctorReport) text() string { return r.render(doctorStyle{}) }

// render is the report as doctor prints it.
func (r doctorReport) render(style doctorStyle) string {
	var out strings.Builder
	out.WriteString(style.paint("relatex "+r.Version+" ("+r.Platform+")", "1") + "\n\n")
	if len(r.Fixed) > 0 {
		out.WriteString(style.paint("Fixed tools", "1") + "\n")
		for _, line := range r.Fixed {
			out.WriteString(wrapParagraph(line, style.width) + "\n")
		}
		out.WriteString("\n")
	}
	out.WriteString(style.paint("Programs", "1") + "\n")
	for _, check := range r.Tools {
		out.WriteString(check.render(style))
	}
	out.WriteString("\n")
	writeKeyRow(&out, style, "TeX Live", r.TeXLive)
	if len(r.Missing) > 0 {
		writeKeyLine(&out, style, style.paint("missing TeX files: "+strings.Join(r.Missing, ", "), "33"))
	}
	if r.TeXInstall != "" {
		writeKeyLine(&out, style, style.paint("install: "+r.TeXInstall, "2"))
	}
	writeKeyRow(&out, style, "Sandbox", r.Sandbox)
	for _, name := range []string{"cache", "temporary", "config"} {
		writeKeyRow(&out, style, strings.ToUpper(name[:1])+name[1:], r.Directories[name])
	}
	for _, note := range r.Notes {
		out.WriteString(wrapParagraph(note, style.width) + "\n")
	}
	out.WriteString(r.accessibility(style))
	if r.fixable() {
		out.WriteString("\n" + style.paint("Configured tool paths name no program: run relatex doctor "+fixToolsFlag+" to use the installed ones.", "33") + "\n")
	}
	if r.Ready {
		out.WriteString("\n" + style.paint("Ready.", "1;32") + "\n")
	} else {
		out.WriteString("\n" + style.paint("Not ready: install the missing required programs above.", "1;31") + "\n")
	}
	return out.String()
}

// fixable is whether a configured tool path names no program and another is installed.
func (r doctorReport) fixable() bool {
	return slices.ContainsFunc(r.Tools, func(check toolCheck) bool { return strings.Contains(check.Note, fixToolsFlag) })
}

// writeKeyRow is a labelled value under the key column.
func writeKeyRow(out *strings.Builder, style doctorStyle, label, value string) {
	prefix := style.paint(fmt.Sprintf("%-9s", label), "36") + " "
	out.WriteString(style.wrap(prefix, strings.Repeat(" ", keyIndent), value) + "\n")
}

// writeKeyLine is an indented note under the key column.
func writeKeyLine(out *strings.Builder, style doctorStyle, text string) {
	prefix := strings.Repeat(" ", 2)
	out.WriteString(style.wrap(prefix, strings.Repeat(" ", keyIndent), text) + "\n")
}

// accessibility lists the programs the --accessible claims and checks rest on, right above the
// verdict.
func (r doctorReport) accessibility(style doctorStyle) string {
	var out strings.Builder
	out.WriteString("\n" + style.paint("Accessibility", "1") + "\n")
	cont := strings.Repeat(" ", programsIndent)
	type claim struct {
		name, needs string
		required    bool
	}
	claims := []claim{
		{"browser", "HTML WCAG 2.2 AA and EPUB Accessibility 1.1 claims", true},
		{"verapdf", "PDF/UA-2 Tagged PDF claim", true},
		{"tesseract", "optional: OCR of text in rasterized figures or drawn as strokes", false},
	}
	for _, claim := range claims {
		check := r.tool(claim.name)
		status, code := "ok", "32"
		if check.Path == "" {
			status, code = "missing", "33"
			if claim.required {
				code = "1;31"
			}
		}
		prefix := "  " + style.paint(fmt.Sprintf("%-8s", status), code) + " " + fmt.Sprintf("%-16s", claim.name) + " "
		out.WriteString(style.wrap(prefix, cont, claim.needs) + "\n")
		if check.Path == "" {
			hint := check.Linux
			if runtime.GOOS == "windows" {
				hint = check.Windows
			}
			if hint != "" {
				out.WriteString(style.wrap(cont, cont, style.paint("install: "+hint, "2")) + "\n")
			}
		}
	}
	out.WriteString(style.wrap("  ", "  ", r.accessibilitySummary(style)) + "\n")
	return out.String()
}

// accessibilitySummary is the one line on what the accessibility probes allow.
func (r doctorReport) accessibilitySummary(style doctorStyle) string {
	missing := []string{}
	if r.tool("browser").Path == "" {
		missing = append(missing, "HTML WCAG 2.2 AA and EPUB Accessibility 1.1 (browser)")
	}
	if r.tool("verapdf").Path == "" {
		missing = append(missing, "PDF/UA-2 (verapdf)")
	}
	if len(missing) == 0 {
		line := "All accessibility claims available (WCAG 2.2 AA, EPUB 1.1, PDF/UA-2)."
		if r.tool("tesseract").Path == "" {
			line += " OCR is unavailable."
		}
		return style.paint(line, "32")
	}
	return style.paint("Accessibility claims unavailable: "+strings.Join(missing, ", ")+".", "33")
}

// tool is one program's check by name.
func (r doctorReport) tool(name string) toolCheck {
	for _, check := range r.Tools {
		if check.Name == name {
			return check
		}
	}
	return toolCheck{Name: name}
}

// text is one program as doctor prints it on a pipe.
func (c toolCheck) text() string { return c.render(doctorStyle{}) }

// render is one program as doctor prints it.
func (c toolCheck) render(style doctorStyle) string {
	var out strings.Builder
	status, code := "ok", "32"
	if c.Path == "" {
		status, code = "optional", "33"
		if c.Required {
			status, code = "MISSING", "1;31"
		}
	}
	prefix := "  " + style.paint(fmt.Sprintf("%-8s", status), code) + " " + fmt.Sprintf("%-16s", c.Name) + " "
	cont := strings.Repeat(" ", programsIndent)
	if c.Path == "" {
		hint := c.Linux
		if runtime.GOOS == "windows" {
			hint = c.Windows
		}
		out.WriteString(style.wrap(prefix, cont, style.paint("install: "+hint, "2")) + "\n")
		if c.Without != "" {
			out.WriteString(style.wrap(cont, cont, "without it: "+c.Without) + "\n")
		}
		if c.Note != "" {
			out.WriteString(style.wrap(cont, cont, style.paint("note: "+c.Note, "2")) + "\n")
		}
		return out.String()
	}
	out.WriteString(style.wrap(prefix, cont, c.Path+" ("+c.Source+")") + "\n")
	if c.Version != "" {
		out.WriteString(style.wrap(cont, cont, style.paint(c.Version, "2")) + "\n")
	}
	if c.Note != "" {
		out.WriteString(style.wrap(cont, cont, style.paint("note: "+c.Note, "2")) + "\n")
	}
	return out.String()
}
