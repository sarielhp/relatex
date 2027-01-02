package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/engine"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/macroreport"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/papersource"
)

// demacroLong is the help of relatex demacro.
const demacroLong = "Writes a copy of a paper without the author's simple macros: each use gives way to what the macro stands for, and " +
	"the definitions of those macros and of the ones nothing uses are taken out. Comments, line ends and everything else stay " +
	"as written. A macro that cannot be replaced safely stays, and the report says why: one that " +
	"defines another macro or sets a font, one that depends on a switch (see --one-version), one defined in a class or style file.\n" +
	"The copy is built and its PDF compared with the one of the original. Where they differ, the macro that makes the difference " +
	"is found and left in. The paper itself is never changed. A .tex, .sty or .cls file that the paper does not read is left out of the copy.\n" +
	"With --one-version, a paper with several versions behind switches such as \\ifdraft or \\ifx\\journal\\undefined is written as the one " +
	"that is built now: LaTeX reports which branch it takes at each place, the others go, and then the macros those switches chose can be replaced too."

// mostDemacroTrials bounds the builds that look for the macros that change a page.
const mostDemacroTrials = 60

type demacroRequest struct {
	main, engine, output string
	asJSON, oneVersion   bool
}

// demacroSpec is relatex demacro.
func demacroSpec(root string) commandSpec {
	request := demacroRequest{engine: papersource.DefaultEngine()}
	options := []clihelp.Option{
		textFlag("--output <dir>", "The new directory to write (default: the paper's name with -plain)", &request.output),
		textFlag("--main <file>", "The main .tex file, a path inside the paper", &request.main),
		textFlag("--engine <path>", "The lualatex to run (default RELATEX_ENGINE, else ~/.texlive's, else lualatex on PATH)", &request.engine),
		switchFlag("--one-version", "Write only the version that is built: of \\ifdraft ... \\else ... \\fi only the branch it takes", func() { request.oneVersion = true }),
		switchFlag("--json", "Print the report as JSON", func() { request.asJSON = true }),
	}
	return commandSpec{name: "demacro", description: "Write a copy of a paper with the author's simple macros replaced by what they stand for",
		long: demacroLong, usage: Name + " demacro [TEX_FILE_OR_ZIP_OR_DIRECTORY] [options]", options: options,
		args: clihelp.MaximumNArgs(1), run: func(words []string) ojson.Object { return demacroCommand(root, words, request) }}
}

func demacroCommand(root string, words []string, request demacroRequest) ojson.Object {
	paper := "."
	if len(words) == 1 {
		paper = words[0]
	}
	options := &convertOptions{}
	if request.main != "" {
		options.main = new(request.main)
	}
	paper = texFileInput(paper, options)
	output := request.output
	if output == "" {
		output = strings.TrimSuffix(realpath(paper), ".zip") + "-plain"
	}
	output = newDirectory(output, paper)
	pinBuildDate()
	asked := askMacros(root, paper, strVal(options.main), request.engine, true, nil)
	defer asked.discard()
	c := newComparer(root, request.engine, realpath(paper), asked)
	asked.project.Read, asked.project.Namesakes = c.readByFirst()
	asked.project.Complete, asked.oldBibliography = true, c.first.OldBibliography
	asked.project.OneVersion = request.oneVersion
	one := macroreport.Proven{}
	var proven macroreport.Proven
	if request.oneVersion {
		source := asked
		c.again = func() (next askedMacros, ok bool) {
			defer func() {
				if message, failed := failureMessage(recover()); failed {
					demacroProgress("this version cannot be read again: %s", message)
				}
			}()
			next = askAgain(root, asked, realpath(paper), request.engine, c)
			if source.work != asked.work {
				source.discard()
			}
			source = next
			return next, true
		}
		defer func() { source.discard() }()
		one, proven = c.provenVersion(asked)
	} else {
		proven = c.provenCopy(asked)
	}
	writeCopy(asked, realpath(paper), output, c.base, proven.LeftOut)
	report := demacroText(output, one, proven)
	if request.asJSON {
		data, err := json.MarshalIndent(map[string]any{"output": output, "replaced": proven.Replaced, "removed": append([]string{}, proven.Removed...),
			"kept": proven.Kept, "keptUses": proven.Uses, "files": slices.Sorted(maps.Keys(c.base)),
			"switches": one.Replaced, "switchesKept": one.Kept, "builds": c.trials,
			"leftOut": append([]string{}, proven.LeftOut...)}, "", "  ")
		if err != nil {
			failRuntime("%v", err)
		}
		report = string(data) + "\n"
	}
	panic(&exitRequest{stdout: report})
}

