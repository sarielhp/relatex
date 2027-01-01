package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/lockfile"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// Two one-file papers named main.tex shared one settled directory, so one paper's settled
// main.toc or main.out seeded the other's builds ("Extra }, or forgotten \endgroup" at l.2 of a
// main.out two settles wrote at once). Each input keeps its own.
func TestPapersWithTheSameFileNamesKeepTheirOwnSettledBuild(t *testing.T) {
	manifest := Manifest{Files: []ManifestFile{{Path: "main.tex"}}}
	one, other := seedDirectory(manifest, "main.tex", "/papers/a.zip"), seedDirectory(manifest, "main.tex", "/papers/b.zip")
	if one == other {
		t.Fatalf("two inputs share the settled directory %s", one)
	}
	if seedDirectory(manifest, "main.tex", "/papers/a.zip") != one {
		t.Fatal("one input must keep its settled directory between conversions")
	}
}

// A settled directory may hold files another build left there: only the files the last pass
// read or wrote (JOB.fls) are this paper's seed.
func TestTheSeedHoldsOnlyTheFilesTheLastPassRecorded(t *testing.T) {
	output := t.TempDir()
	files := map[string]string{"main.aux": "\\relax\n", "main.toc": "\\beamer@sectionintoc {1}{Part}{2}{0}{1}\n",
		"main.out": "}% 1\n", "main.bbl": "\\begin{thebibliography}{1}\\end{thebibliography}\n",
		"main.fls": "PWD /w\nINPUT /w/main.tex\nINPUT " + filepath.Join(output, "main.bbl") + "\nOUTPUT " + filepath.Join(output, "main.aux") + "\n"}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(output, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	seed := collectSeed(build{output: output, job: "main"}, false)
	if len(seed.names) != 2 || seed.names[0] != "main.aux" || seed.names[1] != "main.bbl" {
		t.Fatalf("the seed must be main.aux and main.bbl alone, got %v", seed.names)
	}
}

// The builds start from a copy of the seed taken under the settled directory's lock: a settle of
// the same paper that rewrites the directory afterwards does not reach them.
func TestAppliedSeedIsTheSnapshotNotTheSharedDirectory(t *testing.T) {
	shared, private, output := t.TempDir(), t.TempDir(), t.TempDir()
	aux := filepath.Join(shared, "main.aux")
	if err := os.WriteFile(aux, []byte("\\relax\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	seed := (&Seed{files: map[string]string{"main.aux": aux}, names: []string{"main.aux"}}).snapshot(private)
	if err := os.WriteFile(aux, []byte("}% another build\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	seed.apply(output)
	data, err := os.ReadFile(filepath.Join(output, "main.aux"))
	if err != nil || string(data) != "\\relax\n" {
		t.Fatalf("the build got %q (%v), not the snapshot", data, err)
	}
}

// Conversions of one paper run side by side: the settled directory's lock admits one holder.
func TestTheSettledDirectoryLockAdmitsOneHolder(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "settled", "key")
	unlock := lockSettled(directory)
	file, err := os.OpenFile(directory+".lock", os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if held, err := lockfile.TryLock(file); err != nil || held {
		t.Fatalf("a second holder got the lock (held %v, %v)", held, err)
	}
	unlock()
	if held, err := lockfile.TryLock(file); err != nil || !held {
		t.Fatalf("the lock was not released (held %v, %v)", held, err)
	}
}

func TestSettledBuildIsReusedOnlyWhenItsKeyAndFilesMatch(t *testing.T) {
	directory := t.TempDir()
	build := filepath.Join(directory, "build")
	if err := os.MkdirAll(build, 0o755); err != nil {
		t.Fatal(err)
	}
	aux := filepath.Join(build, "paper.aux")
	if err := os.WriteFile(aux, []byte("\\relax\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeJSON(filepath.Join(directory, "settled.json"), map[string]any{"schema_version": settleVersion, "key": "k1",
		"files": map[string]any{"paper.aux": command.FileDigest(aux)}})
	seed := reusedSeed(directory, "k1")
	if seed == nil || len(seed.names) != 1 || seed.names[0] != "paper.aux" {
		t.Fatalf("expected the settled build to be reused, got %#v", seed)
	}
	if reusedSeed(directory, "k2") != nil {
		t.Fatal("a different key must not reuse the settled build")
	}
	if err := os.WriteFile(aux, []byte("\\relax changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if reusedSeed(directory, "k1") != nil {
		t.Fatal("a changed settled file must not be reused")
	}
}

func TestAKeptSeedIsOnlyUsedWithTheBibliographyInputsItWasMadeFrom(t *testing.T) {
	directory := t.TempDir()
	build := filepath.Join(directory, "build")
	if err := os.MkdirAll(build, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(build, "paper.aux"), []byte("aux"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := &Probe{doctor: &texsandbox.Doctor{}, options: Options{CompatibilityKey: "known"}}
	record := map[string]any{"schema_version": settleVersion, "key": "k", "bibliography": p.bibliographyInputs(), "compatibility": []any{}, "compatibility_key": p.keptLayerKey(nil),
		"files": map[string]any{"paper.aux": command.FileDigest(filepath.Join(build, "paper.aux"))}}
	writeJSON(filepath.Join(directory, "settled.json"), record)
	if p.keptSeed(directory) == nil {
		t.Error("a kept seed was refused for the bibliography inputs it was made from")
	}
	p.manifest.Files = []ManifestFile{{Path: "paper.bib", SHA256: "changed"}}
	if p.keptSeed(directory) != nil {
		t.Error("a kept seed was used with other bibliography inputs")
	}
}

// A database in the author's BIBINPUTS is no file of the paper; a settled build made with an older one is not used again.
func TestASettledBuildDependsOnTheSearchedDatabases(t *testing.T) {
	folder := t.TempDir()
	database := filepath.Join(folder, "refs.bib")
	p := &Probe{doctor: &texsandbox.Doctor{}, options: Options{Host: &Host{BibPath: []string{folder}}}}
	keys := []string{}
	for _, text := range []string{"@book{k, title={Alpha}}", "@book{k, title={A longer title}}"} {
		if err := os.WriteFile(database, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, p.settleKey())
	}
	if keys[0] == keys[1] {
		t.Error("the changed database has the key of the old one")
	}
}

// elsarticle's \biboptions{sort&compress} reaches natbib through JOB.spl, which one pass writes
// and the class reads on the next: a seeded build that converges in one pass must have it, or
// it prints "[8, 9, 10, 6, 11]" where the ordinary build prints "[6, 8–11]" (papers5/1359).
func TestTheSeedAndConvergenceCarryElsarticleBibliographyOptions(t *testing.T) {
	output := t.TempDir()
	for name, text := range map[string]string{"paper.aux": "\\relax\n", "paper.spl": "\\g@addto@macro\\@biboptions{,sort&compress}\n",
		"paper.log": "log\n"} {
		if err := os.WriteFile(filepath.Join(output, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b := build{output: output, job: "paper"}
	seed := collectSeed(b, false)
	if _, ok := seed.files["paper.spl"]; !ok {
		t.Fatalf("the seed must carry JOB.spl, got %v", seed.names)
	}
	if _, ok := seed.files["paper.log"]; ok {
		t.Fatal("the seed must not carry the log")
	}
	if _, ok := convergenceState(b)["paper.spl"]; !ok {
		t.Fatalf("JOB.spl must be a convergence file, got %v", convergenceState(b))
	}
}

func TestOriginSeedDirectoryIgnoresByproducts(t *testing.T) {
	src := Manifest{Files: []ManifestFile{{Path: "paper.tex", SHA256: "one"}}}
	key := seedDirectory(src, "paper.tex", "/author")
	for _, name := range []string{"paper.log", "paper.aux", "paper.out", "paper.tex~"} {
		src.Files = append(src.Files, ManifestFile{Path: name})
		if seedDirectory(src, "paper.tex", "/author") != key {
			t.Fatalf("adding %s moved the seed", name)
		}
		src.Files = src.Files[:len(src.Files)-1]
		if seedDirectory(src, "paper.tex", "/author") != key {
			t.Fatalf("removing %s moved the seed", name)
		}
	}
	if seedDirectory(src, "other.tex", "/author") == key {
		t.Fatal("different mains share a seed")
	}
	fallback := seedDirectory(src, "paper.tex", "")
	src.Files[0].SHA256 = "two"
	if seedDirectory(src, "paper.tex", "") == fallback {
		t.Fatal("unrelated origin-less single-file papers share a seed")
	}
	a, b := Manifest{ZipSHA256: "first archive"}, Manifest{ZipSHA256: "second archive"}
	if seedDirectory(a, "paper.tex", "") == seedDirectory(b, "paper.tex", "") {
		t.Fatal("archive identities lost without an origin")
	}
}

func TestSettleHonoursShippedBibliographyWithItsDatabase(t *testing.T) {
	p := &Probe{Directory: t.TempDir(), main: "sub/paper.tex"}
	input := filepath.Join(p.Directory, "input/files/sub")
	writeSeedFixture(t, filepath.Join(input, "paper.tex"), "\\documentclass{article}")
	writeSeedFixture(t, filepath.Join(input, "paper.bbl"), "\\texttt{link}")
	writeSeedFixture(t, filepath.Join(input, "refs.bib"), "@misc{paper}")
	directory := t.TempDir()
	generated := filepath.Join(directory, "build/paper.bbl")
	writeSeedFixture(t, generated, "\\url{link}")
	b := p.settleBuild(directory)
	if isFile(generated) || readLog(filepath.Join(b.working, "paper.bbl")) != "\\texttt{link}" {
		t.Fatal("generated bibliography shadows the shipped one")
	}
	writeSeedFixture(t, filepath.Join(b.output, "paper.aux"), "\\bibdata{refs}\n")
	if p.bibliographyRequest(b) == nil {
		t.Fatal("fixture never requested a processor")
	}
	if got := p.updateBibliography(b, nil, ""); got != nil || isFile(generated) {
		t.Fatal("settle regenerated the shipped bibliography")
	}
}

// keptSeed takes JOB.bcf and JOB.run.xml out of the seed of an edited paper; the first pass writes them again, and that
// alone asked for a second pass after every edit of a biblatex paper.
func TestTheRequestsAPartialSeedLacksAskForNoSecondPass(t *testing.T) {
	seeded := map[string]string{"paper.aux": "a", "paper.out": "o"}
	written := map[string]string{"paper.aux": "a", "paper.out": "o", "paper.bcf": "b", "paper.run.xml": "r"}
	partial, whole := &Probe{seed: &Seed{retryPlain: true}}, &Probe{seed: &Seed{}}
	for name, c := range map[string]struct {
		probe           *Probe
		pass            int
		state, previous map[string]string
		want            bool
	}{
		"first pass over a partial seed": {partial, 1, written, seeded, true},
		"the references moved":           {partial, 1, map[string]string{"paper.aux": "b", "paper.out": "o", "paper.bcf": "b"}, seeded, false},
		"a new table of contents":        {partial, 1, map[string]string{"paper.aux": "a", "paper.out": "o", "paper.toc": "t"}, seeded, false},
		"a request the seed had":         {partial, 1, written, map[string]string{"paper.aux": "a", "paper.out": "o", "paper.bcf": "c"}, false},
		"a later pass":                   {partial, 2, written, seeded, false},
		"a whole seed":                   {whole, 1, written, seeded, false},
		"no seed":                        {&Probe{}, 1, written, seeded, false},
	} {
		if got := c.probe.repeats(c.pass, c.state, c.previous); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
	if len(written) != 4 {
		t.Error("the recorded state was changed")
	}
}
