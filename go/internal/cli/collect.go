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
		explicitOutput: explicitOutput,
		wantArchive:    wantArchive,
		cacheRoot:      cacheRoot,
		bundleDir:      bundleDir,
		archiveOut:     archiveOut,
		work:           work,
	}, cleanup
}

func collectSearchEnv(hermetic bool) (texInputs, bibInputs, bstInputs, hash string) {
	if !hermetic {
		texInputs = os.Getenv("TEXINPUTS")
		bibInputs = os.Getenv("BIBINPUTS")
		bstInputs = os.Getenv("BSTINPUTS")
	}
	return texInputs, bibInputs, bstInputs, pipeline.SearchEnvHash(hermetic, texInputs, bibInputs, bstInputs, true)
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
	version := programVersion(resourceRoot)
	collectorDigest := pipeline.CollectorDigest(resourceRoot)
	texInputs, bibInputs, bstInputs, searchEnvHash := collectSearchEnv(req.hermetic)
	if !target.explicitOutput && !req.noCache {
		if existing, ok, _ := collectbundle.IsReusable(target.bundleDir, collectbundle.ReuseOptions{
			RelatexVersion:  version,
			CollectorDigest: collectorDigest,
			SearchEnvHash:   searchEnvHash,
			Engine:          req.engine,
			AuthorMath:      target.authorMath,
			Main:            target.mainFile,
			InputSHA256:     archiveFileSHA256(target.canonicalInput),
		}); ok {
			return ojson.Object{
				{"status", "complete"},
				{"collector_bundle", existing.Dir},
				{"collector_schema_version", existing.Manifest.CollectorSchemaVersion},
				{"collector_digest", existing.Manifest.CollectorDigest},
				{"bundle_cache", "hit"},
				{"fls_dependencies", int64(len(existing.Manifest.FLSDeps))},
			}
		}
	}
	stageCache := req.cache
	if req.noCache {
		stageCache = "off"
	} else if stageCache == "" {
		stageCache = "auto"
	}
	exclusions := []string{target.bundleDir, target.cacheRoot}
	if target.archiveOut != "" {
		exclusions = append(exclusions, target.archiveOut)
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
		FormulaTeXProjectDir: projectScratch(target.input),
		SnapshotExclusions:   exclusions,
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
	bundle, collectReport, cacheStatus, err := acquireCollectorBundle(o, hermetic, bundleDir, version, authorMath, canonicalInput, cacheDisabled, forceCollect)
	if err != nil {
		return nil, err
	}
	if !cacheDisabled && !tempBundle && cacheStatus == "miss" {
		_, _ = collectbundle.PruneLRU(cacheRoot, collectbundle.CacheMaxBytes())
	}
	exportOpts := pipeline.ExportOptions{
		Root:          o.Root,
		Output:        o.Output,
		Records:       o.Records,
		Product:       o.Product,
		Work:          o.Work,
		Formats:       o.Formats,
		Jobs:          o.Jobs,
		Layout:        o.Layout,
		LayoutViewer:  o.LayoutViewer,
		Synchronize:   o.Synchronize,
		SourceFonts:   o.SourceFonts,
		AllowFallback: o.AllowFallback,
		CompileTypst:  o.CompileTypst,
		VerifyBrowser: o.VerifyBrowser,
		Accessible:    o.Accessible,
		WebReport:     o.WebReport,
		Synctex:       o.Synctex,
		Cache:         o.Cache,
		Force:         o.Force,
		AuthorMath:    o.AuthorMath,
		Split:         o.Split,
		AuthorDir:     authorDirIfLocal(o.Input),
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

func acquireCollectorBundle(o pipeline.Options, hermetic bool, bundleDir, version string, authorMath bool, canonicalInput string, cacheDisabled, forceCollect bool) (*collectbundle.Bundle, ojson.Object, string, error) {
	collectorDigest := pipeline.CollectorDigest(o.Root)
	searchEnvHash := pipeline.SearchEnvHash(hermetic, o.TexInputs, o.BibInputs, o.BstInputs, o.SourceFonts)
	if !cacheDisabled && !forceCollect {
		if existing, ok, _ := collectbundle.IsReusable(bundleDir, collectbundle.ReuseOptions{
			RelatexVersion:  version,
			CollectorDigest: collectorDigest,
			SearchEnvHash:   searchEnvHash,
			Engine:          o.Engine,
			AuthorMath:      authorMath,
			Main:            o.Main,
			InputSHA256:     archiveFileSHA256(canonicalInput),
		}); ok {
			return existing, nil, "hit", nil
		}
	}
	collectOpts := pipeline.CollectOptions{
		Root:                 o.Root,
		Input:                o.Input,
		Work:                 o.Work,
		Main:                 o.Main,
		Engine:               o.Engine,
		BundleDir:            bundleDir,
		RelatexVersion:       version,
		Jobs:                 o.Jobs,
		SourceFonts:          &o.SourceFonts,
		AuthorMath:           &authorMath,
		FormulaTeXProjectDir: papersource.FormulaTeXProjectDir,
		SnapshotExclusions:   append(slices.Clone(o.SnapshotExclusions), bundleDir),
		Cache:                o.Cache,
		Force:                o.Force,
		MainIgnore:           o.MainIgnore,
		Host:                 o.Host,
		Hermetic:             hermetic,
		TexInputs:            o.TexInputs,
		BstInputs:            o.BstInputs,
		BibInputs:            o.BibInputs,
	}
	sealed, report, err := pipeline.Collect(collectOpts)
	if err != nil {
		return nil, nil, "", err
	}
	status := "miss"
	if cacheDisabled {
		status = "disabled"
	}
	return sealed, report, status, nil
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
