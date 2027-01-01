package engine

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/texsandbox"
)

func TestCompatibilityTreeRequiresDoctor(t *testing.T) {
	tree, err := CompatibilityTree(nil, "", nil, SearchScope{})
	var refusal runtime.Error
	if tree != (SearchIdentity{}) || !errors.As(err, &refusal) {
		t.Fatalf("nil doctor returned %+v, %v", tree, err)
	}
	tree, err = CompatibilityTree(&texsandbox.Doctor{}, "", nil, SearchScope{})
	if tree != (SearchIdentity{}) || err != nil {
		t.Fatalf("unready doctor returned %+v, %v", tree, err)
	}
}

// The identity reads the collector and VERSION from the root it is given: two roots never share one.
func TestCompatibilityTreeFollowsItsRoot(t *testing.T) {
	root, doctor := compatibilityFixture(t)
	other := t.TempDir()
	writeSeedFixture(t, filepath.Join(other, "VERSION"), "2")
	writeSeedFixture(t, filepath.Join(other, "tex", "relatex-compat.sty"), "layer")
	first, second := checkedTree(t, root, doctor, nil, SearchScope{}).Key, checkedTree(t, other, doctor, nil, SearchScope{}).Key
	if first == "" || second == "" || first == second {
		t.Fatalf("different roots share an identity: %q %q", first, second)
	}
	if again := checkedTree(t, other, doctor, nil, SearchScope{}).Key; again != second {
		t.Fatalf("the same root changed its identity: %q %q", second, again)
	}
}

