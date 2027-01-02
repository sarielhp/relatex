package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/collectbundle"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/papersource"
	"github.com/sarielhp/relatex/internal/pipeline"
)

type collectRequest struct {
	output     string
	main       string
	engine     string
	cache      string
	jobs       int64
	archive    bool
	hermetic   bool
	noCache    bool
	authorMath *bool
}

func collectSpec(resourceRoot string) commandSpec {
	var req collectRequest
	req.jobs = 2
	req.engine = papersource.DefaultEngine()
	options := []clihelp.Option{
		textFlag("-o, --output <path>", "Write and overwrite the sealed CollectorBundle directory or .rlx archive here (default: managed cache)", &req.output),
		switchFlag("--archive", "Pack the sealed CollectorBundle into a deterministic single-file .rlx archive at --output", func() { req.archive = true }),
		textFlag("--main <file>", "The main .tex file, a path inside the paper", &req.main),
		textFlag("--engine <path>", "The lualatex to run (default RELATEX_ENGINE, else ~/.texlive's, else lualatex on PATH)", &req.engine),
		integerFlag("--jobs <n>", "Parallel LaTeX builds, 1 to 8 (default 2)", func(v int64) { req.jobs = v }),
		switchFlag("--hermetic", "Build without the caller's TEXINPUTS", func() { req.hermetic = true }),
		textFlag("--cache <dir>", "Stage cache directory, or off", &req.cache),
		switchFlag("--no-cache", "Collect afresh and bypass cached bundle reuse", func() { req.noCache = true }),
		toggleFlag("--[no-]author-math", "Collect author TeX math metadata (default: on)", func(v bool) { req.authorMath = new(v) }),
	}
	return commandSpec{
		name:        "collect",
		description: "Run TeX collection (stages 01-02) and seal a reusable CollectorBundle directory or .rlx archive",
		long: "Runs input capture, LuaLaTeX builds with -recorder, and math verification,\n" +
			"hashes .fls dependencies, and seals a versioned CollectorBundle directory\n" +
			"(bundle-manifest.json, archive/, probe/ incl. math-verification.json).\n" +
			"When --output ends with .rlx/.tar.gz/.tgz (or --archive is set), packs a deterministic single-file archive.\n" +
			"Use `relatex export <bundle-dir-or-rlx> -o <out>` to run backend export with zero TeXLive calls.",
		usage:   Name + " collect [TEX_FILE_OR_ZIP_OR_DIRECTORY] [options]",
		options: options,
		args:    clihelp.MaximumNArgs(1),
		run:     func(words []string) ojson.Object { return runCollect(resourceRoot, words, req) },
		human:   collectHuman,
	}
}

type collectTarget struct {
	input          string
	mainFile       string
	canonicalInput string
	authorMath     bool
	describers     []string // the setting description_macros
	explicitOutput bool
	wantArchive    bool
	cacheRoot      string
	bundleDir      string
	archiveOut     string
	work           string
}

func resolveCollectTarget(words []string, req collectRequest) (collectTarget, func()) {
	input := "."
	if len(words) == 1 {
		input = words[0]
	}
	opts := &convertOptions{}
	if req.main != "" {
		opts.main = new(req.main)
	}
	input = texFileInput(input, opts)
	settings, _ := loadConfig(input)
	mainFile := strVal(opts.main)
	canonicalInput := realpath(input)
	authorMath := true
	if req.authorMath != nil {
		authorMath = *req.authorMath
	}
	if req.archive && req.output == "" {
		failRuntime("--archive requires --output <file>")
	}
	explicitOutput := req.output != ""
	wantArchive := req.archive || (explicitOutput && collectbundle.IsArchivePath(req.output))
	cacheRoot := collectbundle.CacheRoot("", command.CacheRoot())
	bundleDir := req.output
	if !explicitOutput {
		bundleDir = collectbundle.CacheDir(cacheRoot, canonicalInput, mainFile)
	}
	bundleDir = expandPath(bundleDir)
	work := workspaceRoot(filepath.Join(projectScratch(input), "collect-work"))
	cleanup := func() {}
	var archiveOut string
	if wantArchive {
		archiveOut = bundleDir
		tmpBundle, err := os.MkdirTemp(work, "cb-pack-*")
		if err != nil {
			panic(systemCall(err))
		}
		bundleDir = tmpBundle
		cleanup = func() { _ = os.RemoveAll(tmpBundle) }
	}
	return collectTarget{
		input:          input,
		mainFile:       mainFile,
		canonicalInput: canonicalInput,
		authorMath:     authorMath,
		describers:     descriptionMacros(settings, input),
		explicitOutput: explicitOutput,
		wantArchive:    wantArchive,
		cacheRoot:      cacheRoot,
		bundleDir:      bundleDir,
		archiveOut:     archiveOut,
		work:           work,
	}, cleanup
}

