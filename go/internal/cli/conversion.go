package cli

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/engine"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/papersource"
	"github.com/sarielhp/relatex/internal/pipeline"
)

// keptAttempts is ProductCLI::KEPT_ATTEMPTS.
const keptAttempts = 2

// resumedKeys are the configuration keys a resumed run takes from its attempt's configuration.
var resumedKeys = []string{"formats", "jobs", "layout", "synchronize", "source_fonts", "allow_fallback", "compile_typst",
	"verify_browser", "synctex", "layout_viewer", "author_math", "main_ignore", "accessible", "web_report", "split"}

// run is ProductCLI#convert: the options over a resumed attempt's settings and the user's
// configuration, the output, work and cache roots, one conversion and the project cache settled.
func (f *convertFlags) run(rest []string) ojson.Object {
	if f.refused {
		failRuntime("%s", acceptanceRefusal)
	}
	if f.given.ui {
		target := "."
		if len(rest) == 1 {
			target = rest[0]
		}
		return launchUI(target, strVal(f.given.output), 0, false)
	}
	options := &convertOptions{engine: papersource.DefaultEngine()}
	previous := ojson.Object{}
	if attempt := strVal(f.given.resume); attempt != "" {
		previous = resumedSettings(attempt, options)
	}
	options.applyOverlay(f.given)
	// A format flag selects the formats: a resumed attempt's own list gives way to it.
	if !f.given.formatsSet && len(f.given.extraFormats) > 0 {
		options.formats, options.formatsSet = nil, false
	}
	input := "."
	if len(rest) == 1 {
		input = rest[0]
	} else if options.resume != nil {
		input = resumedInput(*options.resume, previous)
		options.origin = resumedOrigin(previous)
	}
	input = texFileInput(input, options)
	// rlx builds the PDF and its SyncTeX file; Markdown, HTML and JSON are asked for by naming a format.
	options.productsOnly = Name == "rlx" && !options.formatsSet && len(options.extraFormats) == 0
	applyUserConfig(options, namedInput(options, input))
	started := time.Now()
	friendly := !reportRequested(options) && Name == "rlx"
	engine.Quiet = friendly
	f.human = !reportRequested(options) && Name != "rlx"
	if f.human {
		defer startHuman(inputLabel(input)).finish()
	}
	result := runConversion(f.root, options, input)
	if f.verify {
		f.verified = verifyConversion(result)
	}
	if friendly {
		summary = cmp.Or(friendlySummary(published, time.Since(started)), keptSummary(toString(result.Get("directory"))))
		if summary != "" && taggingOff(options) && options.tagging == nil {
			summary += " (tagging off; --tag-on follows the document)"
		}
	}
	return result
}

// texFileInput turns a .tex file given as the input into its directory with that file as the
// main file (`relatex paper.tex`, as one would call lualatex); a ZIP or directory passes as is.
func texFileInput(input string, options *convertOptions) string {
	info, err := os.Stat(input)
	if err != nil || !info.Mode().IsRegular() || !strings.EqualFold(filepath.Ext(input), ".tex") {
		return input
	}
	name := filepath.Base(input)
	if main := strVal(options.main); main != "" && main != name {
		fail(fmt.Sprintf("--main %s names another file than the input %s", main, name))
	}
	options.main = new(name)
	return fileDirectory(input)
}

// fileDirectory is the directory a file stands in. "link/../main.tex" stands beside what link leads to, not beside link.
func fileDirectory(file string) string {
	directory := filepath.Dir(file)
	if place, err := fspath.RealAbs(file[:len(file)-len(filepath.Base(file))] + "."); err == nil {
		if spelled, err := fspath.RealAbs(directory); err != nil || !fspath.Equal(spelled, place) {
			return place
		}
	}
	return directory
}

// summary replaces the JSON run report on stdout when rlx has something friendlier to say.
var summary string

// resumedSettings merges a resumed attempt's configuration, engine and main file into the
// options and returns its run report.
func resumedSettings(attempt string, options *convertOptions) ojson.Object {
	root := realpath(attempt)
	pipeline.ExpandAtRest(root)
	previous, _ := readOrdered(filepath.Join(root, "run.json")).(ojson.Object)
	saved, _ := previous.Get("configuration").(ojson.Object)
	for _, pair := range saved {
		if slices.Contains(resumedKeys, pair.Key()) {
			options.applyResumedKey(pair.Key(), pair.Value())
		}
	}
	if previous.Has("engine") {
		if engineName, ok := previous.Get("engine").(string); ok {
			options.engine = engineName
		}
	}
	if main, ok := resumedMain(root, previous).(string); ok {
		options.main = new(main)
	} else {
		options.main = nil
	}
	return previous
}