func writeSeedFixture(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestKeptLayerRequiresTheSameInputsAndIntactFiles(t *testing.T) {
	p := &Probe{Directory: t.TempDir(), main: "paper.tex", seedDir: t.TempDir(),
		doctor:        &texsandbox.Doctor{Report: map[string]any{"fingerprint": "installed"}},
		options:       Options{ExternalOnly: true, CompatibilityKey: "environment"},
		manifest:      Manifest{Files: []ManifestFile{{Path: "paper.tex", SHA256: "text"}, {Path: "preamble.sty", SHA256: "style"}}},
		compatibility: []CompatRequest{{Shim: "t1text", Cause: "missing TU/ptm"}}}
	writeSeedFixture(t, filepath.Join(p.Directory, "external/output/paper.aux"), "labels")
	p.keepSeed()
	cached := p.lockedSeed(true)
	if cached == nil || !slices.Equal(cached.compatibility, p.compatibility) || !slices.Equal(cached.names, []string{"paper.aux"}) {
		t.Fatalf("snapshot lost layer or files: %+v", cached)
	}
	for _, change := range []struct {
		name  string
		field *string
	}{
		{"main contents", &p.manifest.Files[0].SHA256}, {"preamble contents", &p.manifest.Files[1].SHA256},
		{"source renamed", &p.manifest.Files[1].Path}, {"environment", &p.options.CompatibilityKey},
	} {
		t.Run(change.name, func(t *testing.T) {
			prev := *change.field
			*change.field = "changed"
			defer func() { *change.field = prev }()
			if p.keptSeed(p.seedDir) != nil {
				t.Fatal("stale shim or aux files reused")
			}
		})
	}
	p.doctor.Report["fingerprint"] = "updated"
	if p.keptSeed(p.seedDir) != nil {
		t.Fatal("engine changed")
	}
	p.doctor.Report["fingerprint"] = "installed"
	path := filepath.Join(p.seedDir, "settled.json")
	record, ok := readSettledState(path)
	if !ok {
		t.Fatal("missing kept record")
	}
	record.Compatibility = nil
	writeSettledState(path, record)
	if p.keptSeed(p.seedDir) != nil {
		t.Fatal("lost shim accepted as a plain seed")
	}
	record.Compatibility = p.compatibility
	writeSettledState(path, record)
	writeSeedFixture(t, filepath.Join(p.seedDir, "build/paper.aux"), "damaged")
	if p.keptSeed(p.seedDir) != nil {
		t.Fatal("corrupt aux file trusted")
	}
}

func TestRememberedCompatibilityBuildsOrRediscoversFromScratch(t *testing.T) {
	warning := "Missing character: There is no é (U+00E9) in font cmr10!"
	for _, tc := range []struct {
		name, log string
		result    BuildResult
		want      []string
	}{
		{"hit", "", BuildResult{Compiled: true}, []string{"t1text"}},
		{"new shim", warning, BuildResult{Compiled: true}, []string{"t1text", "", "textmap"}},
		{"rejected stream", "", BuildResult{Compiled: true, ExtractionError: "page count"}, []string{"t1text", "", "textmap"}},
		{"failed", "", BuildResult{}, []string{"t1text", "", "textmap"}},
		{"unconverged", "", BuildResult{Compiled: true, UnresolvedReferencesOrRerun: true}, []string{"t1text", "", "textmap"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &Probe{Directory: t.TempDir(), options: Options{ExternalOnly: true}, seed: &Seed{compatibility: []CompatRequest{{"t1text", "original warning"}}}}
			root := filepath.Join(p.Directory, "external")
			p.main = "paper.tex"
			p.doctor = &texsandbox.Doctor{Report: map[string]any{"files": map[string]any{"lualatex.fmt": map[string]any{"path": "lualatex.fmt"}}}}
			b := build{strategy: "external", source: filepath.Join(root, "working"), output: filepath.Join(root, "output")}
			var temporary string
			var tried []string
			buildAll := func() []BuildResult {
				shim := ""
				if len(p.compatibility) > 0 {
					shim = p.compatibility[0].Shim
				}
				tried = append(tried, shim)
				log, result := "", BuildResult{Compiled: true}
				switch len(tried) {
				case 1:
					log, result = tc.log, tc.result
					writeSeedFixture(t, filepath.Join(b.source, p.main), "paper")
					writeSeedFixture(t, filepath.Join(root, "texmf-cache/luatex-cache/generic/names", "font"), "cached")
					temporary = p.environment(b, 1)["TMPDIR"]
					if temporary == "" {
						t.Fatal("variant lacks private TMPDIR")
					}
					writeSeedFixture(t, filepath.Join(temporary, "mktex.tmp"), "discard")
					writeSeedFixture(t, filepath.Join(root, "texmf-cache", "obsolete"), "old")
					writeSeedFixture(t, filepath.Join(root, "output", "paper.pdf"), "wrong")
					writeSeedFixture(t, filepath.Join(root, "output", "paper.aux"), "wrong")
					p.addDegradation(Degradation{Reason: "discard me"})
					p.recordReencoded([]ReencodedInput{{Path: "old"}})
					p.recordGeneratedFonts([]string{"old"})
				case 2:
					if _, err := os.Stat(temporary); !os.IsNotExist(err) {
						t.Fatalf("plain discovery inherited TMPDIR %s", temporary)
					}
					if _, err := os.Stat(root); !os.IsNotExist(err) || p.seed != nil || len(p.degradations)+len(p.reencoded)+len(p.generatedFonts) != 0 {
						t.Fatal("attempt leaked into plain discovery")
					}
					log = warning
				}
				writeSeedFixture(t, filepath.Join(root, "output", "pass-1.log"), log)
				return []BuildResult{result}
			}
			got := p.buildWithCompatibility(buildAll)
			if !got[0].Compiled || !slices.Equal(tried, tc.want) {
				t.Fatalf("rounds %q, result %+v", tried, got)
			}
		})
	}
}

func TestTreeSignatureTracksInstalledAndShadowingPackages(t *testing.T) {
	tree := t.TempDir()
	style := filepath.Join(tree, "tex", "outside-doctor.sty")
	writeSeedFixture(t, style, "old")
	roots := []inventoryRoot{{tree, wholeTree}}
	before := newTreeInventory(SearchScope{}).signature(roots)
	if before == "" {
		t.Fatal("could not inventory readable tree")
	}
	if newTreeInventory(SearchScope{}).signature(roots) != before {
		t.Fatal("stable tree missed")
	}
	info, err := os.Stat(style)
	if err != nil {
		t.Fatal(err)
	}
	writeSeedFixture(t, style, "new")
	if err := os.Chtimes(style, time.Time{}, info.ModTime()); err != nil {
		t.Fatal(err)
	}
	changed := newTreeInventory(SearchScope{}).signature(roots)
	if changed == before {
		t.Fatal("same-size, same-mtime rewrite missed")
	}
	writeSeedFixture(t, filepath.Join(tree, "local", "outside-doctor.sty"), "new")
	if newTreeInventory(SearchScope{}).signature(roots) == changed {
		t.Fatal("shadowing package missed")
	}
}

func TestTreeSignatureHandlesProductPublicationAndLinkedInputs(t *testing.T) {
	tree := t.TempDir()
	product := filepath.Join(tree, "paper.pdf")
	roots, products := []inventoryRoot{{tree, wholeTree}}, []string{product}
	before := newTreeInventory(SearchScope{Excluded: products}).signature(roots)
	writeSeedFixture(t, product, "published")
	if after := newTreeInventory(SearchScope{Excluded: products}).signature(roots); before == "" || after != before {
		t.Fatal("publishing a separately checked product changed the search tree key")
	}
	resource := filepath.Join(t.TempDir(), "VERSION")
	writeSeedFixture(t, resource, "1.0")
	if err := os.Symlink(resource, filepath.Join(tree, "VERSION")); err != nil {
		t.Skip(err)
	}
	linked := newTreeInventory(SearchScope{Excluded: products}).signature(roots)
	writeSeedFixture(t, resource, "2.0")
	if linked == before || newTreeInventory(SearchScope{Excluded: products}).signature(roots) == linked {
		t.Fatal("changed resource behind symlink missed")
	}
}

func TestMalformedKeptLayerIsRefused(t *testing.T) {
	p := &Probe{}
	directory := t.TempDir()
	writeSeedFixture(t, filepath.Join(directory, "build", "paper.aux"), "aux")
	record := settledState{SchemaVersion: settleVersion, Key: "key", Bibliography: p.bibliographyInputs(), CompatibilityKey: "environment", Files: map[string]string{"paper.aux": hexDigest([]byte("aux"))}}
	for _, invalid := range [][]CompatRequest{{{"unknown", "reason"}}, {{"t1text", ""}}, {{"t1text", "first"}, {"t1text", "second"}}} {
		record.Compatibility = invalid
		writeSettledState(filepath.Join(directory, "settled.json"), record)
		if _, ok := readSettledState(filepath.Join(directory, "settled.json")); ok {
			t.Fatalf("accepted invalid requests %v", invalid)
		}
	}
}

func compatibilityFixture(t *testing.T) (string, *texsandbox.Doctor) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a shell kpsewhich")
	}
	root := t.TempDir()
	t.Setenv("RELATEX_CACHE_ROOT", filepath.Join(root, "cache"))
	installation := filepath.Join(root, "texlive")
	config := filepath.Join(installation, "texmf.cnf")
	texmf := filepath.Join(installation, "texmf-dist")
	engine := filepath.Join(installation, "bin/lualatex")
	kpse := filepath.Join(filepath.Dir(engine), "kpsewhich")
	for name, value := range map[string]string{
		filepath.Join(root, "VERSION"):                   "1",
		filepath.Join(root, "tex", "relatex-compat.sty"): "layer",
		filepath.Join(texmf, "tex", "independent.sty"):   "package",
		filepath.Join(texmf, "ls-R"):                     "package index",
		config:                                           "config", engine: "engine",
	} {
		writeSeedFixture(t, name, value)
	}
	t.Setenv("FIXTURE_TREE", installation)
	t.Setenv("FIXTURE_EXTRA", filepath.Join(root, "configured"))
	writeSeedFixture(t, kpse, `#!/bin/sh
if [ "$1" = "-progname=bibtex" ]; then
  printf '%s:%s\n' "${FIXTURE_BIB:-.}" "${FIXTURE_BST:-.}"
  exit
fi
[ "$1" = "-progname=lualatex" ] && [ "$2" = "-engine=luahbtex" ] || exit 1
printf '%s\n' "${FIXTURE_SEARCH:-.}:$FIXTURE_EXTRA//latex" "$FIXTURE_TREE/texmf-dist" "$FIXTURE_TREE" "$FIXTURE_TREE/texmf.cnf"
`)
	if err := os.Chmod(kpse, 0o755); err != nil {
		t.Fatal(err)
	}
	return root, &texsandbox.Doctor{Engine: engine, Report: map[string]any{"ready": true, "files": map[string]any{"lualatex.fmt": map[string]any{"path": filepath.Join(texmf, "lualatex.fmt")}}}}
}

