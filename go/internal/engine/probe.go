// Package engine is the Go port of the 02-engine stage: Relatex::SourceProbe and
// PaperBuilds (the ordinary and external LuaLaTeX builds of a paper, each run until its
// cross-reference files converge, in the TeX sandbox), with the leeni seed, the EPS
// conversion, the bibliography runs and the description of a failed build.
package engine

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

const missingPrerequisites = "Selected engine is missing collection prerequisites"

var (
	strategies = []string{"control", "external"}
	// TeX takes a main file whose .tex extension is in any case (vstatl.TEX).
	safeMainName = regexp.MustCompile(`\A[A-Za-z0-9_./ ,-]+\.(?i:tex)\z`)
)

// frozen is SourceIdentity::FROZEN: recognized archives keep their historical identity.
var frozen = []struct {
	zipSHA256 string
	main      string
	id        string
	draw      int64
}{
	{zipSHA256: "470d0f8421d1718d69e12012ce18c9fec6fae93e6b4df4bd5d56e378e065b0ca", main: "main.tex", id: "2102.05264", draw: 7},
	{zipSHA256: "40db3ac58feb7438348aeef6b6d81977fee5c80f3b1864517c5dafb58c31ed79", main: "2009.09958.tex", id: "2009.09958", draw: 12},
}

// SourceIdentityTyped is SourceIdentity.for: a recognized archive's id and draw, else the archive
// digest and draw 0.
func SourceIdentityTyped(manifest Manifest) Identity {
	for _, entry := range frozen {
		if entry.zipSHA256 == manifest.ZipSHA256 && entry.main == manifest.Main {
			return Identity{ID: entry.id, Draw: entry.draw}
		}
	}
	return Identity{ID: manifest.ZipSHA256, Draw: 0}
}

// Options are what engine_stage gives SourceProbe.
type Options struct {
	// Root is the repository root: the collector (tex/) and the consumer files live there.
	Root       string
	Archive    string // the input stage's snapshot directory (input/)
	Engine     string
	Jobs       int64
	AuthorMath bool
	// ExternalOnly builds just the instrumented PDF and SyncTeX, using the kept seed when available.
	ExternalOnly bool
	// CompatibilityKey identifies the rlx toolchain, runtime resources and search trees.
	CompatibilityKey string
	// SourceDate identifies the build date an rlx build is pinned to: files kept from another date are no settled build of this one.
	SourceDate     string
	SearchHintOnly bool // Broad host paths permit a seeded pass, but cannot certify processor output.
	// Host, when given, is the author's own build the builds reproduce (decision 101).
	Host *Host
	// Origin is the input's real path: the settled build is kept per paper, so papers that share their
	// file names (every one-file main.tex) never share one.
	Origin string
	// TagOff builds with the document's own tagging switched off (--tag-off).
	TagOff bool
	// DescriptionMacros are the author's macros with a picture's description in an argument, NAME=ARGUMENT (decision 277).
	DescriptionMacros []string
}

// Probe is one SourceProbe: the attempt directory with the paper's builds.
type Probe struct {
	Directory    string
	doctor       *texsandbox.Doctor
	options      Options
	manifest     Manifest
	main         string
	entry        Identity
	deadline     time.Time
	seed         *Seed
	seedDir      string
	lock         sync.Mutex
	degradations []Degradation
	unsettled    bool // the last pass still changed the files the next one would read
	// compatibility are the shims of the compatibility layer applied, each with its cause (decision 082).
	compatibility []CompatRequest
	// hookFallbacks are the hook classes the crash fallback switched off, each with its cause (architecture plan step B3).
	hookFallbacks []HookFallback
	// reencoded are the source files the inputenc shim re-encoded to UTF-8 (decision 143).
	reencoded []ReencodedInput
	// generatedFonts are TeX font metrics generated with mktextfm during the build (decision 158).
	generatedFonts []string
	// ipeGraphics are the .ipe figures prepareEPS converted, each with what the file held (decision 194).
	ipeGraphics []IpeGraphic
}