func collectSearchEnv(hermetic bool, describers []string) (texInputs, bibInputs, bstInputs, hash string) {
	if !hermetic {
		texInputs = os.Getenv("TEXINPUTS")
		bibInputs = os.Getenv("BIBINPUTS")
		bstInputs = os.Getenv("BSTINPUTS")
	}
	return texInputs, bibInputs, bstInputs, pipeline.SearchEnv{Hermetic: hermetic, TexInputs: texInputs, BibInputs: bibInputs, BstInputs: bstInputs, SourceFonts: true,
		DescriptionMacros: describers}.Hash()
}

func finishCollectResult(report ojson.Object, sealed *collectbundle.Bundle, target collectTarget, noCache bool) ojson.Object {
	result := report.
		Set("collector_schema_version", sealed.Manifest.CollectorSchemaVersion).
		Set("collector_digest", sealed.Manifest.CollectorDigest).
		Set("bundle_cache", "miss").
		Set("fls_dependencies", int64(len(sealed.Manifest.FLSDeps)))
	if target.wantArchive {
		if err := collectbundle.Pack(sealed.Dir, target.archiveOut); err != nil {
			failRuntime("pack collector bundle archive: %v", err)
		}
		return result.Set("collector_bundle", target.archiveOut).
			Set("archive", target.archiveOut).
			Set("archive_sha256", command.FileDigest(target.archiveOut))
	}
	if !target.explicitOutput && !noCache {
		_, _ = collectbundle.PruneLRU(target.cacheRoot, collectbundle.CacheMaxBytes())
	}
	return result.Set("collector_bundle", sealed.Dir)
}

func runCollect(resourceRoot string, words []string, req collectRequest) ojson.Object {
	target, cleanup := resolveCollectTarget(words, req)
	defer cleanup()
	if target.explicitOutput {
		destination := target.bundleDir
		if target.wantArchive {
			destination = target.archiveOut
		}
		if err := collectbundle.CheckDestination(destination, target.wantArchive); err != nil {
			failRuntime("%v", err)
		}
	}
	version := programVersion(resourceRoot)
	collectorDigest := pipeline.CollectorDigest(resourceRoot)
	texInputs, bibInputs, bstInputs, searchEnvHash := collectSearchEnv(req.hermetic, target.describers)
	exclusions := []string{target.bundleDir, target.cacheRoot}
	if target.archiveOut != "" {
		exclusions = append(exclusions, target.archiveOut)
	}
	state, err := pipeline.ReadPaperState(pipeline.Options{Root: resourceRoot, Input: target.input, Engine: req.engine,
		Records: outputRecordsRoot(target.input), Cache: req.cache, SnapshotExclusions: exclusions, TexInputs: texInputs, BibInputs: bibInputs, BstInputs: bstInputs})
	if err != nil {
		panic(err)
	}
	if !target.explicitOutput && !req.noCache {
		hit := reusedCollection(target.bundleDir, collectbundle.ReuseOptions{
			RelatexVersion:  version,
			CollectorDigest: collectorDigest,
			SearchEnvHash:   searchEnvHash,
			Engine:          req.engine,
			AuthorMath:      target.authorMath,
			Main:            target.mainFile,
			InputSHA256:     archiveFileSHA256(target.canonicalInput),
			Changed:         state.Changed,
		})
		if hit != nil {
			return hit
		}
	}
	stageCache := req.cache
	if req.noCache {
		stageCache = "off"
	} else if stageCache == "" {
		stageCache = "auto"
	}
	exclusions = state.Exclusions()
	if target.explicitOutput {
		state = nil // a bundle to carry away is not used again
	}
	authorMath := target.authorMath
	sealed, report, err := pipeline.Collect(pipeline.CollectOptions{
		Root:                 resourceRoot,
		Input:                target.input,
		Work:                 target.work,
		Main:                 target.mainFile,
		Engine:               req.engine,
		BundleDir:            target.bundleDir,
		RelatexVersion:       version,
		Jobs:                 req.jobs,
		AuthorMath:           &authorMath,
		DescriptionMacros:    target.describers,
		FormulaTeXProjectDir: projectScratch(target.input),
		SnapshotExclusions:   exclusions,
		State:                state,
		Cache:                stageCache,
		Hermetic:             req.hermetic,
		TexInputs:            texInputs,
		BibInputs:            bibInputs,
		BstInputs:            bstInputs,
	})
	if err != nil {
		panic(err)
	}
	return finishCollectResult(report, sealed, target, req.noCache)
}