func TestCompatibilityTreeIdentifiesBuildInputs(t *testing.T) {
	root, doctor := compatibilityFixture(t)
	installation := filepath.Join(root, "texlive")
	config := filepath.Join(installation, "texmf.cnf")
	texmf := filepath.Join(installation, "texmf-dist")
	host := &Host{SearchPath: []string{filepath.Join(root, "shared") + "//"}}
	style := filepath.Join(root, "shared", "styles", "preamble.sty")
	writeSeedFixture(t, style, "old")
	identity := func() string { return checkedTree(t, root, doctor, host, SearchScope{}).Key }
	before := identity()
	if before == "" || identity() != before {
		t.Fatal("intact trees should permit reuse")
	}
	for _, name := range []string{filepath.Join(root, "VERSION"), filepath.Join(root, "tex", "relatex-compat.sty"), filepath.Join(texmf, "ls-R"), filepath.Join(installation, "tlpkg", "texlive.tlpdb"), config, style, filepath.Join(root, "configured/local/latex/psfig.sty")} {
		writeSeedFixture(t, name, "updated "+name)
		after := identity()
		if after == "" || before == after {
			t.Fatalf("identity missed %s", name)
		}
		before = after
	}
	t.Setenv("FIXTURE_SEARCH", "unresolved/relative")
	if identity() != "" {
		t.Fatal("reused compatibility with an unidentifiable LuaLaTeX search path")
	}
	t.Setenv("FIXTURE_SEARCH", ".")
	if err := os.Remove(filepath.Join(filepath.Dir(doctor.Engine), "kpsewhich")); err != nil {
		t.Fatal(err)
	}
	if identity() != "" {
		t.Fatal("unavailable lookup accepted")
	}
}