// askAgain writes the paper in its one version and asks LaTeX about the macros of that.
func askAgain(root string, asked askedMacros, paper, engineName string, c *comparer) askedMacros {
	version := filepath.Join(asked.work, "one-version")
	if err := os.RemoveAll(version); err != nil {
		panic(systemCall(err))
	}
	writeCopy(asked, paper, version, c.base, nil)
	again := askMacros(root, version, asked.project.Main, engineName, true, asked.host)
	again.project.Read, again.project.Namesakes = asked.project.Read, asked.project.Namesakes
	again.project.Complete, again.project.OneVersion = true, true
	return again
}

// pinBuildDate gives all the builds one date, so that only the source can make their PDFs differ.
func pinBuildDate() {
	if os.Getenv("SOURCE_DATE_EPOCH") == "" {
		_ = os.Setenv("SOURCE_DATE_EPOCH", strconv.FormatInt(time.Now().Unix(), 10))
		_ = os.Setenv("FORCE_SOURCE_DATE", "1")
	}
}

// searchInCopy is a TEXINPUTS for builds of a copy: the paper's own folder becomes the folder of the build. Another folder inside the
// paper would be read in place of the copy's.
func searchInCopy(search, paper string) string {
	if info, err := os.Stat(paper); err != nil || !info.IsDir() {
		return search
	}
	root := realpath(paper)
	entries := filepath.SplitList(search)
	for i, entry := range entries {
		place := strings.TrimRight(strings.TrimLeft(entry, "!"), "/")
		if entry == "" || strings.HasPrefix(entry, "$") || strings.HasPrefix(entry, "/") && place == "" {
			continue
		}
		if !filepath.IsAbs(place) {
			place = filepath.Join(root, place)
		}
		switch place = resolvedSoFar(place); {
		case place == root && !strings.HasSuffix(entry, "//"):
			entries[i] = "."
		case fspath.Within(root, place):
			fail("TEXINPUTS names " + entry + ", a folder of the paper itself: LaTeX would read it in place of the copy's, so nothing could be proven")
		}
	}
	return strings.Join(entries, string(os.PathListSeparator))
}

// newDirectory is the directory to write, resolved; it must not exist, nor lie inside the paper.
func newDirectory(output, paper string) string {
	absolute, err := filepath.Abs(expandPath(output))
	if err != nil {
		panic(systemCall(err))
	}
	resolved := resolvedSoFar(absolute)
	if _, err = os.Lstat(resolved); !os.IsNotExist(err) {
		fail(resolved + " exists already: name a new directory with --output")
	}
	if info, missing := os.Stat(filepath.Dir(resolved)); missing != nil || !info.IsDir() {
		fail("there is no directory " + filepath.Dir(resolved) + " to write " + filepath.Base(resolved) + " in")
	}
	if fspath.Within(realpath(paper), resolved) {
		fail(resolved + " lies inside the paper, into which nothing is written: name a directory outside it with --output")
	}
	return resolved
}