// resumedMain is ProductCLI#resumed_main.
func resumedMain(root string, previous ojson.Object) any {
	if main := previous.Get("main"); main != nil {
		return main
	}
	path := filepath.Join(root, "layers/01-input/input/inventory.json")
	if !regular(path) {
		return nil
	}
	inventory, _ := readOrdered(path).(ojson.Object)
	return inventory.Get("main")
}

// resumedOrigin is the input the author named for the attempt, "" when it is gone: the project cache, the
// record of what relatex wrote there and the configuration are the paper's, not the snapshot's.
func resumedOrigin(previous ojson.Object) string {
	named, _ := previous.Get("input").(string)
	if _, err := os.Stat(named); named == "" || err != nil {
		return ""
	}
	return named
}

// resumedInput is ProductCLI#resumed_input: the attempt's input snapshot when its bytes are
// unchanged, else the original input when it still exists.
func resumedInput(attempt string, previous ojson.Object) string {
	root := realpath(attempt)
	snapshot := filepath.Join(root, "layers/01-input/input/source.zip")
	if regular(snapshot) {
		inventory, _ := readOrdered(filepath.Join(root, "layers/01-input/input/inventory.json")).(ojson.Object)
		if !inventory.Has("zip_sha256") {
			failRuntime("key not found: \"zip_sha256\"")
		}
		sum := sha256.Sum256(readFile(snapshot))
		if hex.EncodeToString(sum[:]) != inventory.Get("zip_sha256") {
			failRuntime("Retained resume input bytes changed; supply a ZIP/directory explicitly")
		}
		return snapshot
	}
	if original, ok := previous.Get("input").(string); ok {
		if _, err := os.Stat(original); err == nil {
			return original
		}
	}
	failRuntime("Resume has no retained input; supply a ZIP/directory explicitly")
	return ""
}

// applyUserConfig is ProductCLI#apply_user_config!: the user's configuration under the flags
// and a resumed run's settings; a format flag such as --html selects the formats (the configured
// ones apply only when the command line names none).
func applyUserConfig(options *convertOptions, input string) {
	settings, _ := loadConfig(input)
	configureBrowser(settings)
	formats := options.formats
	if !options.formatsSet && len(options.extraFormats) == 0 {
		formats = textList(settings.Get("formats"))
	}
	extra := options.extraFormats
	options.extraFormats = nil
	options.formats, options.formatsSet = union(formats, extra), true
	if options.output == nil && options.product == nil {
		options.output = new(expandPath(requireString(settings.Get("output"))))
	}
	mainSettings, ok := settings.Get("main").(ojson.Object)
	if !ok {
		failRuntime("the configuration's \"main\" is not an object")
	}
	if options.jobs == nil {
		if jobs, isInt := settings.Get("jobs").(int64); isInt {
			options.jobs = new(jobs)
		}
	}
	if options.workMode == nil {
		if mode, isStr := settings.Get("work").(string); isStr {
			options.workMode = new(mode)
		}
	}
	if !options.mainIgnoreSet && mainSettings.Get("ignore") != nil {
		options.mainIgnore, options.mainIgnoreSet = textList(mainSettings.Get("ignore")), true
	}
	if !options.productsOnly { // rlx's own files hold no description
		options.descriptionMacros = descriptionMacros(settings, input)
	}
	boolSetting(&options.authorMath, settings, "author_math")
	boolSetting(&options.sourceFonts, settings, "source_fonts")
	boolSetting(&options.foldSteps, settings, "fold_steps")
	boolSetting(&options.openFormulas, settings, "open_formulas")
}

// boolSetting takes an option the command line does not name from the configuration.
func boolSetting(option **bool, settings ojson.Object, key string) {
	if value, isBool := settings.Get(key).(bool); isBool && *option == nil {
		*option = new(value)
	}
}

// union is Array#|: the values of both lists in order, each once.
func union[T comparable](lists ...[]T) []T {
	values := []T{}
	for _, list := range lists {
		for _, value := range list {
			if !slices.Contains(values, value) {
				values = append(values, value)
			}
		}
	}
	return values
}