func TestCompatibilityTreeTracksBibTeXSearchPaths(t *testing.T) {
	root, doctor := compatibilityFixture(t)
	for _, tc := range []struct{ variable, name string }{{"FIXTURE_BIB", "sub/refs.bib"}, {"FIXTURE_BST", "journal.bst"}} {
		dir := filepath.Join(root, tc.variable)
		t.Setenv(tc.variable, dir)
		path := filepath.Join(dir, tc.name)
		writeSeedFixture(t, path, "first")
		before := checkedTree(t, root, doctor, nil, SearchScope{}).Key
		writeSeedFixture(t, path, "second edition")
		if after := checkedTree(t, root, doctor, nil, SearchScope{}).Key; before == "" || after == "" || before == after {
			t.Fatalf("missed edit to %s on BibTeX's search path", tc.name)
		}
	}
}

func TestCompatibilityTreeHonorsSearchDepth(t *testing.T) {
	root, doctor := compatibilityFixture(t)
	dir := filepath.Join(root, "shared")
	work := filepath.Join(dir, "cache")
	attempt := filepath.Join(work, "conversion-20261202-123-abc", "build.log")
	writeSeedFixture(t, attempt, "first build")
	writeSeedFixture(t, filepath.Dir(attempt)+".lock", "")
	// Both an author path and a kpsewhich path can contain the attempts cache.
	host := &Host{SearchPath: []string{dir}}
	t.Setenv("FIXTURE_SEARCH", dir)
	identity := func() string { return checkedTree(t, root, doctor, host, SearchScope{Work: work}).Key }
	before := identity()
	next := filepath.Join(work, "c-abc123")
	writeSeedFixture(t, filepath.Join(next, "build.log"), "another build")
	writeSeedFixture(t, next+".lock", "")
	if before == "" || identity() != before {
		t.Fatal("a nested cache attempt invalidated a nonrecursive search directory")
	}
	for _, name := range []string{"preamble.sty", "sub/foo.sty", "cache/styles/own.sty",
		"cache/conversion-20261202-123-xyz/own.sty", "conversion-20261202-123-abc/own.sty"} {
		writeSeedFixture(t, filepath.Join(dir, name), "new style")
		after := identity()
		if after == "" || after == before {
			t.Fatalf("adding %s failed to invalidate the key", name)
		}
		before = after
	}
	// A shallow visit through the host must still allow a later recursive visit.
	t.Setenv("FIXTURE_SEARCH", dir+"//")
	before = identity()
	writeSeedFixture(t, attempt, "updated")
	if after := identity(); before == "" || after == "" || before == after {
		t.Fatal("a recursive search missed a nested edit")
	}
}

