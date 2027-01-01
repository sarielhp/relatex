package engine

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/overload"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// SearchScope identifies source files already covered by the snapshot and products
// checked by the publication stamp. Work is the conversion attempts directory.
type SearchScope struct {
	Source, Work string
	Excluded     []string
	// Passed, when given, names entries below the search folders that identify nothing.
	Passed func(path string) bool
}

// SearchIdentity distinguishes a speculative first-pass hint from a fingerprint
// sufficiently complete to skip TeX or reuse a generated bibliography outright.
type SearchIdentity struct {
	Key      string
	HintOnly bool
}

// Kpathsea's path variables for TeX, Lua, graphics, fonts and bibliography
// formats, including their secondary variable names (kpsewhich -help-formats).
var bibVariables = strings.Fields("$BIBINPUTS $BSTINPUTS $TEXBIB")
var searchVariables = append(strings.Fields("$TEXINPUTS $LUAINPUTS $CLUAINPUTS $TEXPICTS $TFMFONTS $VFFONTS $TEXFONTMAPS $ENCFONTS $T1FONTS $OPENTYPEFONTS $TTFONTS $TEXFONTS $T1INPUTS $TEXPSHEADERS $PSHEADERS"), bibVariables...)

// CompatibilityTree fingerprints the installed package indexes and the author's search paths.
func CompatibilityTree(doctor *texsandbox.Doctor, root string, host *Host, scope SearchScope) (_ SearchIdentity, err error) {
	defer stagefail.RecoverError(&err)
	return compatibilityTree(*doctor, root, host, scope), nil
}

func compatibilityTree(doctor texsandbox.Doctor, root string, host *Host, scope SearchScope) SearchIdentity {
	if !doctor.Ready() {
		return SearchIdentity{}
	}

	collector := filepath.Join(root, "tex")
	// These are configuration queries. Loading the multi-megabyte filename
	// databases for each expansion costs more than the fingerprint itself.
	env := command.Environment(texsandbox.WithGeneratedFonts(map[string]string{"TEXMFDBS": os.DevNull}))
	kpse := command.Sibling(doctor.Engine, "kpsewhich")
	layout := pathQuery(kpse, env, "-progname=lualatex", "-engine=luahbtex", "-expand-braces="+command.SearchList(searchVariables...),
		"-expand-path=$TEXMF", "-var-value=TEXMFROOT", "-all", "texmf.cnf")
	lines := strings.Split(strings.ReplaceAll(layout, "\r\n", "\n"), "\n")
	if len(lines) < 4 || lines[0] == "" || lines[1] == "" || !filepath.IsAbs(lines[2]) {
		return SearchIdentity{}
	}
	search, installation, configs := lines[1], lines[2], lines[3:]

	dist := filepath.Join(installation, "texmf-dist")
	index := filepath.Join(dist, "ls-R")
	database := filepath.Join(installation, "tlpkg", "texlive.tlpdb")
	if !isFile(index) && !isFile(database) {
		return SearchIdentity{}
	}
	trees := []string{doctor.FormatPath(), doctor.Engine, collector, filepath.Join(root, "VERSION"), texsandbox.GeneratedFontsDir(), index, database}
	for _, path := range command.SplitSearchList(search) {
		if !fspath.Equal(path, dist) {
			trees = append(trees, path)
		}
	}

	// texmf.cnf can change search order without changing any of the packages.
	trees = append(trees, configs...)
	var roots []inventoryRoot
	for _, path := range trees {
		roots = append(roots, inventoryRoot{path, wholeTree})
	}
	// BibTeX can have its own program-specific paths in texmf.cnf. Add the
	// explicit author overrides separately from both programs' defaults.
	bibSearch := pathQuery(kpse, env, "-progname=bibtex", "-expand-braces="+command.SearchList(bibVariables...))
	if bibSearch == "" {
		return SearchIdentity{}
	}
	searches := []string{lines[0], bibSearch}
	if host != nil {
		searches = append(searches, command.SearchList(host.SearchPath...), command.SearchList(host.BibPath...), command.SearchList(host.BstPath...))
	}

	for _, searchPath := range searches {
		configured, ok := searchRoots(searchPath)
		if !ok {
			return SearchIdentity{}
		}
		roots = append(roots, configured...)
	}
	inv := newTreeInventory(scope)
	inv.managed = dist
	inv.realManaged, _ = filepath.EvalSymlinks(dist) // also recognize an author's symlink into this installation
	tree := inv.signature(roots)
	if tree == "" {
		return SearchIdentity{}
	}
	return SearchIdentity{hexDigest([]byte(tree + "\x00" + strings.Join(searches, "\x00"))), inv.hintOnly}
}