// NewProbe is SourceProbe.new(archive:, work:, engine:, jobs:, inspect_stream: false,
// author_math:): the attempt directory with the snapshot, the sandbox checked, EPS figures
// converted, the leeni seed, and the doctor, source and selection records.
func NewProbe(options Options, work string) (_ *Probe, err error) {
	defer stagefail.RecoverError(&err)
	doctor := texsandbox.Current(options.Engine)
	if !doctor.Ready() {
		fail(missingPrerequisites)
	}
	if options.Jobs < 1 || options.Jobs > 8 {
		fail("Build jobs must be between 1 and 8")
	}
	manifest := readManifest(filepath.Join(options.Archive, "inventory.json"))
	p := &Probe{doctor: doctor, options: options, manifest: manifest, deadline: time.Now().Add(attemptLimit),
		main: manifest.Main, degradations: []Degradation{}}
	p.options.Host = options.Host.clone()
	if !safeMainName.MatchString(p.main) {
		fail("Main filename contains unsupported TeX input characters")
	}
	p.entry = SourceIdentityTyped(manifest)
	absolute, err := filepath.Abs(work)
	check(err)
	p.Directory = command.MakeTemp(absolute, "source-probe-")
	copyTree(options.Archive, filepath.Join(p.Directory, "input"))
	command.Trace("engine: probe directory ready")
	p.verifySandbox()
	command.Trace("engine: sandbox verified")
	p.prepareEPS()
	command.Trace("engine: eps ready")
	p.seedDir = seedDirectory(manifest, p.main, options.Origin)
	p.seed = p.lockedSeed(options.ExternalOnly)
	command.Trace("engine: seed ready")
	writeJSON(filepath.Join(p.Directory, "doctor.json"), doctor.Report)
	if !options.ExternalOnly {
		writeSourceManifest(p.Directory, options.Root, doctor)
	}
	writeSelectedPaper(p.Directory, p.main, manifest.ZipSHA256, p.entry)
	return p, nil
}

func version(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "VERSION"))
	check(err)
	return stripText(string(data))
}

// verifySandbox is TeXSandbox#verify!: /usr/bin/true runs in the sandbox.
func (p *Probe) verifySandbox() {
	if !texsandbox.Sandboxed {
		return
	}
	source := filepath.Join(p.Directory, "sandbox-check")
	environment := map[string]string{"TEXMFVAR": filepath.Join(source, "var"), "TEXMFCACHE": filepath.Join(source, "cache")}
	wrapped := p.doctor.Wrap([]string{"/usr/bin/true"}, source, source, environment)
	stage := runCommand(wrapped, source, filepath.Join(source, "check.log"), 10*time.Second, nil)
	stage.writeReceipt(filepath.Join(source, "stage.json"))
	if !succeeded(stage) {
		fail("TeX sandbox is unavailable; see %s/check.log", source)
	}
}

// succeeded is stage.fetch('exit')&.zero? && !stage.fetch('timeout').
func succeeded(stage Stage) bool {
	return stage.HasExit && stage.Exit == 0 && !stage.Timeout
}

// remaining is SourceProbe#remaining_timeout: at most passLimit, within the attempt's deadline.
func (p *Probe) remaining() time.Duration {
	left := time.Until(p.deadline)
	if left <= 0 {
		fail("Attempt deadline exceeded")
	}
	return min(passLimit, left)
}

// strategies are the builds this probe makes: the ordinary one and the instrumented one, or the instrumented one alone.
func (p *Probe) strategies() []string {
	if p.options.ExternalOnly {
		return []string{"external"}
	}
	return strategies
}