func TestBackendSwitchDiscardsBibliographySeeds(t *testing.T) {
	for _, files := range [][]string{{"paper.bcf"}, {"paper.bbl"}, {"paper.bcf", "paper.bbl"}} {
		p := &Probe{Directory: t.TempDir(), seedDir: t.TempDir(), main: "paper.tex",
			options:  Options{ExternalOnly: true, CompatibilityKey: "tools"},
			doctor:   &texsandbox.Doctor{Report: map[string]any{"fingerprint": "engine"}},
			manifest: Manifest{Files: []ManifestFile{{Path: "paper.tex", SHA256: "biber"}}}}
		for _, file := range files {
			writeSeedFixture(t, filepath.Join(p.Directory, "external/output", file), "biber")
		}
		p.keepSeed()
		if p.keptSeed(p.seedDir) == nil {
			t.Fatalf("unchanged build lost %v", files)
		}
		p.manifest.Files[0].SHA256 = "bibtex"
		if p.keptSeed(p.seedDir) != nil {
			t.Fatalf("BibTeX inherited %v from Biber", files)
		}
	}
}

func TestBodyEditReusesLayerAuxAndBibliographyWithoutRequests(t *testing.T) {
	p := &Probe{Directory: t.TempDir(), main: "paper.tex", seedDir: t.TempDir(),
		doctor:        &texsandbox.Doctor{Report: map[string]any{"fingerprint": "installed"}},
		options:       Options{ExternalOnly: true, CompatibilityKey: "tools"},
		compatibility: []CompatRequest{{Shim: "t1text", Cause: "missing TU/ptm"}}}
	const preamble = "\\documentclass{article}\n\\usepackage{times}\n\\begin{document}\n"
	edit := func(text string) {
		writeSeedFixture(t, filepath.Join(p.Directory, "input/files", p.main), text)
		p.manifest.Files = []ManifestFile{{Path: p.main, SHA256: hexDigest([]byte(text))}}
	}
	edit(preamble + "First draft.")
	for _, ext := range []string{"aux", "bbl", "bcf", "run.xml"} {
		writeSeedFixture(t, filepath.Join(p.Directory, "external/output/paper."+ext), ext)
	}
	p.keepSeed()
	if got := p.keptSeed(p.seedDir); got == nil || len(got.names) != 4 {
		t.Fatalf("unchanged paper lost processor files: %+v", got)
	}
	edit(preamble + "Second draft.")
	p.manifest.Files = append(p.manifest.Files, ManifestFile{Path: "paper.tex~"}, ManifestFile{Path: "stray.log"})
	seed := p.lockedSeed(true)
	if seed == nil || !seed.retryPlain || !slices.Equal(seed.names, []string{"paper.aux", "paper.bbl"}) || !slices.Equal(seed.compatibility, p.compatibility) {
		t.Fatalf("edited paper inherited the wrong seed: %+v", seed)
	}
	dir := t.TempDir()
	seed.apply(dir)
	if readLog(filepath.Join(dir, "paper.aux")) != "aux" || isFile(filepath.Join(dir, "paper.bcf")) || readLog(filepath.Join(dir, "paper.bbl")) != "bbl" {
		t.Fatal("applied stale processor state")
	}
	if seed.bibliographySignature("paper") != nil {
		t.Fatal("the processor would not run: a database outside the paper may have changed")
	}
	edit("\\documentclass{article}\n\\begin{document}\nSecond draft.")
	if p.keptSeed(p.seedDir) != nil {
		t.Fatal("removed font package retained its shim")
	}
}