// runConversion is the second half of ProductCLI#convert: the output, work and cache roots
// (the project cache when "work" is "cache"), the conversion, and the project cache settled.
func runConversion(resourceRoot string, options *convertOptions, input string) ojson.Object {
	named := namedInput(options, input)
	productsOnly := options.productsOnly
	places := conversionPlaces(options, named, productsOnly)
	if places.made {
		// A directory the run had to make goes again when it stays empty: after a failure.
		defer func() { _ = os.Remove(places.workspace) }()
	}
	cached, scratch, roots, output := places.cached, places.scratch, places.roots, places.output
	chosen := options.work != nil
	work := strVal(options.work)
	if !chosen {
		workDir := "_work"
		if cached {
			workDir = "w"
		}
		work = workspacePath(scratch, workDir)
	}
	settled := false
	if cached && !chosen {
		defer retireUnsettled(work, &settled)
	}
	if !within(work, roots) {
		failRuntime("--work must be within the output root or the project cache")
	}
	checkedStageCache(options, scratch, roots, cached, productsOnly)
	exclusions := slices.Clone(roots)
	if executable, set := os.LookupEnv("RELATEX_EXECUTABLE"); set {
		exclusions = append(exclusions, executable)
	}
	command.Trace("conversion begins")
	previousProject := papersource.FormulaTeXProjectDir
	papersource.FormulaTeXProjectDir = projectScratch(named)
	defer func() { papersource.FormulaTeXProjectDir = previousProject }()
	pipeOpts := conversionOptions(resourceRoot, options, input, output, work, exclusions)
	var result ojson.Object
	var err error
	if shouldChainCollectExport(options) {
		result, err = runChainedConversion(resourceRoot, boolVal(options.hermetic), input, pipeOpts, work)
	} else {
		result, err = pipeline.Convert(pipeOpts)
	}
	command.Trace("conversion ends")
	if err != nil {
		panic(err)
	}
	settled = true
	if cached && !chosen {
		if productsOnly && !reportRequested(options) && (len(published) > 0 || pipeOpts.Products != nil) {
			// The attempt of a successful run holds nothing anyone reads: its products are beside the paper, or relatex synctex has them.
			// Those of earlier full conversions stay, for `relatex replay` and to look into a failure.
			pipeline.ReleaseAttempts()
			discardAttempt(work, toString(result.Get("directory")))
			retireAttempts(work, keptAttempts)
		} else {
			settleProject(work, requireCache(options), scratch, resourceRoot)
		}
	}
	command.Trace("project settled")
	return result
}

// namedInput is the input the author named: a resumed run reads the snapshot kept from it.
func namedInput(options *convertOptions, input string) string {
	if options.origin != "" {
		return options.origin
	}
	return input
}

func requireCache(options *convertOptions) string {
	if options.cache == nil {
		failRuntime("expected a string, got <nil>")
	}
	return *options.cache
}

// runPlaces are the directories of a run: what it delivers to, its product, the directory it owns
// outright and the project scratch, and the roots a --work or --cache must lie within.
type runPlaces struct {
	output, workspace, scratch string
	roots                      []string
	cached, made               bool
}

// conversionPlaces settles the run's directories and records the product in options. The workspace is
// the output directory, or the product when nothing is delivered (the development tools); made says
// the run created it.
func conversionPlaces(options *convertOptions, input string, productsOnly bool) runPlaces {
	places := runPlaces{cached: strVal(options.workMode) == "cache"}
	places.output = strVal(options.output)
	if productsOnly {
		places.output = ""
	}
	// The paper's own directory is never a workspace: the product and the work stay in the project cache
	// (decision 191, amendment of 2026-11-16), and the output root is only where the formats are put.
	paper := places.output != "" && outputHoldsInput(places.output, input)
	if paper || productsOnly && strVal(options.product) == "" {
		places.cached = true // rlx has no output directory to keep its work in
	}
	if places.cached {
		places.scratch = workspaceRoot(projectScratch(input))
	}
	product := strVal(options.product)
	if product == "" && !productsOnly {
		product = defaultProduct(places.output, places.scratch)
	}
	options.product = new(product)
	places.workspace = places.output
	if paper {
		places.workspace = ""
	}
	if places.workspace == "" {
		places.workspace = product
	}
	if places.workspace != "" {
		_, missing := os.Stat(places.workspace)
		places.workspace, places.made = workspaceRoot(places.workspace), missing != nil
	}
	if !places.cached {
		places.scratch = places.workspace
	}
	places.roots = []string{places.scratch}
	// An empty product is none (rlx builds no product): expanded, it would be the current directory, the paper itself.
	for _, root := range []string{places.workspace, product} {
		if root == "" {
			continue
		}
		if root = expandPath(root); !within(root, places.roots) {
			places.roots = append(places.roots, root)
		}
	}
	return places
}

