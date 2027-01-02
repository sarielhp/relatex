package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/engine"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/input"
	"github.com/sarielhp/relatex/internal/macroreport"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/papersource"
)

// macrosLong is the help of relatex macros.
const macrosLong = "Lists every macro the author defines in the paper's own files: its parameters and body, where it is " +
	"defined and by which command, how often the text and other macros use it, and how hard it would be to replace by what " +
	"it stands for (plain, optional, conditional, assigns, defines, reads ahead, catcodes). First come the numbers, then the " +
	"macros worth acting on: unused, defined twice, replacing a standard command, depending on a switch. Macros of class and " +
	"style files that travel with the paper are listed apart; those of the TeX tree's packages are not listed.\n" +
	"LaTeX runs once, up to \\begin{document}, and says what is defined there; the source gives the places and counts the " +
	"uses, including those in the bibliography. A use is a place that names the macro, not the times TeX runs it. " +
	"Nothing is written into the paper's directory."

// preambleLimit bounds the run up to \begin{document}.
const preambleLimit = 5 * time.Minute

type macrosRequest struct {
	main, engine string
	asJSON       bool
}

// macrosSpec is relatex macros.
func macrosSpec(root string) commandSpec {
	request := macrosRequest{engine: papersource.DefaultEngine()}
	options := []clihelp.Option{
		textFlag("--main <file>", "The main .tex file, a path inside the paper", &request.main),
		textFlag("--engine <path>", "The lualatex to run (default RELATEX_ENGINE, else ~/.texlive's, else lualatex on PATH)", &request.engine),
		switchFlag("--json", "Print everything as JSON", func() { request.asJSON = true }),
	}
	return commandSpec{name: "macros", description: "List the macros the author defines, where, how often used and how hard to remove",
		long: macrosLong, usage: Name + " macros [TEX_FILE_OR_ZIP_OR_DIRECTORY] [options]", options: options,
		args: clihelp.MaximumNArgs(1), run: func(words []string) ojson.Object { return macrosCommand(root, words, request) }}
}

func macrosCommand(root string, words []string, request macrosRequest) ojson.Object {
	paper := "."
	if len(words) == 1 {
		paper = words[0]
	}
	options := &convertOptions{}
	if request.main != "" {
		options.main = new(request.main)
	}
	paper = texFileInput(paper, options)
	report := readMacros(root, paper, strVal(options.main), request.engine)
	out := report.Text()
	if request.asJSON {
		data, err := json.MarshalIndent(struct {
			Summary macroreport.Summary `json:"summary"`
			macroreport.Report
		}{report.Summary(), report}, "", "  ")
		if err != nil {
			failRuntime("%v", err)
		}
		out = string(data) + "\n"
	}
	panic(&exitRequest{stdout: out})
}

// mainIgnored are the files the configuration says are never the main one; nil for the default ones.
func mainIgnored(paper string) []string {
	settings, _ := loadConfig(paper)
	section, _ := settings.Get("main").(ojson.Object)
	if section.Get("ignore") == nil {
		return input.Companions
	}
	return textList(section.Get("ignore"))
}

// refuseScratchInside stops, before anything is made, a run whose scratch folder would lie in the paper's folder.
func refuseScratchInside(paper string) {
	info, err := os.Stat(paper)
	if err != nil || !info.IsDir() {
		return
	}
	scratch := expandPath(projectScratch(paper))
	if fspath.Within(realpath(paper), resolvedSoFar(scratch)) {
		fail(fmt.Sprintf("The scratch folder %s lies inside the paper %s, into which nothing is written: set "+
			"RELATEX_PROJECTS_DIR (or RELATEX_CACHE_ROOT) to a folder outside it", scratch, realpath(paper)))
	}
}

// resolvedSoFar is a path with the links of its existing part followed.
func resolvedSoFar(path string) string {
	if resolved, err := fspath.Real(path); err == nil {
		return resolved
	}
	if parent := filepath.Dir(path); parent != path {
		return filepath.Join(resolvedSoFar(parent), filepath.Base(path))
	}
	return path
}

// readMacros runs LaTeX on a copy of the paper up to \begin{document} and joins what it says with the source.
func readMacros(root, paper, main, engineName string) macroreport.Report {
	asked := askMacros(root, paper, main, engineName, false, nil)
	defer asked.discard()
	report := macroreport.Read(asked.project, asked.truth)
	if len(asked.errors) > 0 {
		report.Notes = append(report.Notes, fmt.Sprintf("LaTeX reported %s before \\begin{document}; the first: %s",
			countText(len(asked.errors), "error"), asked.errors[0]))
	}
	return report
}

