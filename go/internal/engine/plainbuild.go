package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// PlainBuilds builds a paper as its author would, without relatex's collector, and then builds versions of it whose
// files differ, each from the auxiliary files of the first, so that a version that changes nothing takes one pass.
type PlainBuilds struct {
	probe *Probe
	last  map[string]build // the builds not discarded, by name
}

// PlainResult is one such build.
type PlainResult struct {
	PDF, Log        string
	Compiled        bool
	Errors          []string
	Passes          int
	Read            []string // the files TeX read, absolute
	Source          string   // the copy of the paper it ran in
	Settling        []string // the errors of a first pass that the later ones did not have
	OldBibliography bool     // the paper's own JOB.bbl is of another program and was set aside
	Unsettled       bool     // the last pass still changed what the next one would read
}

// NewPlainBuilds prepares the builds in a new directory under work.
func NewPlainBuilds(options Options, work string) (_ *PlainBuilds, err error) {
	defer stagefail.RecoverError(&err)
	doctor := texsandbox.Current(options.Engine)
	if !doctor.Ready() {
		fail(missingPrerequisites)
	}
	manifest := readManifest(filepath.Join(options.Archive, "inventory.json"))
	p := &Probe{doctor: doctor, options: options, manifest: manifest, deadline: time.Now().Add(attemptLimit), main: manifest.Main}
	p.options.Host = options.Host.clone()
	if !safeMainName.MatchString(p.main) {
		fail("Main filename contains unsupported TeX input characters")
	}
	p.Directory = command.MakeTemp(work, "plain-")
	copyTree(options.Archive, filepath.Join(p.Directory, "input"))
	p.verifySandbox()
	p.prepareEPS()
	return &PlainBuilds{probe: p}, nil
}

// First builds the paper as it is, with the compatibility shims its log asks for.
func (b *PlainBuilds) First() (result PlainResult, err error) {
	defer stagefail.RecoverError(&err)
	p := b.probe
	for range len(compatibilityShims) + 1 {
		var built build
		result, built = p.plainBuild("original", nil, nil)
		found := false
		for _, request := range compatibilityRequests(readLog(result.Log)) {
			if !hasShim(p.compatibility, request.Shim) {
				p.compatibility, found = append(p.compatibility, request), true
			}
		}
		if !found {
			p.seed = collectSeed(built, shippedBibliography(built))
			return result, nil
		}
	}
	return result, nil
}

// Version builds the paper with the files given in place of its own, from the first build's auxiliary files or, afresh,
// from none, and without the files named.
func (b *PlainBuilds) Version(name string, files map[string]string, afresh bool, without ...string) (result PlainResult, err error) {
	defer stagefail.RecoverError(&err)
	if seed := b.probe.seed; afresh {
		b.probe.seed = nil
		defer func() { b.probe.seed = seed }()
	}
	b.probe.deadline = time.Now().Add(attemptLimit)
	var built build
	result, built = b.probe.plainBuild(name, files, without)
	if b.last == nil {
		b.last = map[string]build{}
	}
	b.last[name] = built
	return result, nil
}

// plainBuild is a build of its own in the directory name.
func (p *Probe) plainBuild(name string, files map[string]string, without []string) (PlainResult, build) {
	if command.Stopping() {
		fail("Interrupted")
	}
	b := p.settleBuild(filepath.Join(p.Directory, name))
	b.strategy = name
	for file, text := range files {
		check(os.WriteFile(filepath.Join(b.source, filepath.FromSlash(file)), []byte(text), 0o644))
	}
	for _, file := range without {
		check(os.Remove(filepath.Join(b.source, filepath.FromSlash(file))))
	}
	if hasShim(p.compatibility, "inputenc") {
		reencodeLegacyInput(b.source)
	}
	if len(p.compatibility) > 0 {
		check(os.RemoveAll(b.collector))
		copyTree(filepath.Join(p.options.Root, "tex"), b.collector)
	}
	old := staleBiblatexBibliography(b)
	p.setAsideStaleBibliography(b)
	if p.seed != nil {
		p.seed.apply(b.output)
	}
	stages := p.compileVariant(b)
	diagnosis := p.diagnose(b, stages)
	return PlainResult{PDF: filepath.Join(b.output, b.job+".pdf"), Log: filepath.Join(b.output, fmt.Sprintf("pass-%d.log", len(stages))),
		Compiled: diagnosis.Compiled, Errors: diagnosis.Errors, Passes: len(stages),
		Read: filesRead(filepath.Join(b.output, b.job+".fls"), b.working), Source: b.source, OldBibliography: old,
		Settling: diagnosis.SettlingErrors, Unsettled: len(stages) == mostPasses && !sameState(b, mostPasses-1, mostPasses)}, b
}

// sameState compares the files that two passes left for the next one.
func sameState(b build, first, second int) bool {
	state := func(pass int) string {
		return readLog(filepath.Join(b.output, fmt.Sprintf("pass-%d-state.json", pass)))
	}
	return state(first) == state(second)
}

// filesRead are the input files a recorder file lists.
func filesRead(recorder, working string) []string {
	data, err := os.ReadFile(recorder)
	if err != nil {
		return nil
	}
	var names []string
	for line := range strings.SplitSeq(string(data), "\n") {
		if name, found := strings.CutPrefix(strings.TrimRight(line, "\r"), "INPUT "); found {
			if !filepath.IsAbs(name) {
				name = filepath.Join(working, name)
			}
			names = append(names, filepath.Clean(name))
		}
	}
	return names
}

// Discard removes what a version's build wrote.
func (b *PlainBuilds) Discard(name string) {
	delete(b.last, name)
	_ = os.RemoveAll(filepath.Join(b.probe.Directory, name))
}

// StartFrom makes the auxiliary files of an earlier version, which stays, those that the next ones start from.
func (b *PlainBuilds) StartFrom(name string) {
	built := b.last[name]
	b.probe.seed = collectSeed(built, shippedBibliography(built))
}
