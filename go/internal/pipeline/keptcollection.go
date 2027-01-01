package pipeline

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/bibstyle"
	"github.com/sarielhp/relatex/internal/collectbundle"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/engine"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/input"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// A collection (decision 206) is kept and used again only while nothing it was made from has changed. The
// recorder names what LuaLaTeX opened. It cannot name what other programs read (the bibliography, EPS
// figures, hints), nor a file that was looked for and not there. So the paper is listed as the snapshot
// lists it, and every file that came, went or changed makes a new collection, but for the files no build of
// relatex's reads. Outside the paper, the TeX installation and the search folders are identified as rlx
// identifies them.

// PaperState is the paper and its options as they were when a conversion began.
type PaperState struct {
	c          *conversion
	takenAt    int64
	exclusions []string
	sources    []collectbundle.FileStamp
	machine    func() machine
	ours       func() []string          // outsideOurs, asked once: the outputs do not change before the collection is made
	outside    map[string]outsideAnswer // by main file, asked once
}

// outsideAnswer is what outsideIdentity found.
type outsideAnswer struct {
	key   string
	broad bool
}

// machine is what a collection takes from the computer: the TeX programs, the installed fonts, and the
// helpers the TeX sandbox runs.
type machine struct {
	doctor  *texsandbox.Doctor
	fonts   string
	helpers ojson.Object
}

// ReadPaperState lists the paper as its snapshot would, before the conversion reads any of it: an edit made
// while the collection runs then shows in the next run.
func ReadPaperState(o Options) (state *PaperState, err error) {
	defer recovered(&err)
	c := &conversion{options: o, input: realPath(o.Input)}
	if o.Output != "" {
		c.output = absolutePath(o.Output)
	}
	if o.Product != "" {
		c.product = absolutePath(o.Product)
	}
	state = &PaperState{c: c, takenAt: time.Now().UnixNano(), exclusions: slices.Concat(o.SnapshotExclusions, c.earlierOutputs())}
	if o.Cache != "" && o.Cache != "auto" && o.Cache != "off" {
		state.exclusions = append(state.exclusions, absolutePath(o.Cache))
	}
	state.askOnce()
	go func() {
		defer func() { _ = recover() }() // whoever asks for it meets the failure
		state.machine()
	}()
	directory := c.inputDirectory()
	if directory == "" {
		return state, nil
	}
	for _, name := range input.SourceNames(directory, slices.Concat(state.exclusions, c.reviewFiles())) {
		if unreadName(name) {
			continue
		}
		if stamp, regular := collectbundle.StampFile(name, filepath.Join(directory, filepath.FromSlash(name))); regular {
			state.sources = append(state.sources, stamp)
		}
	}
	return state, nil
}

// askOnce prepares what is asked about the computer and the folders around the paper.
func (s *PaperState) askOnce() {
	s.machine, s.ours, s.outside = sync.OnceValue(s.c.identifyMachine), sync.OnceValue(s.outsideOurs), map[string]outsideAnswer{}
}

// searched identifies what the author's search folders hold, with all below them, for the stage cache of the engine
// and a resumed run. Where that cannot be said it is this attempt alone, and no earlier build is taken.
func (c *conversion) searched() string {
	state := c.state
	if state == nil {
		state = &PaperState{c: c}
		state.askOnce()
	}
	if key, broad := state.outsideIdentity(asString(c.archive.Manifest["main"])); key != "" && !broad {
		return key
	}
	return c.directory
}

// host is the build of the author's search paths: the one the conversion has settled, else as it will.
func (s *PaperState) host(main string) *engine.Host {
	if s.c.options.Host != nil {
		return s.c.options.Host
	}
	return s.c.authorHost(main)
}