func pathQuery(kpse string, env []string, args ...string) string {
	cmd := overload.Command(kpse, args...)
	cmd.Env = env
	data, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

type inventoryDepth int

const (
	directFiles inventoryDepth = iota + 1
	qualifiedTree
	wholeTree
)

type inventoryRoot struct {
	path  string
	depth inventoryDepth
}

func searchDirectory(path string, recursive bool) inventoryRoot {
	if recursive {
		return inventoryRoot{path, wholeTree}
	}
	return inventoryRoot{path, qualifiedTree}
}

// A recursive kpathsea component may have a suffix (tree//latex). Inventory
// everything below its prefix. The build's "." is covered by the source snapshot.
func searchRoots(search string) ([]inventoryRoot, bool) {
	var roots []inventoryRoot
	for _, raw := range command.SplitSearchList(search) {
		path := strings.TrimPrefix(raw, "!!")
		// An unset configuration variable survives -expand-braces literally.
		if path == "" || path == "." || path == "./" || slices.Contains(searchVariables, path) {
			continue
		}
		if !filepath.IsAbs(path) || strings.ContainsAny(path, "${}~\r\n") {
			return nil, false
		}
		slash := filepath.ToSlash(path)
		// Cleaning ".." across a symlink can identify a different physical tree.
		if slices.Contains(strings.Split(slash, "/"), "..") {
			return nil, false
		}
		root, _, recursive := strings.Cut(slash, "//")
		if root == "" {
			return nil, false
		}
		roots = append(roots, searchDirectory(filepath.FromSlash(root), recursive))
	}
	return roots, true
}

type treeInventory struct {
	scope                SearchScope
	managed, realManaged string
	hintOnly             bool
	limited              bool // bounded scan of a nonrecursive ancestor of the source
	sum                  hash.Hash
	excluded             map[string]bool
	seen                 map[string]inventoryDepth
}

// Change time detects an in-place rewrite even when its size and mtime were restored.
// Where change times are unavailable, hash regular files. An unreadable tree disables reuse.
func newTreeInventory(scope SearchScope) *treeInventory {
	inv := &treeInventory{scope: SearchScope{Source: scope.Source, Work: scope.Work, Passed: scope.Passed}, sum: sha256.New(), seen: map[string]inventoryDepth{}, excluded: map[string]bool{}}
	for _, path := range scope.Excluded {
		inv.excluded[filepath.Clean(path)] = true
	}
	return inv
}

func (inv *treeInventory) signature(roots []inventoryRoot) string {
	// One folder too large to inventory makes the whole key a hint; the small ones then need no more than it.
	inv.hintOnly = slices.ContainsFunc(roots, func(root inventoryRoot) bool {
		path := filepath.Clean(root.path)
		return inv.aboveSource(path, root.depth) && inv.exactAncestor(path).broad
	})
	for _, root := range roots {
		path := filepath.Clean(root.path)
		if !filepath.IsAbs(path) {
			return ""
		}
		if inv.seen[path] < root.depth && inv.aboveSource(path, root.depth) {
			if !inv.authorAncestor(path) {
				return ""
			}
			continue
		}
		if !inv.record(path, root.depth) {
			return ""
		}
	}
	return hex.EncodeToString(inv.sum.Sum(nil))
}

// A nonrecursive "../:" can still resolve a qualified name like sub/foo.sty.
// Inventory small parent trees exactly. A parent containing the entire projects
// cache supplies only a speculative seed, never proof that TeX can be skipped.
const ancestorEntryLimit = 256

// aboveSource reports whether a search directory is a nonrecursive one that holds the source.
func (inv *treeInventory) aboveSource(path string, depth inventoryDepth) bool {
	return depth == qualifiedTree && inv.scope.Source != "" && fspath.Within(path, inv.scope.Source)
}

type ancestorInventory struct {
	sum             []byte
	recorded, broad bool
}

// exactAncestor inventories a parent tree; broad for one with too many entries, or with the projects cache.
func (inv *treeInventory) exactAncestor(path string) ancestorInventory {
	// A first run can create hundreds of cache files under the parent. Use
	// the same scope before and after that publication.
	if fspath.Within(path, command.CacheRoot()) {
		return ancestorInventory{broad: true}
	}
	probe := treeInventory{scope: inv.scope, excluded: inv.excluded, managed: inv.managed, realManaged: inv.realManaged, seen: map[string]inventoryDepth{}, sum: sha256.New(), limited: true}
	recorded := probe.record(path, qualifiedTree)
	return ancestorInventory{sum: probe.sum.Sum(nil), recorded: recorded, broad: !recorded && len(probe.seen) >= ancestorEntryLimit}
}

func (inv *treeInventory) authorAncestor(path string) bool {
	if inv.hintOnly {
		if !inv.record(path, directFiles) {
			return false
		}
	} else {
		exact := inv.exactAncestor(path)
		if !exact.recorded {
			return false
		}
		_, _ = fmt.Fprintf(inv.sum, "qualified:%x\x00", exact.sum)
	}
	inv.seen[path] = qualifiedTree
	return true
}

func (inv *treeInventory) record(path string, depth inventoryDepth) bool {
	if inv.limited && len(inv.seen) >= ancestorEntryLimit {
		return false
	}
	// An author search path may name the filesystem root. Do ordinary discovery there.
	if filepath.Dir(path) == path {
		return false
	}
	if inv.excluded[path] {
		return true
	}
	_, _ = fmt.Fprintf(inv.sum, "%s\x00", path)
	if inv.seen[path] >= depth {
		return true
	}
	inv.seen[path] = depth
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return true
	}
	if err != nil {
		return false
	}
	_, _ = fmt.Fprintf(inv.sum, "%d\x00", info.Mode())
	if info.Mode()&os.ModeSymlink != 0 {
		target, linkErr := filepath.EvalSymlinks(path)
		// A dangling link cannot currently satisfy a lookup.
		if linkErr != nil {
			return os.IsNotExist(linkErr)
		}
		if depth == directFiles {
			targetInfo, statErr := os.Stat(target)
			if statErr == nil && targetInfo.IsDir() {
				return true
			}
		}
		return inv.record(target, depth)
	}
	if !info.IsDir() {
		return inv.file(path, info)
	}
	if (inv.managed != "" && fspath.Within(inv.managed, path)) || (inv.realManaged != "" && fspath.Within(inv.realManaged, path)) {
		return true // The managed directory's ls-R and tlpdb are fingerprinted separately.
	}
	return inv.directory(path, depth)
}