// checkedStageCache sets the stage cache: the project's by default, off for a products-only build,
// and a named one only inside the roots.
func checkedStageCache(options *convertOptions, scratch string, roots []string, cached, productsOnly bool) {
	if options.cache == nil {
		cacheSubdir := "_cache/stages"
		if cached {
			cacheSubdir = "c"
		}
		cachePath := workspacePath(scratch, cacheSubdir)
		// What rlx builds is its PDF and SyncTeX; the stage cache of a build costs more to write than it saves.
		if productsOnly {
			cachePath = "off"
		}
		options.cache = new(cachePath)
	}
	if *options.cache == "off" {
		return
	}
	cache := expandPath(*options.cache)
	if !within(cache, roots) {
		failRuntime("--cache must be within the output root or the project cache")
	}
	options.cache = new(cache)
}

// retireUnsettled is the ensure of ProductCLI#convert: a failed run in the project cache
// still retires old attempts.
func retireUnsettled(work string, settled *bool) {
	if !*settled {
		retireAttempts(work, keptAttempts)
	}
}

// formatChoices are the formats' own choices: how a book is split.
func formatChoices(o *pipeline.Options, options *convertOptions) {
	if options.split != nil {
		o.Split = *options.split
	}
}

// conversionOptions are GeneralConversion.new's arguments from the command's options.
func conversionOptions(resourceRoot string, options *convertOptions, input, output, work string, exclusions []string) pipeline.Options {
	o := pipeline.Defaults()
	o.Root, o.Input, o.Output, o.Work = resourceRoot, input, output, work
	o.Origin, o.Records = options.origin, outputRecordsRoot(namedInput(options, input))
	o.Product, o.Main, o.Engine = strVal(options.product), strVal(options.main), options.engine
	o.Formats = copyStrings(options.formats)
	if o.Formats == nil {
		o.Formats = []string{}
	}
	o.ProductsOnly = options.productsOnly
	if options.jobs != nil {
		o.Jobs = *options.jobs
	}
	assignBool := func(src *bool, dst *bool) {
		if src != nil {
			*dst = *src
		}
	}
	assignBool(options.layout, &o.Layout)
	assignBool(options.synchronize, &o.Synchronize)
	assignBool(options.sourceFonts, &o.SourceFonts)
	assignBool(options.compileTypst, &o.CompileTypst)
	assignBool(options.verifyBrowser, &o.VerifyBrowser)
	assignBool(options.layoutViewer, &o.LayoutViewer)
	assignBool(options.foldSteps, &o.FoldSteps)
	assignBool(options.openFormulas, &o.OpenFormulas)
	assignBool(options.accessible, &o.Accessible)
	o.TagOff = taggingOff(options)
	// The word SyncTeX comes from TeX's glyph map and the source map; the layout (mutool's traces and
	// page SVGs, for the renderings) is not needed to write it.
	if o.ProductsOnly {
		o.Layout = false
	}
	o.AllowFallback, o.WebReport = strVal(options.allowFallback), strVal(options.webReport)
	if options.synctex != nil {
		o.Synctex = *options.synctex
	}
	// Run as rlx, relatex works like latexmk: it writes the PDF, a word-level SyncTeX file and the
	// bibliography beside the main file. As relatex it leaves them in the output directory unless
	// --publish says otherwise.
	publish := Name == "rlx"
	if options.publish != nil {
		publish = *options.publish
	}
	o.Publish = &publish
	if options.synctex == nil && publish {
		o.Synctex = "word"
	}
	// Like lualatex, relatex reads the caller's TEXINPUTS (decision 103), unless the run is hermetic.
	if !boolVal(options.hermetic) {
		o.TexInputs = os.Getenv("TEXINPUTS")
		o.BstInputs = os.Getenv("BSTINPUTS")
		o.BibInputs = os.Getenv("BIBINPUTS")
	}
	o.SnapshotExclusions = exclusions
	o.Cache = requireCache(options)
	o.Resume = strVal(options.resume)
	if options.forceSet {
		o.Force = copyStrings(options.force)
	}
	if options.authorMath != nil {
		authorMath := *options.authorMath
		o.AuthorMath = &authorMath
	}
	if options.mainIgnoreSet {
		o.MainIgnore = copyStrings(options.mainIgnore)
	}
	o.DescriptionMacros = options.descriptionMacros
	formatChoices(&o, options)
	o.Capabilities = capabilityReport(resourceRoot, true)
	if conversionHuman != nil {
		o.Started = func(directory string) { conversionHuman.attempt = directory }
	} else if reportRequested(options) || Name != "rlx" {
		o.Started = func(directory string) { warn(messages, "Conversion attempt: "+directory) }
	}
	o.Published = func(paths []string) { published = paths }
	o.Unchanged = func() { upToDate = true }
	if adjustConversion != nil {
		adjustConversion(&o)
	}
	return o
}

