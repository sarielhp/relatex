package engine

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// A list of listings, algorithms or notes is printed as the pass before wrote it. Its file was none of those that settle a
// build or start the next, so that a build of one pass printed the list empty.
func TestTheListsThatTheAuxNamesSeedABuild(t *testing.T) {
	b := build{output: t.TempDir(), job: "paper"}
	files := map[string]string{
		"paper.aux":           "\\relax\n\\@writefile{lol}{\\contentsline {lstlisting}{A}{1}{}}\n\\@writefile{tex}{x}\n\\@writefile{Lua}{x}\n\\@writefile{mst}{x}\n\\@input{chapters/one.aux}\n",
		"chapters/one.aux":    "\\@writefile{loa}{\\contentsline {algorithm}{B}{2}{}}\n",
		"pass-1.aux":          "\\@writefile{old}{}\n",
		"paper.lol":           "listings",
		"paper.loa":           "algorithms",
		"paper.old":           "of a copy",
		"paper.dat":           "named by none",
		"paper.tex":           "another paper",
		"paper.Lua":           "another program",
		"paper.mst":           "the style of an index",
		"paper-luamml-x.html": "math",
	}
	for name, text := range files {
		writeSeedFixture(t, filepath.Join(b.output, name), text)
	}
	if lists := slices.Sorted(maps.Keys(writtenLists(b))); !slices.Equal(lists, []string{"paper.loa", "paper.lol"}) {
		t.Errorf("the lists are %v", lists)
	}
	if seed := collectSeed(b, false); !slices.Equal(seed.names, []string{"paper.aux", "paper.loa", "paper.lol"}) {
		t.Errorf("the seed holds %v", seed.names)
	}
}

func TestAKeptSeedReturnsItsLists(t *testing.T) {
	p := &Probe{Directory: t.TempDir(), main: "paper.tex", seedDir: t.TempDir(),
		doctor:   &texsandbox.Doctor{Report: map[string]any{"fingerprint": "installed"}},
		options:  Options{ExternalOnly: true, CompatibilityKey: "tools"},
		manifest: Manifest{Files: []ManifestFile{{Path: "paper.tex", SHA256: "one"}}}}
	output := filepath.Join(p.Directory, "external", "output")
	writeSeedFixture(t, filepath.Join(output, "paper.aux"), "\\@writefile{lol}{x}\n")
	writeSeedFixture(t, filepath.Join(output, "paper.lol"), "x")
	// Named by the auxiliary file of an included chapter only, which no kept seed holds.
	writeSeedFixture(t, filepath.Join(output, "chapters", "one.aux"), "\\@writefile{loa}{x}\n")
	writeSeedFixture(t, filepath.Join(output, "paper.loa"), "x")
	p.keepSeed()
	p.manifest.Files[0].SHA256 = "two"
	if seed := p.keptSeed(p.seedDir); seed == nil || !slices.Equal(seed.names, []string{"paper.aux", "paper.loa", "paper.lol"}) {
		t.Errorf("the kept seed holds %+v", seed)
	}
}

// The last bibliography is a start for a document that asks a processor for one: a document that asks for none any more must
// not print it.
func TestABibliographyNobodyAsksForIsNotKept(t *testing.T) {
	b := build{output: t.TempDir(), working: t.TempDir(), source: t.TempDir(), job: "paper"}
	for name, c := range map[string]struct {
		seed *Seed
		kept bool
	}{"partial seed": {&Seed{retryPlain: true}, false}, "whole seed": {&Seed{}, true}, "no seed": {nil, true}} {
		writeSeedFixture(t, filepath.Join(b.output, "paper.aux"), "\\relax\n")
		writeSeedFixture(t, filepath.Join(b.output, "paper.bbl"), "of the last build")
		(&Probe{seed: c.seed}).updateBibliography(b, nil, "")
		if isFile(filepath.Join(b.output, "paper.bbl")) != c.kept {
			t.Errorf("%s: the bibliography stayed: %v", name, !c.kept)
		}
	}
}

// A build reads a file of its output directory before the paper's own: a record that names a source voids the seed.
func TestARecordedSourceIsNoList(t *testing.T) {
	directory := t.TempDir()
	recorded := settledState{Files: map[string]string{}}
	for _, name := range []string{"paper.aux", "paper.lol", "paper.tex"} {
		path := filepath.Join(directory, "build", name)
		writeSeedFixture(t, path, "x")
		recorded.Files[name] = command.FileDigest(path)
	}
	if seed := verifiedSeed(directory, recorded); seed != nil {
		t.Errorf("a source is in the seed: %v", seed.names)
	}
	delete(recorded.Files, "paper.tex")
	if seed := verifiedSeed(directory, recorded); seed == nil {
		t.Error("a list voids the seed")
	}
}
