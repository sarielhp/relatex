package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/assets"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// mostPasses is how many LaTeX passes a build may take to settle.
const mostPasses = 5

var (
	// rerunRequest is LaTeX asking for another pass: a build that still asks after its last pass did
	// not converge. undefinedReferences is a reference or citation left undefined, which a draft keeps
	// on every pass once its aux files are stable: the build converged, and the conversion reports the
	// reference (reference.unresolved) instead of failing. logErrors is PaperBuilds::LOG_ERRORS.
	rerunRequest        = regexp.MustCompile(`(?i)Rerun to get|Please rerun|rerun LaTeX`)
	undefinedReferences = regexp.MustCompile(`(?i)undefined references|Citation .*undefined|Reference .*undefined`)
	logErrors           = regexp.MustCompile(`^!|^l\.[0-9]+|^relatex: unsupported graphic:`)
	// convergence is PaperCheck::CONVERGENCE: the files whose stability ends the passes. JOB.spl is
	// elsarticle's \biboptions, written by one pass and read by the class on the next (papers5/1359:
	// sort&compress).
	convergence = regexp.MustCompile(`\.(?:aux|toc|out|lof|lot|bcf|run\.xml|nav|snm|spl)\z`)
	// stale is PaperCheck::STALE: products of the author's own builds, set aside before ours.
	stale = artifacts.AuthorBuildProducts
)

// build is PaperBuilds::Build. working is TeX's working directory: the main file's directory in
// the source, as `cd sub && lualatex main.tex` would build a main file in a subdirectory.
type build struct {
	strategy, source, output, collector, job, working string
}

// variant is SourceProbe#variant: one build, its diagnosis and the earlier passes' streams
// pruned; a failure of the build is its result.
func (p *Probe) variant(strategy string) (result BuildResult) {
	defer failedBuild(&result)
	if command.Stopping() {
		fail("Interrupted")
	}
	b := p.prepareVariant(strategy)
	if p.seed != nil {
		p.seed.apply(b.output)
		// Processor output from an older seed must yield to the shipped JOB.bbl.
		if shippedBibliography(b) {
			check(removeIfPresent(filepath.Join(b.output, b.job+".bbl")))
		}
	}
	command.Trace("engine: " + strategy + " prepared")
	stages := p.compileVariant(b)
	command.Trace("engine: " + strategy + " compiled")
	result = p.diagnose(b, stages)
	command.Trace("engine: " + strategy + " diagnosed")
	pruneStreams(b, len(stages))
	state := "failed"
	if result.Compiled {
		state = "compiled"
	}
	if (state == "compiled" && !Quiet) || (state != "compiled" && !QuietFailures) {
		fmt.Fprintf(os.Stderr, "%s: %s\n", strategy, state)
	}
	return result
}

// prepareVariant is PaperBuilds#prepare_variant: the working copy with the collector, the
// author's stale products set aside, the wrapper and the working inventory.
func (p *Probe) prepareVariant(strategy string) build {
	source := filepath.Join(p.Directory, strategy, "working")
	output := filepath.Join(p.Directory, strategy, "output")
	check(os.MkdirAll(output, 0o755))
	copyTree(filepath.Join(p.Directory, "input", "files"), source)
	if hasShim(p.compatibility, "inputenc") {
		p.recordReencoded(reencodeLegacyInput(source))
	}
	collector := filepath.Join(source, "_relatex_probe")
	if _, err := os.Lstat(collector); err == nil {
		fail("Collector directory collision")
	}
	copyTree(filepath.Join(p.options.Root, "tex"), collector)
	job := JobName(p.main)
	for _, extension := range stale {
		path := filepath.Join(p.workingIn(source), job+"."+extension)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			check(os.Rename(path, filepath.Join(output, "supplied."+extension)))
		}
	}
	check(mirrorIncludeDirectories(p.workingIn(source), output))
	b := build{strategy: strategy, source: source, output: output, collector: collector, job: job, working: p.workingIn(source)}
	p.setAsideStaleBibliography(b)
	check(os.WriteFile(filepath.Join(output, "inject.tex"), []byte(p.wrapper(strategy)), 0o644))
	writeJSON(filepath.Join(output, "working-manifest.json"), artifacts.FileManifest(source))
	return b
}

// workingIn is TeX's working directory in a copy of the source: the main file's directory.
func (p *Probe) workingIn(source string) string {
	return filepath.Join(source, filepath.Dir(p.main))
}

// searchPath is a kpathsea path of the directories, each once, ending in the default path.
func searchPath(directories ...string) string {
	entries := []string{}
	seen := map[string]bool{}
	for _, directory := range directories {
		if !seen[directory] {
			seen[directory] = true
			entries = append(entries, directory)
		}
	}
	return command.SearchList(append(entries, "")...)
}

