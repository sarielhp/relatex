package cli

import (
	"cmp"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/engine"
	"github.com/sarielhp/relatex/internal/macroreport"
	"github.com/sarielhp/relatex/internal/synctexout"
)

// comparer builds versions of a paper and compares their PDFs with the original's.
type comparer struct {
	builds   *engine.PlainBuilds
	paper    string             // the author's own files
	main     string             // the main file, relative to them
	captured string             // the copy of them that is built
	first    engine.PlainResult // the original, built from nothing
	settled  engine.PlainResult // and from the auxiliary files of that build, once it was needed
	trials   int
	complete bool                       // settled is a build of its own
	stops    map[string]bool            // what LaTeX says where it stops from nothing too
	base     map[string]string          // the changed files that every build has
	again    func() (askedMacros, bool) // asks LaTeX about the base; nil when one round is enough
	without  []string                   // the files that the copy last written leaves out
	unread   bool                       // one of them is needed, so all stay
	told     bool                       // and the work began again
}

// newComparer builds the original.
func newComparer(root, engineName, paper string, asked askedMacros) *comparer {
	builds, err := engine.NewPlainBuilds(engine.Options{Root: root, Archive: asked.archive, Engine: engineName, Jobs: 1, Host: asked.host}, asked.work)
	if err != nil {
		panic(err)
	}
	c := &comparer{builds: builds, paper: paper, main: asked.project.Main, captured: filepath.Join(asked.archive, "files")}
	if c.first, err = builds.First(); err != nil {
		panic(err)
	}
	if !c.first.Compiled {
		failRuntime("The paper does not compile, so nothing can be compared with it: %s", firstOf(c.first.Errors, "its log holds no error"))
	}
	c.settled = c.first
	demacroProgress("the paper is built (%d passes)", c.first.Passes)
	if c.first.Unsettled {
		demacroProgress("note: its numbers still change from pass to pass; the PDFs are compared after %d passes of each", c.first.Passes)
	}
	c.checkRead(c.first)
	return c
}

// askedVersions are the paper's switches with the branches this version takes: a build with notes in the branches tells which.
func (c *comparer) askedVersions(asked askedMacros) *macroreport.Versions {
	asked.project.KeepUnread = c.unread
	versions := macroreport.FindSwitches(asked.project, asked.truth)
	questions := versions.Ask()
	if questions == nil {
		return versions
	}
	answer, err := c.build(questions, false)
	if err != nil {
		panic(err)
	}
	if !answer.Compiled {
		demacroProgress("note: the switches stay, for LaTeX stops when it is asked which branches it takes: %s", firstOf(answer.Errors, "no error in its log"))
		return versions
	}
	log, err := os.ReadFile(answer.Log)
	if err != nil {
		panic(systemCall(err))
	}
	versions.Answer(string(log))
	return versions
}

// provenVersion writes the one version that is built, and then that without its macros: writing out \RegVer{...} shows definitions
// that the next round can write out.
func (c *comparer) provenVersion(asked askedMacros) (one, proven macroreport.Proven) {
	versions := c.askedVersions(asked)
	one = c.prove(versions.Write, nil, c.quick)
	c.base = one.Files
	if next, ok := c.again(); ok {
		if proven = c.rounds(next, nil, c.quick); c.provenAfresh() {
			return one, proven
		}
		if c.startAgain() {
			return c.provenVersion(asked)
		}
	}
	c.base, c.without = one.Files, one.LeftOut
	if !c.provenAfresh() { // a branch was chosen by what an earlier run had left
		if c.startAgain() {
			return c.provenVersion(asked)
		}
		c.base = nil
		one = c.prove(versions.Write, one.Kept, c.afresh)
		c.base = one.Files
	}
	next, ok := c.again()
	if !ok {
		demacroProgress("the macros stay as they are")
		return one, macroreport.Proven{Rewritten: macroreport.Rewritten{LeftOut: one.LeftOut}}
	}
	return one, c.rounds(next, stayOf(proven), c.afresh)
}

// provenCopy rewrites the paper and proves the result by building it: each trial from the auxiliary files of the
// original, and what comes out of them once more from nothing, as whoever gets the copy will.
func (c *comparer) provenCopy(asked askedMacros) macroreport.Proven {
	proven := c.rounds(asked, nil, c.quick)
	if c.provenAfresh() {
		return proven
	}
	if c.startAgain() {
		return c.provenCopy(asked)
	}
	c.base = nil
	return c.rounds(asked, stayOf(proven), c.afresh)
}

// provenAfresh builds the version that is reached from nothing.
func (c *comparer) provenAfresh() bool {
	if len(c.base) == 0 && len(c.without) == 0 {
		return true
	}
	difference, err := c.afresh(nil)
	if err != nil {
		panic(err)
	}
	if difference == "" {
		return true
	}
	demacroProgress("built from nothing, it differs: %s", difference)
	if len(c.without) == 0 {
		return false
	}
	c.without = nil
	if difference, err = c.afresh(nil); err != nil {
		panic(err)
	}
	c.unread = difference == ""
	return false
}