// adjustConversion, when set, changes the conversion a command runs after its options are read
// (a command built on a conversion: the environment it reproduces and the hooks that keep what it built).
var adjustConversion func(*pipeline.Options)

// textList is a list of strings from a JSON or option list; nil entries become "".
func textList(value any) []string {
	list, _ := value.([]any)
	texts := make([]string, 0, len(list))
	for _, item := range list {
		text, _ := item.(string)
		texts = append(texts, text)
	}
	return texts
}

// settleProject is ProductCLI#settle_project: after a successful run in the project cache, old
// attempts go and the kept ones and the stage cache are compressed.
func settleProject(work, cache, scratch, resourceRoot string) {
	defer uncompressed()
	attempts := retireAttempts(work, keptAttempts)
	pipeline.CompressAtRest(attempts)
	if cache != "off" && within(cache, []string{scratch}) {
		pipeline.NewStageCache(cache, "", filepath.Join(resourceRoot, "tex")).Settle(keptAttempts)
	}
}

// uncompressed reports a settling failure, which leaves the run itself successful.
func uncompressed() {
	recovered := recover()
	if recovered == nil {
		return
	}
	if message, ok := anyFailureMessage(recovered); ok {
		warn(messages, "Project cache left uncompressed: "+message)
		return
	}
	if typed, ok := recovered.(systemFailure); ok {
		warn(messages, "Project cache left uncompressed: "+typed.message)
		return
	}
	panic(recovered)
}

// discardAttempt removes one attempt of the project's work directory, and its lock.
func discardAttempt(work, directory string) {
	if directory == "" || filepath.Dir(directory) != filepath.Clean(work) {
		return
	}
	if err := os.RemoveAll(directory); err != nil {
		panic(systemCall(err))
	}
	_ = os.Remove(pipeline.AttemptLockPath(directory))
}

// retireAttempts is ProductCLI#retire_attempts: the newest attempts stay, the rest go. An attempt
// another process still works in is neither retired, compressed nor counted (pipeline.AttemptActive).
func retireAttempts(work string, keep int) []string {
	matches, _ := filepath.Glob(filepath.Join(work, "c-*"))
	legacy, _ := filepath.Glob(filepath.Join(work, "conversion-*"))
	matches = append(matches, legacy...)
	type attempt struct {
		path     string
		modified time.Time
	}
	attempts := []attempt{}
	for _, path := range matches {
		info, err := os.Lstat(path)
		if err == nil && info.IsDir() && !pipeline.AttemptActive(path) {
			attempts = append(attempts, attempt{path, info.ModTime()})
		}
	}
	slices.SortStableFunc(attempts, func(a, b attempt) int { return b.modified.Compare(a.modified) })
	kept := []string{}
	for index, attempt := range attempts {
		if index < keep {
			kept = append(kept, attempt.path)
			continue
		}
		if err := os.RemoveAll(attempt.path); err != nil {
			panic(systemCall(err))
		}
		_ = os.Remove(pipeline.AttemptLockPath(attempt.path))
	}
	return kept
}