// Probe is PaperBuilds#probe: both builds (BuildPool.map over the strategies), the report and
// the attempt's artifact inventory.
func (p *Probe) Probe() (_ ProbeReport, err error) {
	defer stagefail.RecoverError(&err)
	if command.Stopping() {
		fail("Interrupted")
	}
	if p == nil || p.doctor == nil {
		return ProbeReport{}, stagefail.Failure{Message: missingPrerequisites}
	}
	started := time.Now()
	command.Trace("engine: builds begin")
	buildAll := func() []BuildResult { return buildStrategies(p.strategies(), p.options.Jobs, p.variant) }
	built := p.buildWithHookFallback(p.buildWithCompatibility(buildAll))
	command.Trace("engine: builds end")
	report := p.report(built, started)
	writeJSON(filepath.Join(p.Directory, "probe.json"), report.Record())
	if !p.options.ExternalOnly {
		writeJSON(filepath.Join(p.Directory, "artifact-manifest.json"), artifacts.FileManifest(p.Directory))
	}
	return report, nil
}

// buildStrategies runs up to jobs builds concurrently and delivers results and failures in strategy order.
func buildStrategies(builds []string, jobs int64, variant func(string) BuildResult) []BuildResult {
	results := make([]BuildResult, len(builds))
	failures := make([]error, len(builds))
	slots := make(chan struct{}, jobs)
	var group sync.WaitGroup
	for index, strategy := range builds {
		group.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			defer stagefail.RecoverError(&failures[index])
			results[index] = variant(strategy)
		})
	}
	group.Wait()
	for _, failure := range failures {
		if failure != nil {
			panic(failure)
		}
	}
	return results
}

func (p *Probe) recordGeneratedFonts(names []string) {
	if len(names) == 0 {
		return
	}
	p.lock.Lock()
	defer p.lock.Unlock()
	for _, name := range names {
		if !slices.Contains(p.generatedFonts, name) {
			p.generatedFonts = append(p.generatedFonts, name)
		}
	}
}

// Products are what engine_stage records of a probe: its directory, the external build's PDF
// and the degradations.
func (p *Probe) Products() Products {
	if p == nil {
		return Products{}
	}
	relative := filepath.Base(p.Directory)
	job := JobName(p.main)
	p.lock.Lock()
	defer p.lock.Unlock()
	return Products{
		Probe:        relative,
		PDF:          path.Join(relative, "external/output", job+".pdf"),
		Degradations: append([]Degradation{}, p.degradations...),
	}
}

// Run is GeneralConversion#engine_stage's block: the probe in root, both builds compiled
// without unresolved references, engine-products.json, and the stage result.
func Run(options Options, root string) (_ ProbeReport, err error) {
	defer stagefail.RecoverError(&err)
	probe, err := NewProbe(options, root)
	if err != nil {
		return ProbeReport{}, err
	}
	report, err := probe.Probe()
	if err != nil {
		return ProbeReport{}, err
	}
	for _, strategy := range probe.strategies() {
		result := report.Results[strategy]
		if !result.Compiled || result.UnresolvedReferencesOrRerun {
			fail("%s", engineFailure(probe.Directory, report.Results))
		}
	}
	if probe.options.ExternalOnly && !probe.unsettled {
		probe.keepSeed()
	}
	products := probe.Products()
	writeJSON(filepath.Join(root, "engine-products.json"), products.Record())
	report.Products = &products
	return report, nil
}

// JobName is the job LuaTeX gives a main file: its base name without the extension, whatever
// the extension's case (vstatl.TEX gives vstatl).
func JobName(main string) string {
	base := filepath.Base(main)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

var errNotDirectory = errors.New("not a directory")

// copyTree is FileUtils.cp_r(from, to) for a new to: the tree with each file's permissions.
func copyTree(from, to string) {
	info, err := os.Stat(from)
	check(err)
	if !info.IsDir() {
		fail("%v: %v", from, errNotDirectory)
	}
	err = filepath.WalkDir(from, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, _ := filepath.Rel(from, path)
		target := filepath.Join(to, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
	check(err)
}

func copyFile(from, to string) error {
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, info.Mode().Perm())
}
