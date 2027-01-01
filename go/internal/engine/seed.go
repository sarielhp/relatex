package engine

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/lockfile"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// seedFiles are the convergence files and the generated bibliography: what a settled build
// hands to relatex's builds.
var seedFiles = regexp.MustCompile(`\.(?:aux|toc|out|lof|lot|bcf|run\.xml|nav|snm|spl|bbl|ind)\z`)

// settleVersion names the settled-build state's format.
const settleVersion = "relatex-settle-7"

// Seed is the paper settled before relatex's own builds: a plain LuaLaTeX build, with its
// bibliography, run until the cross-reference files stop changing, in a directory of
// relatex's cache that persists between conversions (it replaces the leeni seed). Its
// converged files seed both builds: a build whose first pass leaves them unchanged needs no
// second one, and one that rewrites them just converges as it would have without the seed.
type Seed struct {
	retryPlain    bool // A partial seed can contain cross-references written by a different backend.
	compatibility []CompatRequest
	files         map[string]string
	names         []string
}

// lockedSeed is the paper's seed, settled or reused while this process holds the settled
// directory's lock (conversions of one paper run side by side: two settling builds in one
// directory wrote one JOB.out between them), and copied into the probe's own directory before
// the lock goes, so a later settle cannot change the files the builds start from.
func (p *Probe) lockedSeed(externalOnly bool) *Seed {
	unlock := lockSettled(p.seedDir)
	defer unlock()
	var seed *Seed
	if externalOnly {
		seed = p.prepareIncrementalSeed(p.seedDir)
	} else {
		seed = p.prepareSeed(filepath.Join(p.seedDir, "plain"))
	}
	if seed == nil {
		return nil
	}
	return seed.snapshot(filepath.Join(p.Directory, "seed"))
}

// lockSettled takes the exclusive lock of a settled directory (a file beside it) and returns its release.
func lockSettled(directory string) func() {
	check(os.MkdirAll(filepath.Dir(directory), 0o755))
	file, err := os.OpenFile(directory+".lock", os.O_RDWR|os.O_CREATE, 0o644)
	check(err)
	if err := lockfile.Lock(file); err != nil {
		_ = file.Close()
		fail("%v", err)
	}
	return func() { _ = file.Close() }
}

// snapshot copies the seed's files into directory: the seed the builds apply.
func (s *Seed) snapshot(directory string) *Seed {
	check(os.MkdirAll(directory, 0o755))
	copied := &Seed{retryPlain: s.retryPlain, files: map[string]string{}, names: slices.Clone(s.names), compatibility: slices.Clone(s.compatibility)}
	for _, name := range s.names {
		target := filepath.Join(directory, name)
		check(copyFile(s.files[name], target))
		copied.files[name] = target
	}
	return copied
}

// prepareSeed settles the paper in directory, or reuses its settled build; nil when the
// build failed or settled nothing. directory/settle.json reports what happened either way.
func (p *Probe) prepareSeed(directory string) *Seed {
	check(os.MkdirAll(directory, 0o755))
	key := p.settleKey()
	started := time.Now()
	report := settleReport{SchemaVersion: settleVersion, Key: key}
	seed := reusedSeed(directory, key)
	if seed != nil {
		report.Status = "reused"
	} else {
		seed = p.settle(directory, key, &report)
	}
	report.Seconds = time.Since(started).Seconds()
	writeSettleReport(filepath.Join(directory, "settle.json"), report)
	if seed == nil || len(seed.files) == 0 {
		return nil
	}
	return seed
}

// reusedSeed is the settled build of an earlier conversion with the same key, when its files
// are still those it recorded.
func reusedSeed(directory, key string) *Seed {
	recorded, ok := readSettledState(filepath.Join(directory, "settled.json"))
	if !ok || recorded.SchemaVersion != settleVersion || recorded.Key != key {
		return nil
	}
	return verifiedSeed(directory, recorded)
}