// A caller that pins every build to its own date (leeni) starts from the files of the build before, but they settle nothing: \today may
// have written them.
func TestAnotherBuildDateKeepsTheSeedAsAStart(t *testing.T) {
	p := &Probe{Directory: t.TempDir(), main: "paper.tex", seedDir: t.TempDir(),
		doctor:   &texsandbox.Doctor{Report: map[string]any{"fingerprint": "installed"}},
		options:  Options{ExternalOnly: true, CompatibilityKey: "tools", SourceDate: "monday"},
		manifest: Manifest{Files: []ManifestFile{{Path: "paper.tex", SHA256: "text"}}}}
	for _, ext := range []string{"aux", "bbl", "bcf"} {
		writeSeedFixture(t, filepath.Join(p.Directory, "external/output/paper."+ext), ext)
	}
	p.keepSeed()
	if seed := p.keptSeed(p.seedDir); seed == nil || seed.retryPlain {
		t.Fatalf("the same date lost its settled build: %+v", seed)
	}
	settled := p.settleKey()
	p.options.SourceDate = "tuesday"
	seed := p.keptSeed(p.seedDir)
	if seed == nil || !seed.retryPlain || !slices.Equal(seed.names, []string{"paper.aux", "paper.bbl"}) {
		t.Fatalf("another date: %+v", seed)
	}
	if p.settleKey() == settled {
		t.Fatal("a plain build settled on another date would be taken for this one's")
	}
}

// The last bibliography is a start only while nothing but the body changed: not beside one the author shipped since, nor after an
// edit of a chapter or style, which can switch the processor.
func TestTheLastBibliographyIsKeptForBodyEditsOnly(t *testing.T) {
	p := &Probe{Directory: t.TempDir(), main: "paper.tex", seedDir: t.TempDir(),
		doctor:  &texsandbox.Doctor{Report: map[string]any{"fingerprint": "installed"}},
		options: Options{ExternalOnly: true, CompatibilityKey: "tools", SearchHintOnly: true}}
	sources := func(preamble, body string, others ...ManifestFile) {
		text := preamble + "\n\\begin{document}\n" + body
		writeSeedFixture(t, filepath.Join(p.Directory, "input/files", p.main), text)
		p.manifest.Files = append([]ManifestFile{{Path: p.main, SHA256: hexDigest([]byte(text))}}, others...)
	}
	style := ManifestFile{Path: "prefix.tex", SHA256: "one"}
	sources("biber", "First", style)
	for _, ext := range []string{"aux", "bbl", "bcf"} {
		writeSeedFixture(t, filepath.Join(p.Directory, "external/output/paper."+ext), ext)
	}
	p.keepSeed()
	check := func(name string, want ...string) {
		t.Helper()
		if seed := p.keptSeed(p.seedDir); seed == nil || !slices.Equal(seed.names, want) {
			t.Errorf("%s: %+v", name, seed)
		}
	}
	sources("biber", "Second", style)
	check("body", "paper.aux", "paper.bbl")
	sources("bibtex", "Second", style)
	check("preamble", "paper.aux")
	sources("biber", "Second", ManifestFile{Path: "prefix.tex", SHA256: "two"})
	check("style", "paper.aux")
	sources("biber", "Second", style, ManifestFile{Path: "paper.bbl", SHA256: "shipped"})
	check("shipped since", "paper.aux")
}