// wrapper is SourceProbe#paper_wrapper: the external build loads the collector first.
func (p *Probe) wrapper(strategy string) string {
	prefix := ""
	if strategy != "control" {
		// relatex-preamble keeps the paragraphs the preamble sets in inserts (footnote text) for the
		// collector to read once it starts.
		prefix = p.hookOffLine() + "\\directlua{ltd_preamble = require('relatex-preamble')}\n" +
			"\\AddToHook{begindocument/before}{\\RequirePackage{relatex-external}}\n" + describersLine(p.options.DescriptionMacros)
		if os.Getenv("RELATEX_LUAPROF") != "" {
			prefix = "\\directlua{dofile(\"_relatex_probe/relatex-prof.lua\"); relatex_prof_mark(\"start\")}\n" +
				"\\AddToHook{begindocument/before}{\\directlua{relatex_prof_mark(\"begindocument/before\")}}\n" +
				"\\AddToHook{begindocument/end}{\\directlua{relatex_prof_mark(\"begindocument/end\"); relatex_prof_wrap()}}\n" +
				"\\AddToHook{shipout/before}{\\directlua{relatex_prof_mark(\"shipout\")}}\n" + prefix
		}
	}
	return tagOffLine(p.options.TagOff) + p.compatibilityLine() + p.slidePrefix() + pstexRule + prefix + "\\input{" + filepath.Base(p.main) + "}\n"
}

func (p *Probe) minimumPasses() int {
	if p.seed != nil {
		return 1
	}
	return 2
}

// compileVariant is SourceProbe#compile_variant: passes until the cross-reference files stop
// changing and the log asks for no rerun, the bibliography rerun whenever its request changes.
func (p *Probe) compileVariant(b build) []Stage {
	p.startAfresh(b)
	stages := []Stage{}
	fonts := texsandbox.NewFontGenerator(p.doctor.Engine)
	defer func() {
		p.recordGeneratedFonts(fonts.Generated)
	}()
	var previous map[string]string
	var bibliography []string
	var requested []string
	indexed := ""
	if p.seed != nil {
		previous = convergenceState(b)
		writeJSON(filepath.Join(b.output, "pass-0-state.json"), canonjson.StringMap(previous))
		bibliography = p.seed.bibliographySignature(b.job)
	}
	for pass := 1; pass <= mostPasses; pass++ {
		read, readIndex, readLists := bibliographyDigest(b), indexDigest(b), writtenLists(b)
		limit := p.remaining()
		stage := p.texPass(b, pass, fonts)
		p.outOfTime(b, stage, pass, limit)
		stages = append(stages, stage)
		state := saveState(b, pass)
		if !passed(stage) {
			break
		}
		log := readLog(filepath.Join(b.output, fmt.Sprintf("pass-%d.log", pass)))
		bibliography = p.updateBibliography(b, bibliography, log)
		indexed = p.updateIndex(b, indexed)
		// A bibliography or index the pass did not read (the processor rewrote it) needs another pass, and so does a list.
		changed := bibliographyDigest(b) != read || indexDigest(b) != readIndex || !maps.Equal(writtenLists(b), readLists)
		asked := rerunLines(log)
		if pass >= p.minimumPasses() && previous != nil && p.repeats(pass, state, previous) && !changed && settledRequest(asked, requested) {
			if len(asked) > 0 {
				stages[len(stages)-1].PersistentRerun = true
			}
			break
		}
		if pass == mostPasses {
			p.reportUnsettled(b, previous, state)
		}
		previous, requested = state, asked
	}
	return stages
}

// repeats reports whether a pass left the convergence files as it found them. The first pass over a partial seed writes the
// requests to the bibliography processor (JOB.bcf, JOB.run.xml) that keptSeed took out of the seed. They do not count then:
// the processor reads them, not TeX, and a processor that answers otherwise changes JOB.bbl, which is compared by itself.
// Counted, no biblatex paper with an edited source could settle in one pass.
func (p *Probe) repeats(pass int, state, previous map[string]string) bool {
	if pass > 1 || p.seed == nil || !p.seed.retryPlain {
		return maps.Equal(state, previous)
	}
	read := maps.Clone(state)
	maps.DeleteFunc(read, func(name, _ string) bool {
		_, seeded := previous[name]
		return !seeded && processorFile(name)
	})
	return maps.Equal(read, previous)
}