func verifiedSeed(directory string, recorded settledState) *Seed {
	seed := &Seed{files: map[string]string{}}
	for _, name := range slices.Sorted(maps.Keys(recorded.Files)) {
		// Any list may be among them (writtenLists): which ones the build before wrote is on record.
		if filepath.Base(name) != name || (!seedFiles.MatchString(name) && !listName(name)) {
			return nil
		}
		path := filepath.Join(directory, "build", name)
		if !isFile(path) || command.FileDigest(path) != recorded.Files[name] {
			return nil
		}
		seed.files[name] = path
		seed.names = append(seed.names, name)
	}
	return seed
}

// settle builds the paper plainly (no collector) in directory/build until it converges, in
// the builds' own sandbox, and records the settled files under key.
func (p *Probe) settle(directory, key string, report *settleReport) (seed *Seed) {
	defer unsettled(&seed, report)
	check(os.RemoveAll(filepath.Join(directory, "settled.json")))
	b := p.settleBuild(directory)
	passes, converged := p.settlePasses(b)
	report.Passes = new(int64(passes))
	if !converged {
		report.Status = "failed"
		report.Reason = "the build did not converge"
		return nil
	}
	seed = collectSeed(b, shippedBibliography(b))
	files := map[string]string{}
	for _, name := range seed.names {
		files[name] = command.FileDigest(seed.files[name])
	}
	writeSettledState(filepath.Join(directory, "settled.json"), settledState{SchemaVersion: settleVersion, Key: key, Files: files})
	report.Status = "settled"
	report.Files = new(len(seed.names))
	return seed
}

// A cache miss starts the plain settle with fresh inputs and output. In particular, a previous
// processor's JOB.bbl in the output would shadow the bibliography shipped by the new snapshot.
func (p *Probe) settleBuild(directory string) build {
	source := filepath.Join(directory, "working")
	output := filepath.Join(directory, "build")
	check(os.RemoveAll(source))
	check(os.RemoveAll(output))
	check(os.MkdirAll(output, 0o755))
	copyTree(filepath.Join(p.Directory, "input", "files"), source)
	job := JobName(p.main)
	for _, extension := range stale {
		check(os.RemoveAll(filepath.Join(p.workingIn(source), job+"."+extension)))
	}
	p.stageTagOff(filepath.Join(source, "_relatex_probe"))
	check(os.WriteFile(filepath.Join(output, "inject.tex"), []byte(p.wrapper("control")), 0o644))
	return build{strategy: "settle", source: source, output: output, collector: filepath.Join(source, "_relatex_probe"), job: job,
		working: p.workingIn(source)}
}

// settlePasses runs the plain passes, the bibliography whenever its request changes, until
// a pass leaves the cross-reference files as they were and its log asks for no rerun. The
// bibliography's alerts belong to relatex's own builds, not to this one.
func (p *Probe) settlePasses(b build) (int, bool) {
	p.lock.Lock()
	alerts := len(p.degradations)
	p.lock.Unlock()
	defer func() {
		p.lock.Lock()
		p.degradations = p.degradations[:alerts]
		p.lock.Unlock()
	}()
	fonts := texsandbox.NewFontGenerator(p.doctor.Engine)
	defer func() {
		p.recordGeneratedFonts(fonts.Generated)
	}()
	previous := convergenceState(b)
	var bibliography, requested []string
	indexed := ""
	for pass := 1; pass <= 6; pass++ {
		read, readIndex := bibliographyDigest(b), indexDigest(b)
		if !succeeded(p.texPass(b, pass, fonts)) {
			return pass, false
		}
		if indexed = p.updateIndex(b, indexed); indexDigest(b) != readIndex {
			previous = nil
		}
		state := convergenceState(b)
		log := readLog(filepath.Join(b.output, fmt.Sprintf("pass-%d.log", pass)))
		bibliography = p.updateBibliography(b, bibliography, log)
		if bibliographyDigest(b) != read {
			previous = nil
		}
		asked := rerunLines(log)
		if previous != nil && maps.Equal(state, previous) && settledRequest(asked, requested) {
			return pass, true
		}
		previous, requested = state, asked
	}
	return 6, false
}

