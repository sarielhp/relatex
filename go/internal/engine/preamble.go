package engine

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// collectorDirectory is where a run finds relatex's own files, beside the paper's.
const collectorDirectory = "_relatex_probe"

// PreambleRun is one LuaLaTeX run of a paper that its wrapper ends at \begin{document}: what `relatex macros` asks TeX.
type PreambleRun struct {
	Engine string
	// Resources is relatex's resource directory, whose tex/ holds the module the wrapper reads.
	Resources string
	// Modules are further directories of Resources whose files the run can read.
	Modules []string
	// Source is a copy of the paper, which the run may write into; Main the main file inside it.
	Source, Main string
	// Output is an empty directory for the wrapper, the log and the recorder file.
	Output string
	// Host, when given, is the author's own TeX search path.
	Host *Host
	// Wrapper is read before the main file; Environment adds to the run's.
	Wrapper     string
	Environment map[string]string
	Timeout     time.Duration
}

// PreambleResult is what such a run left.
type PreambleResult struct {
	Log, Recorder string
	TimedOut      bool
}

// Run runs it in the sandbox every build runs in. A TeX error does not stop it: the caller reads the log.
func (r PreambleRun) Run() (_ PreambleResult, err error) {
	defer stagefail.RecoverError(&err)
	doctor := texsandbox.Current(r.Engine)
	if !doctor.Ready() {
		fail(missingPrerequisites)
	}
	collector := filepath.Join(r.Source, collectorDirectory)
	if _, statErr := os.Lstat(collector); statErr == nil {
		fail("Collector directory collision")
	}
	for _, module := range append([]string{"tex"}, r.Modules...) {
		copyTree(filepath.Join(r.Resources, filepath.FromSlash(module)), collector)
	}
	job := JobName(r.Main)
	working := filepath.Join(r.Source, filepath.Dir(r.Main))
	check(mirrorIncludeDirectories(working, r.Output))
	wrapper := filepath.Join(r.Output, "inject.tex")
	check(os.WriteFile(wrapper, []byte(r.Wrapper+inputLine(filepath.Base(r.Main))), 0o644))
	environment := r.environment(doctor, collector)
	arguments := []string{doctor.Engine, "-fmt=lualatex", "-interaction=nonstopmode", "-no-shell-escape", "-recorder",
		"-jobname=" + job, "-output-directory=" + filepath.ToSlash(r.Output), filepath.ToSlash(wrapper)}
	wrapped := doctor.WrapWith(arguments, r.Source, r.Output, working, environment, r.Host.mounts())
	log := filepath.Join(r.Output, "preamble.log")
	stage := runCommand(wrapped, working, log, r.Timeout, environment)
	return PreambleResult{Log: log, Recorder: filepath.Join(r.Output, job+".fls"), TimedOut: stage.Timeout}, nil
}

// inputLine reads the main file. A %, # or ~ in its name is made an ordinary character for the reading of the name
// alone.
func inputLine(name string) string {
	if strings.ContainsAny(name, `\{}`) {
		fail("Main filename contains unsupported TeX input characters")
	}
	if strings.Contains(name, "^^") {
		fail("Main filename holds ^^, which TeX reads as another character: rename the file")
	}
	if !strings.ContainsAny(name, "%#~") {
		return "\\input{" + name + "}\n"
	}
	return "\\begingroup\\catcode37=12 \\catcode35=12 \\catcode126=12 \\edef\\next{\\endgroup\\noexpand\\input{" + name + "}}\\next\n"
}

func (r PreambleRun) environment(doctor *texsandbox.Doctor, collector string) map[string]string {
	scratch := filepath.Dir(r.Output)
	environment := map[string]string{"PATH": command.ToolPath(doctor.Engine), "TMPDIR": filepath.Join(scratch, "tmp"),
		"TEXINPUTS": r.Host.searchPath(collector), "LUAINPUTS": command.SearchList(collector, ""),
		"TEXFORMATS": filepath.Dir(doctor.FormatPath()), "TEXMFVAR": filepath.Join(scratch, "texmf-var"),
		"TEXMFCACHE": texsandbox.SeedFontCache(filepath.Join(scratch, "texmf-cache"), doctor)}
	maps.Copy(environment, r.Environment)
	check(os.MkdirAll(environment["TMPDIR"], 0o755))
	return texsandbox.WithGeneratedFonts(environment)
}
