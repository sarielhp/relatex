package pipeline

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/sarielhp/relatex/internal/collectbundle"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/fspath"
)

// TEXINPUTS=..: makes the folder above the paper a search folder, and that may hold all papers of the author. It is
// not listed file by file (engine.CompatibilityTree calls it a hint). What counts there is the names directly in it,
// and all that lies in the folders there that the paper's own files name: \bibliography{shared/refs} names shared.
// Which command names a folder does not matter, nor whether it is one: a list of commands is never complete, and a
// folder named in passing costs a new collection only when something in it changes.

// lookedAtMost bounds the files listed in the folders that the paper names.
const lookedAtMost = 20000

var (
	// beforeSlash is what a slash ends, and begun a name in it that a macro or an argument completes: ch\i/text, ch#1/fig.
	beforeSlash = regexp.MustCompile(`[^\s/]*[\\#][^\s/]*/`)
	begun       = regexp.MustCompile(`(?:^|[^\pL\pN\\@._-])(\pL[\pL\pN._-]*)[\\#]`)
	number      = regexp.MustCompile(`^[0-9.]+$`)
)

// foldersAbove are the search folders that hold the paper and are not searched below ("//").
func (s *PaperState) foldersAbove(main string) []string {
	above := []string{}
	host := s.host(main)
	if host == nil {
		return above
	}
	for _, entry := range slices.Concat(host.SearchPath, host.BibPath, host.BstPath) {
		folder := filepath.Clean(strings.TrimPrefix(entry, "!!"))
		if filepath.IsAbs(folder) && !strings.Contains(filepath.ToSlash(entry), "//") && fspath.Within(folder, s.c.inputDirectory()) && !slices.Contains(above, folder) {
			above = append(above, folder)
		}
	}
	return above
}

// namesAbove are the names directly in the folders above the paper, false when there is no such folder or one cannot
// be read.
func (s *PaperState) namesAbove(main string, passed func(string) bool) ([]string, bool) {
	above := s.foldersAbove(main)
	names := []string{}
	for _, folder := range above {
		entries, err := os.ReadDir(folder)
		if err != nil {
			return nil, false
		}
		for _, entry := range entries {
			if name := filepath.Join(folder, entry.Name()); !passed(name) {
				names = append(names, name)
			}
		}
	}
	return names, len(above) > 0
}

// lookups are the folders above the paper that the files which LaTeX read name, with what is found there now.
func (s *PaperState) lookups(c *conversion, main string) *collectbundle.Lookups {
	folders := []string{}
	for _, above := range s.foldersAbove(main) {
		entries, _ := os.ReadDir(above)
		for _, entry := range entries {
			name := filepath.Join(above, entry.Name())
			if info, err := os.Stat(name); err == nil && info.IsDir() && !s.notLookedInto(name) {
				folders = append(folders, entry.Name())
			}
		}
	}
	texts, complete := c.textsRead()
	named := []string{}
	for _, text := range texts {
		named = append(named, namedFolders(text, folders)...)
	}
	slices.Sort(named)
	found := &collectbundle.Lookups{}
	for _, name := range named {
		if last := len(found.Paths) - 1; last < 0 || !strings.HasPrefix(name, found.Paths[last]) {
			found.Paths = append(found.Paths, name)
		}
	}
	if complete {
		found.Found = s.lookUp(main, found, s.takenAt)
	}
	return found
}

// textsRead are the files outside the TeX installation that the recorder names, those with text in them; complete says
// that each file of the paper among them could be read.
func (c *conversion) textsRead() (texts [][]byte, complete bool) {
	complete = true
	recorders, _ := filepath.Glob(filepath.Join(filepath.Dir(c.pdf), "*.fls"))
	working := filepath.Join(c.probe, "external", "working")
	seen := map[string]bool{}
	for _, recorder := range recorders {
		record, err := collectbundle.ParseFLS(recorder)
		if err != nil {
			fail("%v", err)
		}
		for _, name := range record.Inputs {
			read := c.readFrom(record.PWD, name)
			if seen[read] || collectbundle.IsSystemTeXPath(read) || strings.Contains(filepath.ToSlash(read), "/_relatex_probe/") {
				continue
			}
			seen[read] = true
			text, err := readRegular(read)
			if err != nil && fspath.Within(working, read) {
				complete = false
			}
			if err == nil && bytes.IndexByte(text[:min(len(text), 1024)], 0) < 0 {
				texts = append(texts, text)
			}
		}
	}
	return texts, complete
}