// startAgain reports that the paper needs a file which LaTeX did not list, and prepares to write it with all its files.
func (c *comparer) startAgain() bool {
	if !c.unread || c.told {
		return false
	}
	c.told, c.base = true, nil
	demacroProgress("the paper needs a file that LaTeX did not list as read: all its files stay")
	return true
}

// stayOf is what one search found out, for the next.
func stayOf(proven macroreport.Proven) map[string]string {
	stay := maps.Clone(proven.Kept)
	if proven.Careful {
		if stay == nil {
			stay = map[string]string{}
		}
		stay[macroreport.Careful] = macroreport.PDFChanges
	}
	return stay
}

// mostRounds bounds how often a version is written and read again, where only one is left.
const mostRounds = 4

func (c *comparer) rounds(asked askedMacros, stay map[string]string, try macroreport.Trial) macroreport.Proven {
	all := macroreport.Proven{Rewritten: macroreport.Rewritten{Replaced: map[string]int{}}}
	asked.project.Seen = c.askedDefinitions(asked)
	first := map[string]string{} // why macros stayed in the first round, the only one in which LaTeX was asked for definitions
	for round := 1; ; round++ {
		asked.project.KeepUnread = c.unread
		proven := c.prove(func(keep map[string]string) macroreport.Rewritten {
			return macroreport.Clean(asked.project, asked.truth, keep)
		}, stay, try)
		c.base = c.onBase(proven.Files)
		for name, places := range proven.Replaced {
			all.Replaced[name] += places
		}
		all.Removed = append(all.Removed, proven.Removed...)
		if round == 1 {
			first = proven.Kept
		}
		for name, why := range proven.Kept {
			if strings.Contains(why, macroreport.DefinitionsDiffer) && first[name] != "" {
				proven.Kept[name] = first[name]
			}
		}
		all.Kept, all.Uses, all.Careful, all.LeftOut = proven.Kept, proven.Uses, proven.Careful, proven.LeftOut
		if c.again == nil || len(proven.Files) == 0 || len(proven.Kept) == 0 || round == mostRounds {
			break
		}
		next, ok := c.again()
		if !ok {
			break
		}
		asked = next
		stay = stayOf(proven)
		maps.DeleteFunc(stay, func(_, why string) bool { return !strings.Contains(why, macroreport.PDFChanges) })
	}
	slices.Sort(all.Removed)
	all.Removed = slices.Compact(all.Removed)
	return all
}

// askedDefinitions asks LaTeX which definition each use of a macro with several of them has; nil when the paper has no such macro.
func (c *comparer) askedDefinitions(asked askedMacros) *macroreport.Seen {
	seen, notes := macroreport.AskDefinitions(asked.project, asked.truth)
	if seen == nil {
		return nil
	}
	answer, err := c.build(notes, false)
	if err != nil {
		panic(err)
	}
	if !answer.Compiled {
		demacroProgress("note: macros with several definitions stay, for LaTeX stops when it is asked which one it uses: %s", firstOf(answer.Errors, "no error in its log"))
		return nil
	}
	log, err := os.ReadFile(answer.Log)
	if err != nil {
		panic(systemCall(err))
	}
	seen.Answer(string(log), asked.project.Main)
	return seen
}

// readByFirst are the paper's files that LaTeX read in the whole document, and the base names of the others; the run that asks about the macros
// ends before the text.
func (c *comparer) readByFirst() (files []string, elsewhere map[string]bool) {
	elsewhere = map[string]bool{}
	for _, name := range c.first.Read {
		inside, err := filepath.Rel(c.first.Source, name)
		switch {
		case err != nil || !filepath.IsLocal(inside):
			elsewhere[filepath.Base(name)] = true
		case !strings.HasPrefix(inside, "_relatex"):
			files = append(files, filepath.ToSlash(inside))
		}
	}
	slices.Sort(files)
	return slices.Compact(files), elsewhere
}

func (c *comparer) prove(write func(keep map[string]string) macroreport.Rewritten, stay map[string]string, try macroreport.Trial) macroreport.Proven {
	rewrite := func(keep map[string]string) macroreport.Rewritten {
		all := map[string]string{}
		maps.Copy(all, stay)
		maps.Copy(all, keep)
		result := write(all)
		c.without = result.LeftOut
		return result
	}
	proven, ok, err := macroreport.Prove(rewrite, try, mostDemacroTrials, func(what string) { demacroProgress("%s", what) })
	if err != nil {
		panic(err)
	}
	if !ok {
		failRuntime("Two builds of the paper as it is give different PDFs, so no copy can be proven right")
	}
	return proven
}