// reusedCollection is the report on a kept bundle that still serves, nil without one. No conversion replaces it
// while it is read.
func reusedCollection(directory string, options collectbundle.ReuseOptions) ojson.Object {
	release, err := collectbundle.Hold(directory)
	if err != nil {
		failRuntime("%v", err)
	}
	defer release()
	existing, ok, _ := collectbundle.IsReusable(directory, options)
	if !ok {
		return nil
	}
	return ojson.Object{
		{"status", "complete"},
		{"collector_bundle", existing.Dir},
		{"collector_schema_version", existing.Manifest.CollectorSchemaVersion},
		{"collector_digest", existing.Manifest.CollectorDigest},
		{"bundle_cache", "hit"},
		{"fls_dependencies", int64(len(existing.Manifest.FLSDeps))},
	}
}

func collectHuman(result ojson.Object) string {
	dir := toString(result.Get("collector_bundle"))
	if sha := toString(result.Get("archive_sha256")); sha != "" {
		return "Collector archive written: " + dir + " (sha256: " + sha + ")\n"
	}
	if toString(result.Get("bundle_cache")) == "hit" {
		return "Collector bundle reused: " + dir + "\n"
	}
	return "Collector bundle written: " + dir + "\n"
}

func exportCollectorBundle(resourceRoot, bundlePath string, request exportRequest) ojson.Object {
	bundle, cleanup, err := collectbundle.OpenAny(bundlePath, "")
	if err != nil {
		failRuntime("%v", err)
	}
	defer cleanup()
	workspace := workspaceRoot(request.output)
	work := filepath.Join(workspace, "_work")
	if mkErr := os.MkdirAll(work, 0o755); mkErr != nil {
		panic(systemCall(mkErr))
	}
	cache := "auto"
	if request.noCache {
		cache = "off"
	}
	formats := request.formats
	if len(formats) == 0 {
		formats = []string{request.format}
	}
	opts := pipeline.ExportOptions{
		Root:          resourceRoot,
		Origin:        realpath(bundlePath),
		Output:        workspace,
		Product:       filepath.Join(workspace, "_product"),
		Work:          work,
		Formats:       formats,
		Layout:        !request.noLayout,
		Synchronize:   !request.noSync && !request.noLayout,
		SourceFonts:   true,
		AllowFallback: request.allowFallback,
		CompileTypst:  request.compileTypst,
		Synctex:       "none",
		Cache:         cache,
		Capabilities:  capabilityReport(resourceRoot, true),
	}
	report, err := pipeline.ExportFromBundle(bundle, opts)
	if err != nil {
		failRuntime("%v", err)
	}
	return report.Set("directory", workspace)
}

func shouldChainCollectExport(options *convertOptions) bool {
	return !options.productsOnly && options.resume == nil
}