// readFrom is where a file that the recorder names is now. A record from the stage cache names the directory of the
// build that wrote it, which is gone.
func (c *conversion) readFrom(pwd, read string) string {
	if !filepath.IsAbs(read) {
		read = filepath.Join(pwd, read)
	}
	if probe, _, found := collectbundle.BuildRoots(pwd); found && fspath.Within(probe, read) {
		return filepath.Join(c.probe, strings.TrimPrefix(read, probe))
	}
	return read
}

// namedFolders are those of the folders that a text names, each with the folders written out after it.
func namedFolders(text []byte, folders []string) []string {
	named, small, begins := []string{}, bytes.ToLower(text), []string{}
	for _, name := range beforeSlash.FindAll(small, -1) {
		for _, match := range begun.FindAllSubmatch(name, -1) {
			begins = append(begins, string(match[1]))
		}
	}
	for _, folder := range folders {
		name := strings.ToLower(folder)
		if slices.ContainsFunc(begins, func(begin string) bool { return strings.HasPrefix(name, begin) }) {
			named = append(named, folder+"/")
		} else if bytes.Contains(small, []byte(name)) {
			for _, match := range naming(folder).FindAllSubmatch(text, -1) {
				named = append(named, folder+"/"+string(match[1]))
			}
		}
	}
	return named
}

// naming finds a folder's name before a slash, with the folders written out after it (v2/ of common/v2/\name), and as
// a whole argument or string: {common}, "common", =common. A number is a folder only in 26/talk: {2026} and 2026/11/12
// are years and dates.
func naming(folder string) *regexp.Regexp {
	path := `(?im)(?:^|[^\pL\pN_.-])` + regexp.QuoteMeta(folder) + `/((?:[\pL\pN_+@-][\pL\pN._+@-]*/)*)`
	if number.MatchString(folder) {
		return regexp.MustCompile(path + `\pL`)
	}
	return regexp.MustCompile(path + `|[{\["'=][ \t]*` + regexp.QuoteMeta(folder) + `\s*(?:[}\]"',%]|$)`)
}

// lookUp identifies what the named folders above the paper hold now, "" when that cannot be said: too many files, or
// one that changed after before (0 for any time), so that LaTeX may have seen another.
func (s *PaperState) lookUp(main string, names *collectbundle.Lookups, before int64) string {
	look := &looker{passed: s.notLookedInto, before: before, lines: []string{}}
	for _, above := range s.foldersAbove(main) {
		for _, name := range names.Paths {
			look.all(filepath.Join(above, filepath.FromSlash(name)))
		}
	}
	if look.lost {
		return ""
	}
	return digest([]any{strings.Join(look.lines, "\x00")})
}

// notLookedInto is whether a path is the paper's own, relatex's, or a file that comes and goes without a build
// noticing. The paper is listed by itself.
func (s *PaperState) notLookedInto(name string) bool {
	return comesAndGoes(name) || slices.ContainsFunc(s.ours(), func(place string) bool { return fspath.Within(place, name) })
}

// looker collects what is found; lost says that the answer proves nothing.
type looker struct {
	passed func(string) bool
	before int64
	lines  []string
	listed int
	lost   bool
}