// command.MakeShortTemp names conversion attempts c-<6 base-36 chars> (legacy: conversion-YYYYMMDD-PID-nonce).
// Each attempt has a sibling lock in the same work directory.
var attemptName = regexp.MustCompile(`^(?:c-[0-9a-z]{6}|conversion-[0-9]{8}-[0-9]+-[0-9a-z]+)$`)

func attemptEntry(work string, entry os.DirEntry) bool {
	name, lock := strings.CutSuffix(entry.Name(), ".lock")
	if !attemptName.MatchString(name) {
		return false
	}
	base := filepath.Join(work, name)
	if lock {
		attempt, err := os.Lstat(base)
		return entry.Type().IsRegular() && err == nil && attempt.IsDir()
	}
	marker, err := os.Lstat(base + ".lock")
	return entry.IsDir() && err == nil && marker.Mode().IsRegular()
}

// notSources are the extensions of files that neither select a package nor a bibliography processor: reports, pictures, data,
// archives and programs. TeX may read one, but it reads it afresh in every build, and the seed that a hint permits is only
// where that build starts. Counted, a note saved in a folder above the paper cost the next edit a whole conversion.
var notSources = strings.Fields("txt md pdf png jpg jpeg svg gif eps ps ipe html css js json jsonl yaml yml toml xml csv tsv dat db gz zst xz zip tar tgz epub docx pptx xlsx " +
	"rb py jl go c h cpp sh ipynb lock bak orig tmp swp")

// noHint reports whether a file of a folder above the source tells nothing about the packages that its build finds.
func noHint(name string) bool {
	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	return strings.HasSuffix(name, "~") || slices.Contains(stale, extension) || slices.Contains(notSources, extension)
}

func (inv *treeInventory) directory(path string, depth inventoryDepth) bool {
	// Directory membership is recorded by its sorted entries. Ignoring directory
	// mtimes lets publication of a checked product leave the source identity intact.
	entries, err := os.ReadDir(path)
	if err != nil {
		return false
	}
	// A qualified name such as sub/foo.sty reaches below a nonrecursive search
	// component too. The conversion's own attempts can change on every run.
	for _, entry := range entries {
		if depth == directFiles && (entry.IsDir() || noHint(entry.Name())) {
			continue
		}

		if inv.scope.Passed != nil && inv.scope.Passed(filepath.Join(path, entry.Name())) {
			continue
		}
		if depth == qualifiedTree && path == inv.scope.Work && attemptEntry(path, entry) {
			continue
		}
		if !inv.record(filepath.Join(path, entry.Name()), depth) {
			return false
		}
	}
	return true
}

func (inv *treeInventory) file(path string, info os.FileInfo) bool {
	if !info.Mode().IsRegular() {
		return false
	}
	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return false
	}
	// Some filesystems expose no change time or only whole seconds. Two writes can
	// then have the same size, mtime and change time. Use the bytes in that case.
	if header.ChangeTime.Nanosecond() == 0 {
		digest, readErr := command.DigestFile(path)
		_, _ = fmt.Fprint(inv.sum, digest)
		return readErr == nil
	}
	_, _ = fmt.Fprintf(inv.sum, "%d/%d/%d\x00", info.Size(), info.ModTime().UnixNano(), header.ChangeTime.UnixNano())
	return true
}