func TestChangedBackendCanRetryWithoutAnIncompatibleAux(t *testing.T) {
	p := &Probe{Directory: t.TempDir(), options: Options{ExternalOnly: true}, seed: &Seed{retryPlain: true}}
	calls := 0
	built := p.buildWithCompatibility(func() []BuildResult {
		calls++
		return []BuildResult{{Compiled: p.seed == nil}}
	})
	if calls != 2 || !built[0].Compiled {
		t.Fatal("stale unshimmed aux prevented clean discovery")
	}
}

func TestAuthorSearchParentKeepsSourceEditsOutOfEnvironment(t *testing.T) {
	root, doctor := compatibilityFixture(t)
	parent := filepath.Join(root, "authors")
	source := filepath.Join(parent, "paper")
	main := filepath.Join(source, "paper.tex")
	writeSeedFixture(t, main, "old body")
	host := &Host{SearchPath: []string{parent}}
	scope := SearchScope{Source: source, Excluded: []string{main}}
	identity := func() SearchIdentity { return checkedTree(t, root, doctor, host, scope) }
	before := identity()
	writeSeedFixture(t, main, "new body")
	if before.Key == "" || before.HintOnly || identity() != before {
		t.Fatal("source contents leaked into the environment fingerprint")
	}
	style := filepath.Join(parent, "shared", "style.sty")
	writeSeedFixture(t, style, "style")
	if after := identity(); after.HintOnly || after.Key == before.Key {
		t.Fatal("missed qualified input in a small parent directory")
	}
	for i := range ancestorEntryLimit {
		writeSeedFixture(t, filepath.Join(parent, "cache", strconv.Itoa(i)), "contents")
	}
	broad := identity()
	for _, name := range []string{"benchmark.log", "REPORT.md", "notes.txt", "figure.PDF", "data.csv"} {
		writeSeedFixture(t, filepath.Join(parent, name), "no source")
	}
	writeSeedFixture(t, main, "another body edit")
	if !broad.HintOnly || broad.Key == "" || identity() != broad {
		t.Fatalf("broad search parent did not produce a stable first-pass hint: %+v", broad)
	}
	for _, name := range []string{"late.sty", "late.cls", "late.tex", "late.cfg", "late.bst", "late"} {
		last := identity()
		writeSeedFixture(t, filepath.Join(parent, name), "source")
		if identity() == last {
			t.Errorf("%s above the paper did not change the hint", name)
		}
	}
}

func checkedTree(t *testing.T, root string, doctor *texsandbox.Doctor, host *Host, scope SearchScope) SearchIdentity {
	t.Helper()
	tree, err := CompatibilityTree(doctor, root, host, scope)
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// A small folder above the paper is not read exactly when a larger one makes the key a hint: a note beside the paper's folder
// cost the next edit a whole conversion, while the folder above both was read as a hint.
func TestASmallParentBelowABroadOneIsAHintToo(t *testing.T) {
	root, doctor := compatibilityFixture(t)
	broad := filepath.Join(root, "authors")
	parent := filepath.Join(broad, "topic")
	source := filepath.Join(parent, "paper")
	writeSeedFixture(t, filepath.Join(source, "paper.tex"), "body")
	host := &Host{SearchPath: []string{parent, broad}}
	identity := func() SearchIdentity { return checkedTree(t, root, doctor, host, SearchScope{Source: source}) }
	if before := identity(); before.Key == "" || before.HintOnly {
		t.Fatalf("two small parents are read exactly: %+v", before)
	}
	for i := range ancestorEntryLimit {
		writeSeedFixture(t, filepath.Join(broad, "old", strconv.Itoa(i)), "contents")
	}
	before := identity()
	writeSeedFixture(t, filepath.Join(parent, "REPORT.md"), "a note")
	if !before.HintOnly || before.Key == "" || identity() != before {
		t.Errorf("a note beside the paper changed the hint: %+v, %+v", before, identity())
	}
	writeSeedFixture(t, filepath.Join(parent, "shared.sty"), "a style")
	if identity() == before {
		t.Error("a style beside the paper did not change the hint")
	}
}
