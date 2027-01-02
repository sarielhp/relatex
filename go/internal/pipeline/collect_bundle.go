package pipeline

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/collectbundle"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/engine"
	"github.com/sarielhp/relatex/internal/input"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/papersource"
)

// CollectorDigest returns the SHA-256 fingerprint of the collector stages (input + engine +
// reconcile sources for PrecomputeMathVerification, tex/, schemas/, VERSION, and binary digest)
// so any collector or math-verification change invalidates cached CollectorBundles.
func CollectorDigest(root string) string {
	return digest(ojson.Object{
		{"input", implementation(root, "input")},
		{"engine", implementation(root, "engine")},
		{"reconcile", implementation(root, "reconcile")},
	})
}

// SearchEnv is what a collection takes from the caller besides the paper: the search paths, and the options
// that change what LaTeX typesets or which file it starts from.
type SearchEnv struct {
	Hermetic                        bool
	TexInputs, BibInputs, BstInputs string
	SourceFonts, TagOff             bool
	// MainIgnore are the files never taken for the main file; nil for the default ones.
	MainIgnore []string
	// DescriptionMacros are Options' entries: they change what the collector records.
	DescriptionMacros []string
}

// Hash fingerprints the environment with the build-date and time-zone variables, for the identity of a
// kept collection.
func (e SearchEnv) Hash() string {
	sum := sha256.New()
	writePart := func(k, v string) {
		_, _ = fmt.Fprintf(sum, "%s=%d:%s\n", k, len(v), v)
	}
	writeSwitch := func(k string, on bool) {
		if on {
			writePart(k, "1")
		} else {
			writePart(k, "0")
		}
	}
	writeSwitch("hermetic", e.Hermetic)
	writeSwitch("source_fonts", e.SourceFonts)
	writeSwitch("tag_off", e.TagOff)
	writePart("TEXINPUTS", e.TexInputs)
	writePart("BIBINPUTS", e.BibInputs)
	writePart("BSTINPUTS", e.BstInputs)
	ignore := e.MainIgnore
	if ignore == nil {
		ignore = input.Companions
	}
	for _, name := range ignore {
		writePart("main_ignore", name)
	}
	for _, macro := range e.DescriptionMacros {
		writePart("description_macro", macro)
	}
	writePart("TZ", engine.TimeZone())
	for _, key := range []string{"SOURCE_DATE_EPOCH", "FORCE_SOURCE_DATE", "RELATEX_TREE", "RELATEX_LEAN"} {
		if value, ok := os.LookupEnv(key); ok {
			writePart(key, value)
		}
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// CollectOptions configures stages 01-input and 02-engine followed by sealing a CollectorBundle
// (decision 206).
type CollectOptions struct {
	Root                 string
	Input                string
	Work                 string
	Main                 string
	Engine               string
	BundleDir            string
	RelatexVersion       string
	Jobs                 int64
	SourceFonts          *bool
	AuthorMath           *bool
	FormulaTeXProjectDir string
	SnapshotExclusions   []string
	Cache                string
	Force                []string
	MainIgnore           []string
	DescriptionMacros    []string
	Host                 *engine.Host
	Hermetic             bool
	TexInputs            string
	BstInputs            string
	BibInputs            string
	TagOff               bool // the document's own tagging switched off in every build
	Started              func(directory string)
	// Output, Records, Product and Formats are the caller's (Options): the collection looks at the output folder
	// before LaTeX runs, and when it fails it sets the outputs of an earlier run aside. Empty when it delivers nothing.
	Output, Records, Product string
	OutputChecked            OutputCheck
	Formats                  []string
	// State is the paper as the caller found it, for a bundle that later runs use again; nil for any other.
	State *PaperState
}

// ExportOptions configures stages 03-reconcile through 07-publish reading exclusively from a
// sealed CollectorBundle. It intentionally carries no .tex source path, main file, engine, or
// TeX search-path fields (decisions 196 and 206).
type ExportOptions struct {
	Root          string
	Output        string
	Records       string
	OutputChecked OutputCheck
	Product       string
	Work          string
	Formats       []string
	Jobs          int64
	Layout        bool
	LayoutViewer  bool
	FoldSteps     bool
	OpenFormulas  bool
	Synchronize   bool
	SourceFonts   bool
	AllowFallback string
	CompileTypst  bool
	VerifyBrowser bool
	Accessible    bool
	TagOff        bool // the collection was made with --tag-off, which the diagnostics say
	WebReport     string
	Synctex       string
	Cache         string
	Force         []string
	AuthorMath    *bool
	Split         string
	// AuthorDir is the live author source directory supplied only by chained directory
	// conversions (so excluded sidecars like relatex/alt.toml and accessibility lint still
	// read the author's folder); standalone .rlx / bundle exports leave it empty.
	AuthorDir string
	// Origin is the input the author named, a directory or an archive: an output directory that holds it holds
	// the author's files.
	Origin       string
	Capabilities any
	Started      func(directory string)
}

// Collect runs stages 01-input and 02-engine and seals the resulting observables into
// options.BundleDir as a versioned CollectorBundle.
func Collect(options CollectOptions) (sealed *collectbundle.Bundle, report ojson.Object, err error) {
	defer recovered(&err)
	if options.BundleDir == "" {
		fail("Collect requires a bundle destination directory")
	}
	pipeOpts := collectPipelineOptions(options)
	c := newConversion(pipeOpts)
	if options.Started != nil {
		options.Started(c.directory)
	}
	previous := command.SetWorkspace(c.workspace)
	defer command.SetWorkspace(previous)
	sealed, report = c.executeCollect(options)
	return sealed, report, nil
}

func collectPipelineOptions(options CollectOptions) Options {
	publish := false
	pipeOpts := Defaults()
	pipeOpts.Root = options.Root
	pipeOpts.Input = options.Input
	pipeOpts.Work = options.Work
	pipeOpts.Main = options.Main
	pipeOpts.Engine = options.Engine
	if options.Jobs > 0 {
		pipeOpts.Jobs = options.Jobs
	}
	pipeOpts.Layout = false
	pipeOpts.Synchronize = false
	pipeOpts.Publish = &publish
	if options.SourceFonts != nil {
		pipeOpts.SourceFonts = *options.SourceFonts
	}
	pipeOpts.AuthorMath = options.AuthorMath
	pipeOpts.SnapshotExclusions = options.SnapshotExclusions
	if options.Cache != "" {
		pipeOpts.Cache = options.Cache
	}
	if options.Force != nil {
		pipeOpts.Force = options.Force
	}
	pipeOpts.MainIgnore = options.MainIgnore
	pipeOpts.DescriptionMacros = options.DescriptionMacros
	pipeOpts.Host = options.Host
	pipeOpts.TexInputs = options.TexInputs
	pipeOpts.BstInputs = options.BstInputs
	pipeOpts.BibInputs = options.BibInputs
	pipeOpts.TagOff = options.TagOff
	pipeOpts.Output, pipeOpts.Records, pipeOpts.Product = options.Output, options.Records, options.Product
	pipeOpts.OutputChecked = options.OutputChecked
	if len(options.Formats) > 0 {
		pipeOpts.Formats = options.Formats
	}
	return pipeOpts
}

func (c *conversion) executeCollect(options CollectOptions) (*collectbundle.Bundle, ojson.Object) {
	defer c.failed()
	c.report("running", nil)
	c.inputStage()
	outside, broad := "", false
	if c.state = options.State; c.state != nil {
		outside, broad = c.state.outsideIdentity(asString(c.archive.Manifest["main"]))
	}
	c.engineStage()
	if err := papersource.PrecomputeMathVerification(papersource.PrecomputeOptions{
		Root:                 options.Root,
		ProbeDir:             c.probe,
		Engine:               options.Engine,
		SourceFonts:          c.options.SourceFonts,
		AuthorMath:           c.authorMath,
		Hints:                hintSources,
		Areas:                pluggedAreas(),
		FormulaTeXProjectDir: options.FormulaTeXProjectDir,
	}); err != nil {
		fail("Failed to precompute math verification: %v", err)
	}
	var sealed *collectbundle.Bundle
	collectorDigest := CollectorDigest(options.Root)
	searchEnvHash := SearchEnv{Hermetic: options.Hermetic, TexInputs: options.TexInputs, BibInputs: options.BibInputs, BstInputs: options.BstInputs,
		SourceFonts: c.options.SourceFonts, TagOff: options.TagOff, MainIgnore: options.MainIgnore,
		DescriptionMacros: options.DescriptionMacros}.Hash()
	bibliographyDeps := append(c.stageBibliographyStyle(), c.searchedBibliography()...)
	var kept *collectbundle.Kept
	if options.State != nil {
		kept = options.State.kept(c, outside, broad)
	}
	lockErr := collectbundle.WithDirLock(options.BundleDir, func() error {
		var sealErr error
		sealed, sealErr = collectbundle.Seal(collectbundle.SealOptions{
			DestDir:         options.BundleDir,
			ArchiveDir:      c.archive.Directory,
			ProbeDir:        c.probe,
			PDFPath:         c.pdf,
			InputPath:       c.input,
			InputSHA256:     optionalString(c.archive.Manifest["zip_sha256"]),
			Main:            optionalString(c.archive.Manifest["main"]),
			Engine:          options.Engine,
			RelatexVersion:  options.RelatexVersion,
			CollectorDigest: collectorDigest,
			SearchEnvHash:   searchEnvHash,
			AuthorMath:      c.authorMath,
			FLSProjectRoot:  c.inputDirectory(),
			FLSExtraRoots:   hostSearchRoots(c.host()),
			Degradations:    encodeDegradations(c.degradations),
			TexSearchPath:   hostGiven(c.host()),
			ExtraDeps:       bibliographyDeps,
			Kept:            kept,
		})
		return sealErr
	})
	if lockErr != nil {
		fail("Failed to seal collector bundle: %v", lockErr)
	}
	c.exportRoot = sealed.Dir
	report := c.report("complete", ojson.Object{
		{"collector_bundle", sealed.Dir},
		{"collector_schema_version", sealed.Manifest.CollectorSchemaVersion},
		{"collector_digest", sealed.Manifest.CollectorDigest},
		{"fls_dependencies", int64(len(sealed.Manifest.FLSDeps))},
	})
	return sealed, report
}

// ExportFromBundle runs stages 03-reconcile through 07-publish reading exclusively from a
// validated CollectorBundle (zero .tex source paths, zero TeX invocations).
func ExportFromBundle(b *collectbundle.Bundle, options ExportOptions) (report ojson.Object, err error) {
	defer recovered(&err)
	if err := b.Validate(); err != nil {
		return nil, fmt.Errorf("invalid collector bundle: %w", err)
	}
	archiveManifest := readMap(b.ArchiveManifestPath())
	pipeOpts := exportPipelineOptions(b, options)
	c := newConversion(pipeOpts)
	if options.AuthorMath == nil {
		c.authorMath = b.Manifest.AuthorMath
	}
	c.archive = &input.Archive{
		Directory: b.ArchiveDir(),
		Manifest:  archiveManifest,
	}
	c.options.Host = exportHost(b.Manifest.TexSearchPath)
	c.probe = b.ProbeDir()
	c.pdf = b.PDFPath()
	c.prefixes = bundleFLSPrefixes(b)
	c.fromBundle = true
	c.bundleSourceDir = options.AuthorDir
	c.degradations = decodeDegradations(b.Manifest.Degradations)
	if options.Started != nil {
		options.Started(c.directory)
	}
	previous := command.SetWorkspace(c.workspace)
	defer command.SetWorkspace(previous)
	return c.executeExportFromBundle(b.Dir), nil
}

// hostGiven returns the host's TEXINPUTS as written, or an empty string for a nil host.
func hostGiven(host *engine.Host) string {
	if host == nil {
		return ""
	}
	return host.Given
}

// exportHost reconstructs the export conversion host from the search path the collector recorded.
func exportHost(given string) *engine.Host {
	if given == "" {
		return nil
	}
	return &engine.Host{Given: given}
}

func exportPipelineOptions(b *collectbundle.Bundle, options ExportOptions) Options {
	publish := false
	pipeOpts := Defaults()
	pipeOpts.Root = options.Root
	pipeOpts.Input = b.Dir
	pipeOpts.Origin = options.Origin
	pipeOpts.Output = options.Output
	pipeOpts.Records = options.Records
	pipeOpts.OutputChecked = options.OutputChecked
	pipeOpts.Job = filepath.Base(b.PDFPath())
	pipeOpts.Work = options.Work
	pipeOpts.Product = options.Product
	if pipeOpts.Product == "" && options.Work != "" {
		pipeOpts.Product = filepath.Join(absolutePath(options.Work), "_product")
	}
	if len(options.Formats) > 0 {
		pipeOpts.Formats = options.Formats
	}
	if options.Jobs > 0 {
		pipeOpts.Jobs = options.Jobs
	}
	pipeOpts.Engine = ""
	pipeOpts.Layout = options.Layout
	pipeOpts.LayoutViewer = options.LayoutViewer
	pipeOpts.FoldSteps, pipeOpts.OpenFormulas = options.FoldSteps, options.OpenFormulas
	pipeOpts.Synchronize = options.Synchronize
	pipeOpts.SourceFonts = options.SourceFonts
	pipeOpts.AllowFallback = options.AllowFallback
	pipeOpts.CompileTypst = options.CompileTypst
	pipeOpts.VerifyBrowser = options.VerifyBrowser
	pipeOpts.Accessible = options.Accessible
	pipeOpts.TagOff = options.TagOff
	pipeOpts.WebReport = options.WebReport
	if options.Synctex != "" {
		pipeOpts.Synctex = options.Synctex
	}
	pipeOpts.Cache = options.Cache
	if pipeOpts.Cache == "" {
		pipeOpts.Cache = "auto"
	}
	if options.Force != nil {
		pipeOpts.Force = options.Force
	}
	pipeOpts.AuthorMath = options.AuthorMath
	if options.Split != "" {
		pipeOpts.Split = options.Split
	}
	pipeOpts.Capabilities = options.Capabilities
	pipeOpts.Publish = &publish
	return pipeOpts
}

func (c *conversion) executeExportFromBundle(bundleDir string) ojson.Object {
	defer c.failed()
	c.report("running", ojson.Object{{"collector_bundle", bundleDir}})
	c.reconcileStage()
	if c.options.Layout {
		c.layoutStage()
	}
	if c.options.Synchronize {
		c.synchronizationStage()
	}
	c.exportStage()
	c.publishStage()
	return c.report(c.summaryStatus(), append(c.summary(), ojson.Pair{"collector_bundle", bundleDir}))
}

// PublishSidecarProducts copies the PDF, SyncTeX file, and .bbl produced in productDir (and
// b.ProbeDir()) beside the main .tex file of options.Input, matching --publish behavior for
// conversions routed through Collect -> CollectorBundle -> ExportFromBundle.
func PublishSidecarProducts(options Options, b *collectbundle.Bundle, productDir string) (err error) {
	defer recovered(&err)
	if b == nil || productDir == "" || (options.Publish != nil && !*options.Publish) {
		return nil
	}
	c := &conversion{
		options: options,
		input:   realPath(options.Input),
		archive: &input.Archive{Manifest: map[string]any{"main": b.Manifest.Main}},
		pdf:     b.PDFPath(),
	}
	c.publishProducts(productDir)
	return nil
}

// bundleFLSPrefixes maps the copy of the paper each recorder in the bundle was written in, and the probe
// directory around it, to the current bundle's, so synchronize and Word SyncTeX resolve absolute paths after
// sealing or unpacking a portable .rlx archive.
func bundleFLSPrefixes(b *collectbundle.Bundle) ojson.Object {
	working := filepath.Join(b.ProbeDir(), "external", "working")
	prefixes := ojson.Object{}
	for _, rel := range b.Manifest.Artifacts.FLS {
		flsPath, err := b.Resolve(rel)
		if err != nil {
			continue
		}
		pwd := firstFLSPWD(flsPath)
		if pwd == "" || pwd == working {
			continue
		}
		probe, copied, found := collectbundle.BuildRoots(pwd)
		if !found {
			prefixes = prefixes.Set(pwd, working)
			continue
		}
		prefixes = prefixes.Set(copied, working).Set(probe, b.ProbeDir())
	}
	return prefixes
}

func firstFLSPWD(flsPath string) string {
	file, err := os.Open(flsPath)
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if rest, ok := strings.CutPrefix(scanner.Text(), "PWD "); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

func optionalString(v any) string {
	s, _ := v.(string)
	return s
}

func hostSearchRoots(host *engine.Host) []string {
	if host == nil || len(host.SearchPath) == 0 {
		return nil
	}
	roots := make([]string, 0, len(host.SearchPath))
	for _, entry := range host.SearchPath {
		if entry != "" {
			roots = append(roots, entry)
		}
	}
	return roots
}

func encodeDegradations(items []any) []collectbundle.Degradation {
	if len(items) == 0 {
		return nil
	}
	out := make([]collectbundle.Degradation, 0, len(items))
	for _, item := range items {
		switch row := item.(type) {
		case map[string]any:
			out = append(out, collectbundle.Degradation{
				Layer:  optionalString(row["layer"]),
				Level:  optionalString(row["level"]),
				Reason: optionalString(row["reason"]),
				Effect: optionalString(row["effect"]),
			})
		case ojson.Object:
			out = append(out, collectbundle.Degradation{
				Layer:  optionalString(row.Get("layer")),
				Level:  optionalString(row.Get("level")),
				Reason: optionalString(row.Get("reason")),
				Effect: optionalString(row.Get("effect")),
			})
		}
	}
	return out
}

func decodeDegradations(items []collectbundle.Degradation) []any {
	if len(items) == 0 {
		return []any{}
	}
	out := make([]any, 0, len(items))
	for _, item := range items {
		out = append(out, ojson.Object{
			{"layer", item.Layer},
			{"level", item.Level},
			{"reason", item.Reason},
			{"effect", item.Effect},
		})
	}
	return out
}