// collectSeed is the settled build's files. A bibliography the builds read from the paper
// (its own JOB.bbl) is not seeded: the source map can
// point into the paper's file. When the build recorded its files (JOB.fls), only those its last
// pass read or wrote are seeded: a file another build left in a kept directory is not this paper's.
func collectSeed(b build, supplied bool) *Seed {
	matches, err := filepath.Glob(filepath.Join(b.output, globEscape(b.job)+".*"))
	check(err)
	slices.Sort(matches)
	recorded, hasRecord := recordedNames(filepath.Join(b.output, b.job+".fls"))
	lists := writtenLists(b)
	seed := &Seed{files: map[string]string{}}
	for _, path := range matches {
		if supplied && filepath.Base(path) == b.job+".bbl" {
			continue
		}
		if hasRecord && !recorded[filepath.Base(path)] {
			continue
		}
		if isFile(path) && (seedFiles.MatchString(path) || lists[filepath.Base(path)] != "") {
			seed.files[filepath.Base(path)] = path
			seed.names = append(seed.names, filepath.Base(path))
		}
	}
	return seed
}

// recordedNames are the base names of the files a TeX recorder file (-recorder) lists as read or
// written; false when there is no such file.
func recordedNames(path string) (map[string]bool, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	names := map[string]bool{}
	for line := range strings.SplitSeq(string(data), "\n") {
		for _, prefix := range []string{"INPUT ", "OUTPUT "} {
			if name, found := strings.CutPrefix(strings.TrimRight(line, "\r"), prefix); found {
				names[filepath.Base(filepath.FromSlash(name))] = true
			}
		}
	}
	return names, true
}

// globEscape quotes the glob metacharacters of a literal name.
func globEscape(name string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(name)
}

// apply copies the seed into a build's output directory.
func (s *Seed) apply(output string) {
	for _, name := range s.names {
		check(copyFile(s.files[name], filepath.Join(output, name)))
	}
}

// bibliographySignature is the bibliography request the seed answers, so a build whose
// control file is unchanged does not run biber again.
func (s *Seed) bibliographySignature(job string) []string {
	bcf, hasControl := s.files[job+".bcf"]
	if _, hasBibliography := s.files[job+".bbl"]; !hasControl || !hasBibliography {
		return nil
	}
	return []string{"biber", command.FileDigest(bcf)}
}

// prepareIncrementalSeed is the seed of a build that wants one instrumented pass, like latexmk's
// second run: the converged files of the last such build of this paper, whatever its sources then
// were (a build that finds them stale just goes on to another pass). Without one, the paper is
// settled plainly as for any build.
func (p *Probe) prepareIncrementalSeed(directory string) *Seed {
	if p.options.CompatibilityKey == "" {
		return p.prepareSeed(filepath.Join(p.Directory, "plain"))
	}
	if seed := p.keptSeed(directory); seed != nil {
		return seed
	}
	if p.options.SearchHintOnly {
		return p.prepareSeed(filepath.Join(p.Directory, "plain"))
	}
	return p.prepareSeed(filepath.Join(directory, "plain"))
}

// bibliographyInputs is what the bibliography is made from besides the build's own requests: the
// databases and styles. A kept seed holds a bibliography made from other ones is of no use, because
// the processor reruns only when the build's request changes.
func (p *Probe) bibliographyInputs() string {
	var files []Dependency
	for _, file := range p.manifest.Files {
		if !file.Directory && bibliographyFile.MatchString(file.Path) {
			files = append(files, Dependency{Path: file.Path, SHA256: file.SHA256})
		}
	}
	return seedDigest(dependencyPairs(files))
}

// bibliographyFile names the files a bibliography is made from.
var bibliographyFile = regexp.MustCompile(`\.(?:bib|bst|bbx|cbx|lbx|dbx)\z`)

// The main preamble and the other source files can select different packages or
// fonts. For the usual begin-document line, body text can change
// independently. Ambiguous boundaries use the digest of the entire main file.
var documentStart = regexp.MustCompile(`(?m)^[ \t]*\\begin\{document\}`)