func runChainedConversion(resourceRoot string, hermetic bool, input string, o pipeline.Options, work string) (ojson.Object, error) {
	var err error
	if o.OutputChecked, err = pipeline.CheckOutput(o); err != nil {
		return nil, err
	}
	cacheDisabled := o.Cache == "off"
	forceCollect := slices.Contains(o.Force, "input") || slices.Contains(o.Force, "engine")
	cacheRoot := collectbundle.CacheRoot("", command.CacheRoot())
	o.SnapshotExclusions = append(slices.Clone(o.SnapshotExclusions), cacheRoot)
	version := programVersion(resourceRoot)
	authorMath := authorMathDefaultForCLI(o.Formats, o.AuthorMath)
	canonicalInput := realpath(input)
	bundleDir, tempBundle, err := chooseBundleDir(cacheRoot, canonicalInput, o.Main, work, cacheDisabled)
	if err != nil {
		return nil, err
	}
	if tempBundle {
		defer func() { _ = os.RemoveAll(bundleDir) }()
	}
	state, err := pipeline.ReadPaperState(o)
	if err != nil {
		return nil, err
	}
	o.SnapshotExclusions = state.Exclusions()
	collected, err := collection{options: o, state: state, hermetic: hermetic, directory: bundleDir, version: version, authorMath: authorMath,
		archiveSHA256: archiveFileSHA256(canonicalInput), reuse: !cacheDisabled && !forceCollect, make: collection.collect}.acquire()
	if err != nil {
		return nil, err
	}
	defer collected.release()
	bundle, collectReport, cacheStatus := collected.bundle, collected.report, collected.cache
	if !cacheDisabled && !tempBundle && cacheStatus == "miss" {
		_, _ = collectbundle.PruneLRU(cacheRoot, collectbundle.CacheMaxBytes())
	}
	exportOpts := pipeline.ExportOptions{
		Root:          o.Root,
		Output:        o.Output,
		Records:       o.Records,
		OutputChecked: o.OutputChecked,
		Product:       o.Product,
		Work:          o.Work,
		Formats:       o.Formats,
		Jobs:          o.Jobs,
		Layout:        o.Layout,
		LayoutViewer:  o.LayoutViewer,
		FoldSteps:     o.FoldSteps,
		OpenFormulas:  o.OpenFormulas,
		Synchronize:   o.Synchronize,
		SourceFonts:   o.SourceFonts,
		AllowFallback: o.AllowFallback,
		CompileTypst:  o.CompileTypst,
		VerifyBrowser: o.VerifyBrowser,
		Accessible:    o.Accessible,
		TagOff:        o.TagOff,
		WebReport:     o.WebReport,
		Synctex:       o.Synctex,
		Cache:         o.Cache,
		Force:         o.Force,
		AuthorMath:    o.AuthorMath,
		Split:         o.Split,
		AuthorDir:     authorDirIfLocal(o.Input),
		Origin:        canonicalInput,
		Capabilities:  o.Capabilities,
		Started:       o.Started,
	}
	report, err := pipeline.ExportFromBundle(bundle, exportOpts)
	if err != nil {
		return nil, err
	}
	if o.Publish != nil && *o.Publish {
		if pubErr := pipeline.PublishSidecarProducts(o, bundle, toString(report.Get("product"))); pubErr != nil {
			return nil, pubErr
		}
	}
	attachCollectLayers(report, collectReport, bundle, cacheStatus)
	report = mergeCollectReport(report, collectReport, o, bundle, cacheStatus)
	if collected.reason != "" {
		report = report.Set("bundle_cache_reason", collected.reason)
	}
	if exportDir := toString(report.Get("directory")); exportDir != "" {
		_ = ojson.WriteFile(filepath.Join(exportDir, "run.json"), report)
	}
	return report, nil
}

func chooseBundleDir(cacheRoot, canonicalInput, mainFile, work string, cacheDisabled bool) (string, bool, error) {
	if cacheDisabled {
		if err := os.MkdirAll(work, 0o755); err != nil {
			return "", false, err
		}
		dir, err := os.MkdirTemp(work, "cb-*")
		return dir, true, err
	}
	return collectbundle.CacheDir(cacheRoot, canonicalInput, mainFile), false, nil
}

// collection is one request for a paper's collector bundle: what it is made from, where it is kept, and
// whether a kept one may serve.
type collection struct {
	options            pipeline.Options
	state              *pipeline.PaperState
	hermetic           bool
	directory, version string
	authorMath         bool
	archiveSHA256      string // "" for a directory
	reuse              bool
	make               func(collection) (*collectbundle.Bundle, ojson.Object, error)
}