// seen adds one file, by its times too, or the name of a folder.
func (l *looker) seen(name string) {
	info, err := os.Stat(name)
	if err != nil {
		return
	}
	stamp, _ := collectbundle.StampFile("", name)
	modified := info.ModTime().UnixNano()
	if modified%int64(time.Second) == 0 && l.before != 0 {
		modified += int64(2 * time.Second) // a clock of whole seconds, or of two
	}
	if l.before != 0 && max(modified, stamp.Changed) >= l.before {
		l.lost = true
	}
	if !info.IsDir() {
		name = fmt.Sprintf("%s\x00%d/%d/%d", name, stamp.Size, stamp.Modified, stamp.Changed)
	}
	l.lines = append(l.lines, name)
}

// all is every file below a folder.
func (l *looker) all(folder string) {
	if l.passed(folder) {
		return
	}
	entries, err := os.ReadDir(folder)
	if l.listed += len(entries); err != nil && !os.IsNotExist(err) && !errors.Is(err, syscall.ENOTDIR) || l.listed > lookedAtMost {
		l.lost = true
	}
	if l.lost {
		return
	}
	l.seen(folder)
	for _, entry := range entries {
		name := filepath.Join(folder, entry.Name())
		if l.passed(name) {
			continue
		}
		if info, err := os.Stat(name); err == nil && info.IsDir() {
			l.all(name)
		} else {
			l.seen(name)
		}
	}
}

// outsideOurs are the places outside the paper that hold what relatex wrote and not what TeX reads.
func (s *PaperState) outsideOurs() []string {
	o := s.c.options
	places := []string{s.c.inputDirectory(), s.c.product, o.Work, o.Records, command.CacheRoot(), os.Getenv("RELATEX_PROJECTS_DIR"),
		collectbundle.CacheRoot("", command.CacheRoot())}
	if o.Cache != "auto" && o.Cache != "off" {
		places = append(places, o.Cache)
	}
	roots := slices.DeleteFunc(s.c.recordedRoots(), func(state ownedState) bool {
		return s.c.inputDirectory() != "" && fspath.Within(s.c.inputDirectory(), state.Root)
	})
	if s.c.output != "" && !slices.ContainsFunc(roots, func(state ownedState) bool { return state.Root == s.c.output }) {
		roots = append(roots, ownedState{Root: s.c.output})
	}
	for _, state := range roots {
		places = append(places, state.places()...)
	}
	for _, place := range slices.Clone(places) {
		if place != "" {
			places = append(places, absolutePath(place), realOr(absolutePath(place)))
		}
	}
	return slices.DeleteFunc(places, func(place string) bool { return !filepath.IsAbs(place) })
}

// recordedRoots are the records of every directory that conversions of the paper wrote to.
func (c *conversion) recordedRoots() []ownedState {
	states := []ownedState{}
	if c.options.Records == "" {
		return states
	}
	records, _ := filepath.Glob(filepath.Join(c.options.Records, "*", ownedRecord))
	for _, record := range records {
		if state, _ := readOwnedState(filepath.Dir(record)); filepath.IsAbs(state.Root) {
			states = append(states, state)
		}
	}
	return states
}

// places are the paths of an output directory that are relatex's: the outputs, the directories that "work": "output"
// puts there, and the directory itself while it has nothing else, or is not there yet.
func (state ownedState) places() []string {
	places := state.Files.paths(state.Root)
	if product := filepath.Join(state.Root, "_product"); holdsPublication(product) {
		places = append(places, product, filepath.Join(state.Root, "_work"), filepath.Join(state.Root, "_cache"))
	}
	entries, err := os.ReadDir(state.Root)
	others := slices.ContainsFunc(entries, func(entry os.DirEntry) bool {
		return !slices.Contains(places, filepath.Join(state.Root, entry.Name()))
	})
	if err == nil && !others || os.IsNotExist(err) {
		places = append(places, state.Root)
	}
	return places
}

// readRegular is a file's content; a pipe is no file to wait for.
func readRegular(name string) ([]byte, error) {
	if info, err := os.Stat(name); err != nil || !info.Mode().IsRegular() {
		return nil, fs.ErrNotExist
	}
	return os.ReadFile(name)
}