func (p *Probe) layerInputs() []Dependency {
	job := filepath.ToSlash(filepath.Join(filepath.Dir(p.main), JobName(p.main)))
	var files []Dependency
	for _, file := range p.manifest.Files {
		extension, jobFile := strings.CutPrefix(file.Path, job+".")
		if file.Directory || (jobFile && slices.Contains(stale, extension)) || strings.HasSuffix(file.Path, "~") || strings.HasSuffix(file.Path, ".log") {
			continue
		}
		sum := file.SHA256
		if file.Path == p.main {
			sum = p.preambleDigest(file.SHA256)
		}

		files = append(files, Dependency{Path: file.Path, SHA256: sum})
	}
	return files
}

// layerDigest is what every source but the body of the main file is.
func (p *Probe) layerDigest() string { return seedDigest(dependencyPairs(p.layerInputs())) }

func (p *Probe) preambleDigest(whole string) string {
	data, err := os.ReadFile(filepath.Join(p.Directory, "input", "files", p.main))
	if err != nil || bytes.Count(data, []byte(`\begin{document}`)) != 1 {
		return whole
	}
	if at := documentStart.FindIndex(data); at != nil {
		return hexDigest(data[:at[1]])
	}
	return whole
}

func (p *Probe) keptSeed(directory string) *Seed {
	recorded, ok := readSettledState(filepath.Join(directory, "settled.json"))
	if !ok || recorded.SchemaVersion != settleVersion || len(recorded.Files) == 0 ||
		recorded.CompatibilityKey != p.keptLayerKey(recorded.Compatibility) || recorded.Bibliography != p.bibliographyInputs() {
		return nil
	}
	// A changed source can switch bibliography backends without changing any
	// database. Let the first pass make its own processor request from fresh
	// control files, while starting cross-reference convergence from the .aux. An edit of the
	// body switches no backend: TeX reads the last bibliography, and the processor, which runs
	// all the same, asks for another pass only when it writes a different one.
	partial := p.options.SearchHintOnly || recorded.Key != p.settleKey()
	if partial {
		kept := ""
		if recorded.Layer != "" && recorded.Layer == p.layerDigest() {
			kept = JobName(p.main) + ".bbl"
		}
		maps.DeleteFunc(recorded.Files, func(name, _ string) bool { return processorFile(name) && name != kept })
		if len(recorded.Files) == 0 && len(recorded.Compatibility) == 0 {
			return nil
		}
	}
	seed := verifiedSeed(directory, recorded)
	if seed != nil {
		seed.retryPlain = partial
		seed.compatibility = recorded.Compatibility
	}
	return seed
}

func processorFile(name string) bool {
	return strings.HasSuffix(name, ".bcf") || strings.HasSuffix(name, ".bbl") || strings.HasSuffix(name, ".run.xml") || strings.HasSuffix(name, ".ind")
}

// keepSeed records the instrumented build's converged files as the next build's seed.
func (p *Probe) keepSeed() {
	output := filepath.Join(p.Directory, "external", "output")
	job := JobName(p.main)
	source := filepath.Join(p.Directory, "external", "working")
	b := build{strategy: "external", source: source, output: output, job: job, working: p.workingIn(source)}
	seed := collectSeed(b, shippedBibliography(b))
	if len(seed.names) == 0 || p.options.CompatibilityKey == "" {
		return
	}
	unlock := lockSettled(p.seedDir)
	defer unlock()
	kept := filepath.Join(p.seedDir, "build")
	check(os.MkdirAll(kept, 0o755))
	files := map[string]string{}
	for _, name := range seed.names {
		check(copyFile(seed.files[name], filepath.Join(kept, name)))
		files[name] = command.FileDigest(filepath.Join(kept, name))
	}
	writeSettledState(filepath.Join(p.seedDir, "settled.json"), settledState{
		SchemaVersion:    settleVersion,
		Key:              p.settleKey(),
		Bibliography:     p.bibliographyInputs(),
		Compatibility:    p.compatibility,
		CompatibilityKey: p.keptLayerKey(p.compatibility),
		Layer:            p.layerDigest(),
		Files:            files,
	})
}