// rerunLines are the lines of a log that ask for another run.
func rerunLines(log string) []string {
	lines := []string{}
	for line := range strings.SplitSeq(log, "\n") {
		if rerunRequest.MatchString(line) {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	return lines
}

// settledRequest is whether a pass whose cross-reference files stopped changing needs no further
// pass: it asked for no rerun, or for the same one the pass before did. LaTeX keeps asking when a
// package (breqn with the 2026 kernel: "Label(s) may have changed") disagrees with its own aux
// file; the plain build never stops asking either, and a pass that rewrites nothing and asks for
// the same rerun again would only repeat itself.
func settledRequest(asked, previous []string) bool {
	return len(asked) == 0 || slices.Equal(asked, previous)
}

// persistentRerun is whether the build ended on a rerun request it had already seen, with its
// cross-reference files unchanged: the request is no sign of an unfinished build.
func persistentRerun(stages []Stage) bool {
	return len(stages) > 0 && stages[len(stages)-1].PersistentRerun
}

// bibliographyDigest is the SHA-256 of the build's JOB.bbl, "" without one.
func bibliographyDigest(b build) string {
	path := filepath.Join(b.output, b.job+".bbl")
	if !isFile(path) {
		return ""
	}
	return command.FileDigest(path)
}

// readLog is a log as Ruby reads it for matching: invalid bytes replaced (String#scrub).
func readLog(path string) string {
	data, err := os.ReadFile(path)
	check(err)
	return strings.ToValidUTF8(string(data), "\uFFFD")
}

// texPass runs one pass. A pass that starts without JOB.aux runs on past errors and may settle
// (decision 082); every other pass halts on its first error. Missing TFMs trigger mktextfm and
// rerun the pass until all needed fonts are generated, nothing new is recovered, or the build cap
// is reached (decision 158).
func (p *Probe) texPass(b build, pass int, fonts *texsandbox.FontGenerator) Stage {
	log := filepath.Join(b.output, fmt.Sprintf("pass-%d.log", pass))
	for {
		stage, settling := p.runTexPass(b, pass, log)
		if succeeded(stage) || stage.Timeout || !fonts.RecoverLog(log, p.deadline) {
			return stage
		}
		if settling {
			check(removeIfPresent(filepath.Join(b.output, b.job+".aux")))
		}
	}
}

func (p *Probe) runTexPass(b build, pass int, log string) (Stage, bool) {
	environment := p.environment(b, pass)
	settling := !isFile(filepath.Join(b.output, b.job+".aux"))
	arguments := p.texPassArguments(b, settling)
	mirrorDirectories(b.working, b.output)
	wrapped := p.doctor.WrapWith(arguments, b.source, b.output, b.working, environment, p.options.Host.mounts())
	stage := runCommand(wrapped, b.working, log, p.remaining(), environment)
	receipt := filepath.Join(b.output, fmt.Sprintf("pass-%d-stage.json", pass))
	stage.writeReceipt(receipt)
	if settling && settles(stage, b, log) {
		// The receipt says so, for the evidence verifiers (papersource, PaperSource).
		stage.Settled = true
		stage.writeReceipt(receipt)
	}
	return stage, settling
}

func (p *Probe) texPassArguments(b build, settling bool) []string {
	arguments := []string{p.doctor.Engine, "-fmt=lualatex", "-interaction=nonstopmode"}
	if !settling {
		arguments = append(arguments, "-halt-on-error")
	}
	// TeX reads its command line as TeX: a backslash would start a control sequence, so the
	// paths it gets use "/" on every platform.
	return append(arguments, "-no-shell-escape",
		"-synctex=1", "-recorder", "-jobname="+b.job, "-output-directory="+filepath.ToSlash(b.output),
		filepath.ToSlash(filepath.Join(b.output, "inject.tex")))
}

// settlingFatal is PaperCheck::SETTLING_FATAL: a stop no aux file can settle.
var settlingFatal = regexp.MustCompile(`(?m)^! Emergency stop|Fatal error occurred|\(job aborted`)

// settles: a failed first pass that wrote JOB.aux without a fatal stop.
func settles(stage Stage, b build, log string) bool {
	if succeeded(stage) || stage.Timeout || !isFile(filepath.Join(b.output, b.job+".aux")) {
		return false
	}
	return !settlingFatal.MatchString(readLog(log))
}

// passed: a pass that succeeded or settled.
func passed(stage Stage) bool { return succeeded(stage) || stage.Settled }

// settlingErrors are a settled first pass's errors, recorded though they did not decide the build.
func settlingErrors(b build, stages []Stage) []string {
	errors := []string{}
	if len(stages) == 0 || !stages[0].Settled {
		return errors
	}
	for _, line := range lines(readLog(filepath.Join(b.output, "pass-1.log"))) {
		line = stripText(line)
		if strings.HasPrefix(line, "! ") && !slices.Contains(errors, line) && len(errors) < 12 {
			errors = append(errors, line)
		}
	}
	return errors
}

// environment is PaperBuilds#environment_for: the collector's inputs and records, the build's
// private TeX caches, and the author-math requests.
func (p *Probe) environment(b build, pass int) map[string]string {
	cache := filepath.Join(p.Directory, b.strategy, "texmf-cache")
	seeded := "0"
	if p.seed != nil {
		seeded = "1"
	}
	environment := texsandbox.WithGeneratedFonts(map[string]string{"PATH": command.ToolPath(p.doctor.Engine),
		"TMPDIR":    filepath.Join(p.Directory, b.strategy, "tmp"),
		"TEXINPUTS": p.options.Host.searchPath(b.collector), "LUAINPUTS": command.SearchList(b.collector, ""),
		"TEXFORMATS": filepath.Dir(p.doctor.FormatPath()),
		"TEXMFVAR":   filepath.Join(p.Directory, b.strategy, "texmf-var"), "TEXMFCACHE": texsandbox.SeedFontCache(cache, p.doctor),
		"RELATEX_STREAM": filepath.ToSlash(filepath.Join(b.output, fmt.Sprintf("pass-%d.jsonl", pass))),
		"RELATEX_MATHML": filepath.ToSlash(filepath.Join(b.output, b.job+"-luamml-mathml.html")), "RELATEX_ATTEMPT": filepath.Base(p.Directory),
		"RELATEX_PASS": strconv.Itoa(pass), "RELATEX_INPUT": command.FileDigest(filepath.Join(b.source, p.main)),
		"RELATEX_STRATEGY": b.strategy, "RELATEX_SEEDED": seeded})
	// The collector names the files TeX read from a main file's subdirectory as the source does.
	if directory := path.Dir(p.main); directory != "." {
		environment["RELATEX_MAIN_DIRECTORY"] = directory
	}
	// A build that wants only the SyncTeX needs the glyph map and the math records: the collector skips
	// the readings of paragraphs, pages, tables, citations and the rest.
	if p.options.ExternalOnly {
		environment["RELATEX_LEAN"] = "1"
	}
	if p.options.AuthorMath {
		names := filepath.Join(b.output, "math-macro-names.txt")
		if _, err := os.Stat(names); err != nil {
			writeMacroNames(b.source, names)
		}
		environment["RELATEX_AUTHOR_MATH"], environment["RELATEX_MATH_MACROS"] = "1", names
	}
	return environment
}

// convergenceState is PaperBuilds#convergence_state: the convergence files of the build's
// output with their digests, not the per-pass copies or the supplied ones.
func convergenceState(b build) map[string]string {
	state := artifacts.FileDigests(b.output)
	maps.DeleteFunc(state, func(name, _ string) bool {
		base := filepath.Base(name)
		return !convergence.MatchString(name) || strings.HasPrefix(base, "pass-") || strings.HasPrefix(base, "supplied.")
	})
	return state
}

func saveState(b build, pass int) map[string]string {
	state := convergenceState(b)
	writeJSON(filepath.Join(b.output, fmt.Sprintf("pass-%d-state.json", pass)), canonjson.StringMap(state))
	aux := filepath.Join(b.output, b.job+".aux")
	if info, err := os.Stat(aux); err == nil && info.Mode().IsRegular() {
		check(copyFile(aux, filepath.Join(b.output, fmt.Sprintf("pass-%d.aux", pass))))
	}
	return state
}

// pruneStreams is PaperBuilds#prune_streams: only the final pass's collector streams stay.
func pruneStreams(b build, final int) {
	for pass := 1; pass < final; pass++ {
		base := filepath.Join(b.output, fmt.Sprintf("pass-%d.jsonl", pass))
		matches, err := filepath.Glob(base + ".*")
		check(err)
		for _, path := range append([]string{base}, matches...) {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				check(err)
			}
		}
	}
}

// diagnose is PaperBuilds#diagnose: whether the build compiled, its errors and dependencies,
// and for the external build its physical page count.
func (p *Probe) diagnose(b build, stages []Stage) BuildResult {
	compiled := len(stages) >= p.minimumPasses() && succeeded(stages[len(stages)-1])
	for _, stage := range stages {
		compiled = compiled && passed(stage)
	}
	if info, err := os.Stat(filepath.Join(b.output, b.job+".pdf")); err != nil || !info.Mode().IsRegular() {
		compiled = false
	}
	log := readLog(filepath.Join(b.output, fmt.Sprintf("pass-%d.log", len(stages))))
	dependencies := []Dependency{}
	if recorder := filepath.Join(b.output, b.job+".fls"); isFile(recorder) {
		dependencies = recordedDependencies(recorder, b.source, b.working)
	}
	writeJSON(filepath.Join(b.output, "dependencies.json"), recordList(dependencies))
	result := BuildResult{
		Compiled:                    compiled,
		Passes:                      int64(len(stages)),
		UnresolvedReferencesOrRerun: rerunRequest.MatchString(log) && !persistentRerun(stages),
		UndefinedReferences:         undefinedReferences.MatchString(log),
		Errors:                      buildLogErrors(log, filepath.Join(b.output, b.job+".log"), b.source),
		SettlingErrors:              settlingErrors(b, stages),
	}
	if !isFile(filepath.Join(b.output, fmt.Sprintf("pass-%d.jsonl", len(stages)))) || b.strategy != "external" || !compiled {
		return result
	}
	return pageCount(b, result)
}

// pageCount is the physical page count of the external build's PDF; a failure rejects the
// stream as Ruby's rescue does.
func pageCount(b build, result BuildResult) (counted BuildResult) {
	defer rejectedStream(result, &counted)
	assets.CapturePageCount(filepath.Join(b.output, b.job+".pdf"), filepath.Join(b.output, "physical-page-count"))
	return result
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// lines is String#lines: each line with its newline.
func lines(text string) []string {
	result := strings.SplitAfter(text, "\n")
	if len(result) > 0 && result[len(result)-1] == "" {
		result = result[:len(result)-1]
	}
	return result
}

// luaError matches the line where a Lua error of a collector or package surfaces in the log
// ("[12] [13]...working/_relatex_probe/relatex.lua:203: message"); TeX has cut the path to its tail.
var luaError = regexp.MustCompile(`^(?:\[[0-9]+\] *)*(?:\S*/)?([A-Za-z0-9_.-]+\.lua:[0-9]+: .*)$`)

// logWidth is the column at which TeX wraps its log lines.
const logWidth = 79

// maxLogErrors bounds the error lines kept per build.
const maxLogErrors = 12

// logErrorLines is the log's error lines in order: TeX errors (! lines), their source context
// (l.N lines) and Lua errors (file:line and message, a line TeX wrapped joined) as
// "! file.lua:N: message", so a failure that stops without a TeX error still names its cause.
func logErrorLines(log string) []string {
	errors := []string{}
	all := lines(log)
	for index, line := range all {
		if len(errors) >= maxLogErrors {
			break
		}
		trimmed := strings.TrimRight(line, "\r\n")
		if match := luaError.FindStringSubmatch(trimmed); match != nil {
			message := match[1]
			if len(trimmed) >= logWidth && index+1 < len(all) {
				message += strings.TrimRight(all[index+1], "\r\n")
			}
			errors = append(errors, "! "+stripText(message))
			continue
		}
		if logErrors.MatchString(line) {
			errors = append(errors, stripText(line))
		}
	}
	return errors
}

// recordedDependencies is Evidence.dependencies: the files the recorder saw the build read
// from outside its working copy, with their digests.
func recordedDependencies(recorder, source, working string) []Dependency {
	seen := map[string]bool{}
	result := []Dependency{}
	for _, line := range lines(readLog(recorder)) {
		if !strings.HasPrefix(line, "INPUT ") {
			continue
		}
		path := artifacts.ExpandPath(stripText(strings.TrimPrefix(line, "INPUT ")), working)
		if seen[path] {
			continue
		}
		seen[path] = true
		if fspath.Inside(source, path) || !isFile(path) {
			continue
		}
		result = append(result, Dependency{Path: path, SHA256: command.FileDigest(path)})
	}
	return result
}

func hexDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Quiet leaves out the progress line of a build that compiled; a failed build is always reported.
var Quiet bool

// QuietFailures also leaves out the progress line of a build that failed: the default output of a conversion
// is the result line, the short error list and the evidence path; the failure stays in the run report and the logs.
var QuietFailures bool

// rejectedBibliography is biblatex refusing a JOB.bbl written for another format version, matched
// with the log's lines joined: TeX wraps it at 79 columns (second cohort 473).
var rejectedBibliography = regexp.MustCompile(`Package biblatex Warning: File '[^']+\.bbl' is wrong format version`)

// shippedBibliography: whether the source holds the build's own JOB.bbl.
func shippedBibliography(b build) bool {
	return isFile(filepath.Join(b.working, b.job+".bbl"))
}

// removeIfPresent removes a file; a missing one is no error.
func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