// identifyMachine asks kpsewhich twice, side by side: each takes as long as all the rest.
func (c *conversion) identifyMachine() machine {
	helpers := make(chan ojson.Object, 1)
	go func() {
		defer close(helpers)
		defer func() { _ = recover() }() // a helper that cannot be read is no helper of this machine
		helpers <- c.sandboxHelpers(&texsandbox.Doctor{Engine: command.Executable(c.options.Engine)})
	}()
	return machine{doctor: texsandbox.Current(c.options.Engine), fonts: fontInventory(nil), helpers: <-helpers}
}

// Exclusions are the paths the paper's snapshot leaves out: the caller's, and what relatex wrote there.
func (s *PaperState) Exclusions() []string { return slices.Clone(s.exclusions) }

// earlierOutputs are the paths in the paper that conversions wrote, to this output directory or another, and that
// are still as they wrote them.
func (c *conversion) earlierOutputs() []string {
	paths := []string{}
	if c.product != "" {
		paths = append(paths, c.product)
	}
	if c.options.Records == "" {
		return paths
	}
	c.adoptOlderRecords()
	if c.output != "" {
		paths = append(paths, c.outputExclusions()...)
	}
	for _, state := range c.recordedRoots() {
		if state.Root != c.output {
			paths = append(paths, state.places()...)
		}
	}
	return paths
}

// kept is the state as the collection made from it records it: the listed files with the digests of the
// snapshot, what LaTeX read and wrote, and the outside identity (taken before LaTeX ran).
func (s *PaperState) kept(c *conversion, outside string, broad bool) *collectbundle.Kept {
	digests := c.sourceDigests()
	kept := &collectbundle.Kept{TakenAt: s.takenAt, Outside: outside}
	for _, stamp := range s.sources {
		if digest, captured := digests[stamp.Path]; captured {
			stamp.SHA256 = digest
			kept.Sources = append(kept.Sources, stamp)
			delete(digests, stamp.Path)
		}
	}
	for _, name := range sortedNames(digests) {
		// It came after the listing: with no time on record, its digest decides.
		if !unreadName(name) {
			stamp, _ := collectbundle.StampFile(name, filepath.Join(c.archive.Directory, "files", filepath.FromSlash(name)))
			kept.Sources = append(kept.Sources, collectbundle.FileStamp{Path: name, SHA256: digests[name], Size: stamp.Size})
		}
	}
	c.recordedFiles(kept)
	if broad {
		kept.Lookups = s.lookups(c, asString(c.archive.Manifest["main"]))
	}
	return kept
}