// collected is the bundle a conversion exports from: its collection's report (nil for a kept bundle), how
// the cache served it, and why a kept one did not. Until release no other conversion replaces the bundle.
type collected struct {
	bundle        *collectbundle.Bundle
	report        ojson.Object
	cache, reason string
	release       func()
}

// acquire is the kept bundle when nothing it was made from has changed, else a new one. Another conversion of
// the paper, with other options perhaps, may put its own in the place between the collection and the hold on it:
// then the search begins anew, once. After a second time the bundle is made in a directory of its own.
func (r collection) acquire() (collected, error) {
	result := collected{cache: "miss"}
	if r.options.Cache == "off" {
		result.cache = "disabled"
	}
	for range 2 {
		held, err := r.search(&result)
		if held || err != nil {
			return result, err
		}
		if result.bundle, result.report, err = r.make(r); err != nil {
			return collected{}, err
		}
	}
	if held, err := r.hold(&result); held || err != nil {
		return result, err
	}
	private, _, err := chooseBundleDir("", "", "", r.options.Work, true)
	if err != nil {
		return collected{}, err
	}
	r.directory = private
	result.release = func() { _ = os.RemoveAll(private) }
	if result.bundle, result.report, err = r.make(r); err != nil {
		result.release()
		return collected{}, err
	}
	return result, nil
}

// hold keeps the bundle that was just made, when it is still in its place.
func (r collection) hold(result *collected) (held bool, err error) {
	if result.bundle == nil {
		return false, nil
	}
	release, err := collectbundle.Hold(r.directory)
	if err != nil {
		return false, err
	}
	if !result.bundle.InPlace() {
		release()
		return false, nil
	}
	result.release = release
	return true, nil
}

// search holds the bundle in the place when it is the one just made, or a kept one that may serve.
func (r collection) search(result *collected) (held bool, err error) {
	if held, err = r.hold(result); held || err != nil || !r.reuse {
		return held, err
	}
	release, err := collectbundle.Hold(r.directory)
	if err != nil {
		return false, err
	}
	defer func() {
		if !held {
			release()
		}
	}()
	kept, reusable, reason := r.kept()
	if !reusable {
		result.reason = reason
		return false, nil
	}
	*result = collected{bundle: kept, cache: "hit", release: release}
	return true, nil
}

// kept is the bundle of an earlier run, and whether it may serve this one or why not.
func (r collection) kept() (*collectbundle.Bundle, bool, string) {
	o := r.options
	return collectbundle.IsReusable(r.directory, collectbundle.ReuseOptions{
		RelatexVersion:  r.version,
		CollectorDigest: pipeline.CollectorDigest(o.Root),
		SearchEnvHash: pipeline.SearchEnv{Hermetic: r.hermetic, TexInputs: o.TexInputs, BibInputs: o.BibInputs, BstInputs: o.BstInputs,
			SourceFonts: o.SourceFonts, TagOff: o.TagOff, MainIgnore: o.MainIgnore,
			DescriptionMacros: o.DescriptionMacros}.Hash(),
		Engine:      o.Engine,
		AuthorMath:  r.authorMath,
		Main:        o.Main,
		InputSHA256: r.archiveSHA256,
		Changed:     r.state.Changed,
	})
}

func (r collection) collect() (*collectbundle.Bundle, ojson.Object, error) {
	o := r.options
	return pipeline.Collect(pipeline.CollectOptions{
		Root:                 o.Root,
		Input:                o.Input,
		Work:                 o.Work,
		Main:                 o.Main,
		Engine:               o.Engine,
		BundleDir:            r.directory,
		RelatexVersion:       r.version,
		Jobs:                 o.Jobs,
		SourceFonts:          &o.SourceFonts,
		AuthorMath:           &r.authorMath,
		FormulaTeXProjectDir: papersource.FormulaTeXProjectDir,
		SnapshotExclusions:   append(slices.Clone(o.SnapshotExclusions), r.directory),
		Cache:                o.Cache,
		Force:                o.Force,
		MainIgnore:           o.MainIgnore,
		DescriptionMacros:    o.DescriptionMacros,
		Host:                 o.Host,
		Hermetic:             r.hermetic,
		TexInputs:            o.TexInputs,
		BstInputs:            o.BstInputs,
		BibInputs:            o.BibInputs,
		TagOff:               o.TagOff,
		Output:               o.Output,
		Records:              o.Records,
		OutputChecked:        o.OutputChecked,
		Product:              o.Product,
		Formats:              o.Formats,
		State:                r.state,
	})
}