// askedMacros is a copy of a paper and what LaTeX said of its macros.
type askedMacros struct {
	work            string // a scratch directory of its own
	archive         string // the copy, as the engine stage takes it
	host            *engine.Host
	project         macroreport.Project
	truth           macroreport.Truth
	errors          []string
	oldBibliography bool // the builds leave out the paper's JOB.bbl, and so does the copy
}

func (a askedMacros) discard() { _ = os.RemoveAll(a.work) }

// askMacros copies the paper and runs LaTeX on it up to \begin{document}; commands says to ask also how many arguments
// each command the paper uses reads.
func askMacros(root, paper, main, engineName string, commands bool, host *engine.Host) askedMacros {
	refuseScratchInside(paper)
	scratch := workspaceRoot(filepath.Join(projectScratch(paper), "macros-work"))
	work, err := os.MkdirTemp(scratch, "run-*")
	if err != nil {
		panic(systemCall(err))
	}
	done := false
	defer func() {
		if !done {
			_ = os.RemoveAll(work)
		}
	}()
	archive := input.Capture(paper, work, main, []string{scratch}, mainIgnored(paper))
	source := filepath.Join(archive.Directory, "files")
	selected, _ := archive.Manifest["main"].(string)
	project := macroreport.Project{Directory: source, Main: selected}
	output := filepath.Join(work, "output")
	if err = os.MkdirAll(output, 0o755); err != nil {
		panic(systemCall(err))
	}
	names := filepath.Join(output, "names.txt")
	if err = os.WriteFile(names, []byte(strings.Join(macroreport.Names(project), "\n")+"\n"), 0o644); err != nil {
		panic(systemCall(err))
	}
	dump := filepath.Join(output, "macros.json")
	author := paper
	if info, missing := os.Stat(paper); missing == nil && !info.IsDir() {
		author = "."
	}
	environment := map[string]string{"RELATEX_MACROS_OUT": filepath.ToSlash(dump), "RELATEX_MACROS_NAMES": filepath.ToSlash(names)}
	if commands {
		used := filepath.Join(output, "commands.txt")
		if err = os.WriteFile(used, []byte(strings.Join(macroreport.Commands(project), "\n")+"\n"), 0o644); err != nil {
			panic(systemCall(err))
		}
		environment["RELATEX_MACROS_COMMANDS"] = filepath.ToSlash(used)
	}
	// The run may write beside the paper: it gets a copy of its own.
	ran := filepath.Join(work, "ran")
	if err = os.CopyFS(ran, os.DirFS(source)); err != nil {
		panic(systemCall(err))
	}
	environment["RELATEX_MACROS_SOURCE"] = filepath.ToSlash(ran)
	if host == nil {
		search := os.Getenv("TEXINPUTS")
		if commands {
			search = searchInCopy(search, author)
		}
		host = engine.SearchHost(search, realpath(author))
	}
	run, err := engine.PreambleRun{Engine: engineName, Resources: root, Source: ran, Main: selected, Output: output,
		Host: host, Modules: []string{"extensions/macros"}, Wrapper: "\\input{relatex-macros.sty}\n", Timeout: preambleLimit,
		Environment: environment}.Run()
	if err != nil {
		panic(err)
	}
	errors := texErrors(run.Log)
	truth, err := macroreport.ReadTruth(dump)
	if err != nil {
		failRuntime("LaTeX did not reach \\begin{document}: %s", preambleFailure(run, errors))
	}
	project.Read, project.Tree = macroreport.RecordedFiles(run.Recorder, ran, filepath.Join(ran, filepath.Dir(selected)))
	project.Ran = ran
	done = true
	return askedMacros{work: work, archive: archive.Directory, host: host, project: project, truth: truth, errors: errors}
}

// texError is a TeX error or a Lua one, whose first line names the file and line.
var texError = regexp.MustCompile(`(?m)^! .*$|^.*\.lua:[0-9]+: .*$`)

func texErrors(log string) []string {
	data, err := os.ReadFile(log)
	if err != nil {
		return nil
	}
	return texError.FindAllString(strings.ToValidUTF8(string(data), "?"), -1)
}

func preambleFailure(run engine.PreambleResult, errors []string) string {
	switch {
	case run.TimedOut:
		return "it ran out of time"
	case len(errors) > 0:
		return strings.TrimPrefix(errors[0], "! ")
	}
	return "its log holds no error"
}