func sortedNames(digests map[string]string) []string {
	names := make([]string, 0, len(digests))
	for name := range digests {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// recordedFiles adds what the recorder names beside the author's own inputs: the files LaTeX wrote, and
// the ones it read from the TeX installation, which can change in place without its package index.
func (c *conversion) recordedFiles(kept *collectbundle.Kept) {
	recorders, _ := filepath.Glob(filepath.Join(filepath.Dir(c.pdf), "*.fls"))
	main := path.Dir(asString(c.archive.Manifest["main"]))
	seen := map[string]bool{}
	for _, recorder := range recorders {
		record, err := collectbundle.ParseFLS(recorder)
		if err != nil {
			fail("%v", err)
		}
		for _, written := range record.Outputs {
			if _, name, found := strings.Cut(filepath.ToSlash(written), "/external/output/"); found {
				kept.Written = append(kept.Written, collectbundle.FileStamp{Path: path.Join(main, name),
					SHA256: bodyDigest(filepath.Join(c.probe, "external", "output", filepath.FromSlash(name)))})
			}
		}
		for _, read := range record.Inputs {
			if seen[read] || !collectbundle.IsSystemTeXPath(read) || comesAndGoes(read) || strings.Contains(filepath.ToSlash(read), "/luatex-cache/") {
				continue
			}
			seen[read] = true
			if stamp, regular := collectbundle.StampFile(read, read); regular {
				stamp.SHA256 = command.FileDigest(read)
				kept.System = append(kept.System, stamp)
			}
		}
	}
	slices.SortFunc(kept.Written, func(a, b collectbundle.FileStamp) int { return strings.Compare(a.Path, b.Path) })
}

// bodyDigest is a text's digest without its first comments: filecontents writes the day into them.
func bodyDigest(file string) string {
	text, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	for bytes.HasPrefix(text, []byte("%%")) {
		_, text, _ = bytes.Cut(text, []byte("\n"))
	}
	sum := sha256.Sum256(text)
	return hex.EncodeToString(sum[:])
}

// scratchExtensions are the files that LaTeX writes anew in every build. Any other file that it wrote and that came to
// the paper since is the same one only while it says the same: the author may have put another refs.bib in the place
// of the one in filecontents.
var scratchExtensions = append(strings.Fields("idx ilg ind glo glg gls acn alg acr lol loa auxlock"), artifacts.AuthorBuildProducts...)

// writtenAgain is whether a file that came to the paper is what LaTeX writes there itself.
func writtenAgain(directory, name string, written []collectbundle.FileStamp) bool {
	return slices.ContainsFunc(written, func(stamp collectbundle.FileStamp) bool {
		if stamp.Path != name {
			return false
		}
		scratch := slices.ContainsFunc(scratchExtensions, func(extension string) bool { return strings.HasSuffix(name, "."+extension) })
		return scratch || stamp.SHA256 != "" && stamp.SHA256 == bodyDigest(filepath.Join(directory, filepath.FromSlash(name)))
	})
}

// Changed names the first thing the bundle was made from that is no longer as it was, "" when nothing is.
func (s *PaperState) Changed(b *collectbundle.Bundle) (reason string) {
	defer func() {
		if value := recover(); value != nil {
			if !isFailureOrError(value) {
				panic(value)
			}
			reason = "the kept collection could not be checked: " + failureMessage(value)
		}
	}()
	kept := b.Manifest.Kept
	if kept == nil {
		return "the collection does not say what it was made from"
	}
	if reason := s.sourcesChanged(kept, b.Manifest.Main); reason != "" {
		return reason
	}
	for _, stamp := range kept.System {
		if !stamp.SameAs(stamp.Path, kept.TakenAt) {
			return "TeX file changed: " + stamp.Path
		}
	}
	outside, broad := s.outsideIdentity(b.Manifest.Main)
	if outside == "" || outside != kept.Outside {
		return "the TeX installation or a search folder changed"
	}
	if broad && (kept.Lookups == nil || kept.Lookups.Found == "" || s.lookUp(b.Manifest.Main, kept.Lookups, 0) != kept.Lookups.Found) {
		return "a file that the paper looks for in a search folder changed"
	}
	return ""
}

func (s *PaperState) sourcesChanged(kept *collectbundle.Kept, main string) string {
	directory := s.c.inputDirectory()
	if directory == "" {
		return ""
	}
	published := s.c.publishedNames(directory, main)
	now := map[string]bool{}
	for _, stamp := range s.sources {
		if !slices.Contains(published, stamp.Path) {
			now[stamp.Path] = true
		}
	}
	aside := asideNames(main)
	overwritten := func(name string) bool {
		return slices.ContainsFunc(kept.Written, func(stamp collectbundle.FileStamp) bool { return stamp.Path == name })
	}
	for _, stamp := range kept.Sources {
		present := now[stamp.Path]
		delete(now, stamp.Path)
		if aside(stamp.Path) || overwritten(stamp.Path) {
			continue
		}
		if !present {
			return "source file removed: " + stamp.Path
		}
		if !s.builtElsewhere(stamp.Path, main) && !stamp.SameAs(filepath.Join(directory, filepath.FromSlash(stamp.Path)), kept.TakenAt) {
			return "source file changed: " + stamp.Path
		}
	}
	for _, stamp := range s.sources {
		if now[stamp.Path] && !aside(stamp.Path) && !writtenAgain(directory, stamp.Path, kept.Written) {
			return "source file added: " + stamp.Path
		}
	}
	return ""
}

// publishedNames are the files beside the main file that rlx or --publish wrote, which the snapshot leaves out.
func (c *conversion) publishedNames(directory, main string) []string {
	digests := map[string]string{}
	for _, product := range productFiles(directory, main) {
		for _, target := range publicationPaths(product) {
			if name, inside := fspath.Cut(directory, target); inside && isFile(target) {
				digests[name] = command.FileDigest(target)
			}
		}
	}
	return c.excludePublished(directory, main, digests)
}

// unreadExtensions are the reports and scratch files of the programs around TeX: no program relatex runs
// opens one, whichever document it belongs to.
var unreadExtensions = strings.Fields(".log .fls .fdb_latexmk .synctex .synctex.gz .synctex(busy) .synctex.gz(busy) .blg .ilg .glg .alg .swp .bak .orig")

// unreadAuthorFiles are the files of the paper's relatex/ directory that do not reach the collection: their
// settings come in as options, or an export reads them from the paper itself.
var unreadAuthorFiles = []string{authordir.Config, authordir.Alt, authordir.AltReview, authordir.Lint, authordir.Judge, authordir.MathMeanings}

// reviewPages are the pages relatex alt writes for the author, in the directory it runs in or the output directory.
var reviewPages = []string{"alt-review.html", "alt-rank.html", "alt-rank-figure.html"}

// unreadName is whether a file of the paper is one that no program relatex runs reads: hidden files (the
// version control's, an editor's; gitinfo2's .gin is a TeX file), backups, reports and relatex's own.
func unreadName(name string) bool {
	hidden := strings.HasPrefix(name, ".") || strings.Contains(name, "/.")
	base := path.Base(name)
	if hidden && !strings.HasSuffix(base, ".gin") {
		return true
	}
	if strings.HasSuffix(base, "~") || (strings.HasPrefix(base, "#") && strings.HasSuffix(base, "#")) {
		return true
	}
	if slices.ContainsFunc(unreadExtensions, func(extension string) bool { return strings.HasSuffix(base, extension) }) {
		return true
	}
	if slices.Contains(reviewPages, base) || strings.HasPrefix(base, authordir.AltReviewKept) || (strings.HasSuffix(base, ".el") && path.Base(path.Dir(name)) == "auto") { // AUCTeX's
		return true
	}
	return slices.ContainsFunc(unreadAuthorFiles, func(file string) bool { return name == file || strings.HasSuffix(name, "/"+file) })
}

// asideNames tells the files another build of the paper writes beside it: the engine sets the main file's
// aside before its own builds (artifacts.AuthorBuildProducts). Where TeX did read one from the paper, the
// recorder named it, and that check stands.
func asideNames(main string) func(name string) bool {
	directory, job := path.Dir(main), engine.JobName(main)
	return func(name string) bool {
		base := path.Base(name)
		return path.Dir(name) == directory && (base == job+".pdf" || base == job+".xdv" || base == job+".dvi" || artifacts.IsAuthorBuildProduct(base, job))
	}
}

// elsewhereExtensions are what a build writes beside its source, with the bibliography and the indexes.
var elsewhereExtensions = append(strings.Fields("pdf xdv dvi bbl idx ind glo gls acn acr"), artifacts.AuthorBuildProducts...)

// builtElsewhere is whether a listed file is what the build of another document in the paper's directory
// writes over and over: its auxiliary files, and the PDF beside its source. Only TeX reads these, so the
// recorder names the ones the paper uses. One that comes or goes still counts: TeX looks for them by name.
func (s *PaperState) builtElsewhere(name, main string) bool {
	own := strings.TrimSuffix(main, path.Ext(main))
	return slices.ContainsFunc(elsewhereExtensions, func(extension string) bool {
		stem, matches := strings.CutSuffix(name, "."+extension)
		return matches && stem != own && slices.ContainsFunc(s.sources, func(stamp collectbundle.FileStamp) bool {
			return strings.EqualFold(path.Ext(stamp.Path), ".tex") && strings.TrimSuffix(stamp.Path, path.Ext(stamp.Path)) == stem
		})
	})
}

// outsideIdentity identifies what the collection reads outside the paper: the programs, the TeX trees by
// their package indexes, the search folders of TeX and BibTeX file by file, and the fonts installed. The
// paper is listed by itself. "" when a tree cannot be identified. A folder above the paper that is too large
// to list (broad) counts by the names in it; the files the build read are among its dependencies, and what the
// paper names below it is looked up (lookups).
func (s *PaperState) outsideIdentity(main string) (key string, broad bool) {
	answer, asked := s.outside[main]
	if !asked {
		answer.key, answer.broad = s.identifyOutside(main)
		s.outside[main] = answer
	}
	return answer.key, answer.broad
}

func (s *PaperState) identifyOutside(main string) (key string, broad bool) {
	directory := s.c.inputDirectory()
	passed := s.passingOutside()
	scope := engine.SearchScope{Source: directory, Passed: passed, Excluded: s.ours()}
	of := s.machine()
	tree := stageValue(engine.CompatibilityTree(of.doctor, s.c.options.Root, s.host(main), scope))
	if tree.Key == "" {
		return "", false
	}
	names := []string{}
	if tree.HintOnly {
		var known bool
		if names, known = s.namesAbove(main, passed); !known {
			return "", true
		}
	}
	return digest([]any{of.doctor.Fingerprint(), tree.Key, strings.Join(names, "\x00"), of.fonts, of.helpers}), tree.HintOnly
}

// passingOutside tells the files of a search folder that say nothing about a build: relatex's own and those that come
// and go without one noticing.
func (s *PaperState) passingOutside() func(name string) bool {
	ours := s.ours()
	return func(name string) bool { return slices.Contains(ours, name) || comesAndGoes(name) }
}

// comesAndGoes is whether a file is hidden, a backup, a report, what another document's build leaves, or what relatex and
// luaotfload keep for themselves. An .aux file is none of these: xr reads the labels of another document from it.
func comesAndGoes(name string) bool {
	base := filepath.Base(name)
	return unreadName(base) || base == "luatex-cache" || fspath.Within(command.CacheRoot(), name) ||
		slices.ContainsFunc(artifacts.AuthorBuildProducts, func(extension string) bool {
			return extension != "aux" && strings.HasSuffix(base, "."+extension)
		})
}

// searchedBibliography are the databases and styles the build asked for that lie in the caller's BIBINPUTS and
// BSTINPUTS folders: BibTeX and biber read them, and LaTeX's recorder does not know it.
func (c *conversion) searchedBibliography() []collectbundle.Dependency {
	host := c.host()
	if host == nil || c.pdf == "" {
		return nil
	}
	main := filepath.Dir(filepath.FromSlash(asString(c.archive.Manifest["main"])))
	request := bibstyle.ReadRequest(filepath.Dir(c.pdf), strings.TrimSuffix(filepath.Base(c.pdf), ".pdf"),
		filepath.Join(c.probe, "external", "working", main), filepath.Join(c.probe, "input", "files", main))
	return append(searchedFiles(host.BibPath, request.Databases, ".bib"), searchedFiles(host.BstPath, request.Styles, ".bst")...)
}

// searchedFiles are the named files in the folders of a search path, each a dependency. The folders below a
// "//" are identified whole (outsideIdentity).
func searchedFiles(folders, names []string, extension string) []collectbundle.Dependency {
	dependencies := []collectbundle.Dependency{}
	for _, folder := range folders {
		folder = strings.TrimPrefix(folder, "!!")
		if !filepath.IsAbs(folder) || strings.Contains(folder, "//") {
			continue
		}
		for _, name := range names {
			file := filepath.Join(folder, filepath.FromSlash(strings.TrimSuffix(name, extension)+extension))
			if stamp, regular := collectbundle.StampFile(file, file); regular {
				dependencies = append(dependencies, collectbundle.Dependency{Path: file, SHA256: command.FileDigest(file), Size: stamp.Size})
			}
		}
	}
	return dependencies
}