// attachCollectLayers preserves layers/01-input and layers/02-engine inside the export attempt
// directory so existing tools inspecting pass-*.jsonl or archive snapshots continue to find them.
func attachCollectLayers(exportReport, collectReport ojson.Object, bundle *collectbundle.Bundle, cacheStatus string) {
	exportDir := toString(exportReport.Get("directory"))
	if exportDir == "" {
		return
	}
	dstLayers := filepath.Join(exportDir, "layers")
	if collectReport != nil && cacheStatus != "hit" {
		collectDir := toString(collectReport.Get("directory"))
		if collectDir != "" {
			for _, name := range []string{"01-input", "02-engine"} {
				src := filepath.Join(collectDir, "layers", name)
				dst := filepath.Join(dstLayers, name)
				if _, err := os.Stat(src); err == nil {
					_ = os.MkdirAll(dstLayers, 0o755)
					_ = os.Rename(src, dst)
				}
			}
			_ = os.RemoveAll(collectDir)
			_ = os.Remove(pipeline.AttemptLockPath(collectDir))
		}
		return
	}
	if bundle != nil {
		_ = os.MkdirAll(dstLayers, 0o755)
		_ = os.Symlink(bundle.ArchiveDir(), filepath.Join(dstLayers, "01-input"))
		engineDir := filepath.Join(dstLayers, "02-engine")
		if err := os.MkdirAll(engineDir, 0o755); err == nil {
			_ = os.Symlink(bundle.ProbeDir(), filepath.Join(engineDir, "source-probe-bundle"))
		}
	}
}

func mergeCollectReport(report, collectReport ojson.Object, o pipeline.Options, bundle *collectbundle.Bundle, cacheStatus string) ojson.Object {
	report = slices.Clone(report)
	var collectStages []any
	if collectReport != nil && cacheStatus != "hit" {
		if raw, ok := collectReport.Get("stages").([]any); ok {
			collectStages = append(collectStages, raw...)
		}
	} else {
		hit := ojson.Object{{"status", "hit"}}
		collectStages = []any{
			ojson.Object{{"layer", "input"}, {"status", "complete"}, {"cache", hit}},
			ojson.Object{{"layer", "engine"}, {"status", "complete"}, {"cache", hit}},
		}
	}
	exportStages, _ := report.Get("stages").([]any)
	mergedStages := append(slices.Clone(collectStages), exportStages...)
	invocations := int64(0)
	engineCache := any("hit")
	if collectReport != nil && cacheStatus != "hit" {
		if v, ok := collectReport.Get("engine_invocations").(int64); ok {
			invocations = v
		}
		if v := collectReport.Get("engine_cache"); v != nil {
			engineCache = v
		}
	}
	inputPath := o.Input
	if resolved, err := filepath.EvalSymlinks(o.Input); err == nil {
		if abs, absErr := filepath.Abs(resolved); absErr == nil {
			inputPath = abs
		}
	}
	report = report.Set("stages", mergedStages).
		Set("input", inputPath).
		Set("engine", o.Engine).
		Set("engine_invocations", invocations).
		Set("engine_cache", engineCache).
		Set("collector_bundle", bundle.Dir).
		Set("collector_digest", bundle.Manifest.CollectorDigest).
		Set("bundle_cache", cacheStatus)
	if generation, ok := report.Get("generation").(ojson.Object); ok {
		gen := append(ojson.Object{}, generation...)
		gen = gen.Set("engine_invocations", invocations).Set("engine_cache", engineCache)
		report = report.Set("generation", gen)
	}
	return report
}

func authorDirIfLocal(input string) string {
	info, err := os.Stat(input)
	if err != nil || !info.IsDir() {
		return ""
	}
	return realpath(input)
}

func authorMathDefaultForCLI(formats []string, override *bool) bool {
	if override != nil {
		return *override
	}
	return slices.ContainsFunc(formats, func(format string) bool {
		return format == "markdown" || format == "html" || format == "epub"
	})
}

func archiveFileSHA256(path string) string {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}