// defaultProduct is the directory of the full product when none is named: beside the project's work in
// the cache, or, when "work" is "output", in the output directory as relatex's own _product.
func defaultProduct(output, scratch string) string {
	if scratch != "" {
		return filepath.Join(scratch, "product")
	}
	return filepath.Join(output, "_product")
}

// lastProduct is where the last conversion of a paper directory kept its full product: the project
// cache, or output/_product when "work" is "output".
func lastProduct(directory string, settings ojson.Object) string {
	if settings.Get("work") == "output" {
		if output := expandPath(requireString(settings.Get("output"))); !outputHoldsInput(output, directory) {
			return filepath.Join(output, "_product")
		}
	}
	return filepath.Join(projectScratch(directory), "product")
}

// outputHoldsInput is whether the output root is the paper's directory or a directory above it: the
// default, where the formats go beside the paper. That root is not a workspace and has no _product.
func outputHoldsInput(output, input string) bool {
	paper := realpath(input)
	if info, err := os.Stat(paper); err != nil || !info.IsDir() {
		paper = filepath.Dir(paper)
	}
	root := expandPath(output) // absolute: -o . is the paper's directory too; it may not exist yet
	if resolved, err := fspath.Real(root); err == nil {
		root = resolved
	}
	return fspath.Within(root, paper)
}

// projectScratch is ProductCLI#project_scratch: one directory per input under the cache's
// p/ root, keyed by an 8-char SHA-256 prefix of its real path. RELATEX_PROJECTS_DIR moves the
// projects root: the cohort harness puts it in a run's scratch, deleted with the run (decision 090).
func projectScratch(input string) string {
	resolved := realpath(input)
	sum := sha256.Sum256([]byte(resolved))
	root := os.Getenv("RELATEX_PROJECTS_DIR")
	if root == "" {
		root = filepath.Join(command.CacheRoot(), "p")
	}
	return filepath.Join(root, hex.EncodeToString(sum[:])[:8])
}

// outputRecordsRoot is where a paper's conversions record what they wrote to each output directory.
func outputRecordsRoot(input string) string { return filepath.Join(projectScratch(input), "outputs") }

// workspacePath is RunWorkspace#path: a path within the root that passes no symlink.
func workspacePath(root, relative string) string {
	candidate := expandPath(filepath.Join(root, relative))
	if candidate == root {
		return root
	}
	if !fspath.Inside(root, candidate) {
		failRuntime("Workspace path escapes root")
	}
	current := root
	for part := range strings.SplitSeq(fspath.Name(root, candidate), "/") {
		current = filepath.Join(current, part)
		if info, err := os.Lstat(current); err == nil && info.Mode()&os.ModeSymlink != 0 {
			failRuntime("Workspace path contains a symlink")
		}
	}
	return candidate
}

// within is ProductCLI#within?.
func within(path string, roots []string) bool {
	expanded := expandPath(path)
	for _, root := range roots {
		if fspath.Within(root, expanded) {
			return true
		}
	}
	return false
}

// upToDate is whether the last conversion found its products already made from these sources.
var upToDate bool

// published is what the last conversion copied beside the main file; rlx reports it instead of the run report.
var published []string

// friendlySummary is rlx's output: the files it wrote, relative to where it was run when they are
// under it, and how long it took. "" when nothing was published.
func friendlySummary(paths []string, elapsed time.Duration) string {
	if len(paths) == 0 {
		return ""
	}
	directory, _ := os.Getwd()
	names := make([]string, 0, len(paths))
	for _, path := range paths {
		if relative, err := filepath.Rel(directory, path); err == nil && !strings.HasPrefix(relative, "..") {
			path = relative
		}
		names = append(names, path)
	}
	if upToDate {
		return "up to date: " + strings.Join(names, ", ")
	}
	return fmt.Sprintf("wrote %s (%s)", strings.Join(names, ", "), elapsed.Round(time.Second))
}

// keptSummary names the PDF of a build that put nothing beside the paper: an archive has no such place, and --no-publish asks for none.
func keptSummary(attempt string) string {
	products, _ := filepath.Glob(filepath.Join(attempt, "layers", "*-export", "*.pdf"))
	if len(products) != 1 {
		return ""
	}
	return "nothing was put beside the paper; the PDF is " + fspath.Abbreviate(products[0])
}

// reportRequested is whether --report asked for the run report (and the attempt behind it).
func reportRequested(options *convertOptions) bool {
	return options != nil && boolVal(options.report)
}