// writeCopy writes the paper's files to the new directory, the changed ones in their new form, and not those left out.
func writeCopy(asked askedMacros, paper, output string, changed map[string]string, leftOut []string) {
	// Made here and by nobody else: nothing that exists is written into, and no link leads out of it.
	if err := os.Mkdir(output, 0o755); err != nil {
		panic(systemCall(err))
	}
	target, err := os.OpenRoot(output)
	if err != nil {
		panic(systemCall(err))
	}
	defer func() { _ = target.Close() }()
	source := filepath.Join(asked.archive, "files")
	err = filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		relative, failed := filepath.Rel(source, path)
		if err != nil || failed != nil || relative == "." {
			return cmp.Or(err, failed)
		}
		if entry.IsDir() {
			return target.Mkdir(relative, 0o755)
		}
		if slices.Contains(leftOut, filepath.ToSlash(relative)) || asked.oldProduct(relative) {
			return nil
		}
		mode := fs.FileMode(0o644)
		if info, missing := os.Stat(filepath.Join(paper, relative)); missing == nil {
			mode = info.Mode().Perm() | 0o200
		}
		text, ok := changed[filepath.ToSlash(relative)]
		data := []byte(text)
		if !ok {
			if data, err = os.ReadFile(path); err != nil {
				return err
			}
		}
		return writeNew(target, relative, data, mode)
	})
	if err != nil {
		panic(systemCall(err))
	}
	dropEmptied(target, leftOut)
}

// oldProduct reports a file of an earlier build: an old paper.aux names macros that are gone, and no build here had one.
func (asked askedMacros) oldProduct(relative string) bool {
	job := engine.JobName(asked.project.Main)
	beside, err := filepath.Rel(filepath.Dir(asked.project.Main), relative)
	return err == nil && (artifacts.IsAuthorBuildProduct(beside, job) || asked.oldBibliography && beside == job+".bbl")
}

// dropEmptied removes the folders of a copy that are empty because of the files left out.
func dropEmptied(target *os.Root, leftOut []string) {
	for _, name := range leftOut {
		folder := filepath.Dir(filepath.FromSlash(name))
		for folder != "." && target.Remove(folder) == nil {
			folder = filepath.Dir(folder)
		}
	}
}

// writeNew writes a file that must not exist yet.
func writeNew(target *os.Root, name string, data []byte, mode fs.FileMode) error {
	file, err := target.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	return cmp.Or(err, file.Close())
}

func demacroProgress(format string, values ...any) {
	fmt.Fprintf(os.Stderr, "demacro: "+format+"\n", values...)
}

func demacroText(output string, one, proven macroreport.Proven) string {
	var out strings.Builder
	sum := func(counts map[string]int) (places int) {
		for _, count := range counts {
			places += count
		}
		return places
	}
	fmt.Fprintf(&out, "%s: a copy whose PDF is the same as the original's\n\n", output)
	if len(one.Replaced) > 0 {
		fmt.Fprintf(&out, "Only this version is left: %s decided, in %s: %s\n", countText(len(one.Replaced), "test"), countText(sum(one.Replaced), "place"),
			strings.Join(slices.Sorted(maps.Keys(one.Replaced)), ", "))
	}
	fmt.Fprintf(&out, "Macros replaced: %d, in %s\n", len(proven.Replaced), countText(sum(proven.Replaced), "place"))
	fmt.Fprintf(&out, "Unused macros removed: %d\n", len(proven.Removed))
	if len(proven.Kept) > 0 {
		fmt.Fprintf(&out, "Macros that stay: %d, used in %s\n", len(proven.Kept), countText(sum(proven.Uses), "place"))
	}
	for _, name := range slices.Sorted(maps.Keys(proven.Kept)) {
		fmt.Fprintf(&out, "  \\%s: %s\n", name, proven.Kept[name])
	}
	if len(proven.LeftOut) > 0 {
		fmt.Fprintf(&out, "\nFiles left out, for the paper does not read them: %s\n", strings.Join(proven.LeftOut, ", "))
	}
	return out.String()
}