// quick compares a version built from the original's auxiliary files.
func (c *comparer) quick(files map[string]string) (string, error) {
	version, err := c.build(files, false)
	if err != nil {
		return "", err
	}
	if !version.Compiled && !c.stops[pagesDiffer(c.settled, version)] {
		return c.restart(files)
	}
	difference := pagesDiffer(c.settled, version)
	if difference == "" || !version.Compiled || c.complete {
		return difference, nil
	}
	// A paper can need one pass more than its auxiliary files show: the versions, which start from them, had it.
	again, err := c.builds.Version("settled", nil, false)
	if err != nil {
		return "", err
	}
	if !again.Compiled {
		failRuntime("The paper does not compile a second time: %s", firstOf(again.Errors, "its log holds no error"))
	}
	c.settled, c.complete = again, true
	return pagesDiffer(c.settled, version), nil
}

// restart builds a version from nothing that stopped: the original's auxiliary files may name a macro whose definition is gone. Where it
// compiles, the later versions start from its files.
func (c *comparer) restart(files map[string]string) (string, error) {
	c.builds.Discard("version-" + strconv.Itoa(c.trials))
	c.trials++
	name := "restart-" + strconv.Itoa(c.trials)
	version, err := c.builds.Version(name, c.onBase(files), true)
	if err != nil {
		return "", err
	}
	if !version.Compiled {
		c.builds.Discard(name)
		why := pagesDiffer(c.first, version)
		if c.stops == nil {
			c.stops = map[string]bool{}
		}
		c.stops[why] = true
		return why, nil
	}
	c.checkRead(version)
	c.builds.StartFrom(name)
	return pagesDiffer(c.first, version), nil
}

// afresh compares a version built from nothing.
func (c *comparer) afresh(files map[string]string) (string, error) {
	version, err := c.build(files, true, c.without...)
	if err != nil {
		return "", err
	}
	for _, message := range version.Settling {
		if !slices.Contains(c.first.Settling, message) {
			return "its first pass has an error that the original has not: " + message, nil
		}
	}
	if version.Unsettled && !c.first.Unsettled {
		return "its numbers still change after the last pass, and the original's do not", nil
	}
	return pagesDiffer(c.first, version), nil
}

func (c *comparer) build(files map[string]string, afresh bool, without ...string) (engine.PlainResult, error) {
	files = c.onBase(files)
	if c.trials++; c.trials > 1 && os.Getenv("RELATEX_KEEP_VERSIONS") == "" {
		c.builds.Discard("version-" + strconv.Itoa(c.trials-1))
	}
	version, err := c.builds.Version("version-"+strconv.Itoa(c.trials), files, afresh, without...)
	if err == nil && version.Compiled {
		c.checkRead(version)
	}
	return version, err
}

// onBase are the changed files of a version with those of the base it is written on.
func (c *comparer) onBase(files map[string]string) map[string]string {
	all := maps.Clone(c.base)
	if all == nil {
		all = map[string]string{}
	}
	maps.Copy(all, files)
	return all
}

// checkRead stops when LaTeX read one of the author's own files and not the copy's: a search path can lead there.
func (c *comparer) checkRead(version engine.PlainResult) {
	if !slices.Contains(version.Read, filepath.Join(version.Source, filepath.FromSlash(c.main))) {
		failRuntime("LaTeX did not read %s of the copy but another one: is the paper's folder in TEXINPUTS?", c.main)
	}
	for _, name := range version.Read {
		inside, err := filepath.Rel(c.paper, name)
		if err != nil || !filepath.IsLocal(inside) {
			continue
		}
		if _, err = os.Stat(filepath.Join(c.captured, inside)); err == nil {
			failRuntime("LaTeX read %s from the paper's own folder and not from the copy: take the folder out of TEXINPUTS", inside)
		}
	}
}

func firstOf(words []string, none string) string {
	if len(words) == 0 {
		return none
	}
	return words[0]
}

// pagesDiffer says how a version's PDF differs from the original's; "" when they are the same but for their /ID.
func pagesDiffer(original, version engine.PlainResult) string {
	if !version.Compiled {
		message := firstOf(version.Errors, "no error in its log")
		if len(version.Errors) > 1 && strings.HasPrefix(version.Errors[1], "l.") {
			message += " " + version.Errors[1]
		}
		return "LaTeX stops: " + message
	}
	before, err := os.ReadFile(original.PDF)
	if err != nil {
		panic(systemCall(err))
	}
	after, err := os.ReadFile(version.PDF)
	if err != nil {
		panic(systemCall(err))
	}
	if synctexout.Same(before, after) {
		return ""
	}
	return cmp.Or(synctexout.Difference(original.PDF, version.PDF), "its PDF differs")
}
