package cli

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sarielhp/relatex/internal/alttext"
	"github.com/sarielhp/relatex/internal/drawings"
	"github.com/sarielhp/relatex/internal/engine"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/papersource"
	"github.com/sarielhp/relatex/internal/pipeline"
)

// drawingsModule is the LaTeX package that says what a drawing holds; only this command loads it.
const drawingsModule = "extensions/drawings"

// drawingsLimit bounds the run of LaTeX that asks for the drawings.
const drawingsLimit = 5 * time.Minute

// altDraftDrawings drafts the diagrams that LaTeX explains, without a describer or a network, and reports each figure's outcome.
func altDraftDrawings(root string, place altPlace, request altDraftRequest) ojson.Object {
	document := place.document()
	sidecar := place.sidecar()
	drafter := &alttext.Drafter{Root: root, Product: place.output, Today: today(), Limit: int(request.limit), Redraft: request.redraft,
		Drawings: place.drawer(document),
		Notify:   func(key, outcome string) { warn(messages, "figure "+key+": "+outcome) }}
	outcome, err := drafter.RunDrawings(document, sidecar)
	if err != nil {
		failRuntime("%v", err)
	}
	status := "success"
	for _, key := range outcome.TooLong {
		status = "diagnostic"
		warn(messages, "alt.too_long: figure "+key+": the draft is over the length limits; shorten it in review")
	}
	report := draftReport(sidecar, outcome, status)
	return append(report, ojson.Pair{"not_described", anyList(outcome.Undescribed)})
}

// drawer describes the figures of the conversion from what LaTeX says of them.
func (p altPlace) drawer(document map[string]any) alttext.Drawer {
	read := sync.OnceValue(p.readDrawings) // LaTeX runs only when a figure needs a description
	onLine := map[figdesc.Place]int{}
	for _, figure := range figdesc.Figures(p.root, document) {
		for _, place := range figure.Places {
			onLine[figdesc.Place{File: place.File, Line: place.Line}]++
		}
	}
	return func(figure *figdesc.Figure) (alttext.Description, error) {
		switch {
		case figure.Whole():
			return alttext.Description{}, errors.New("its figure holds several pictures, described as one")
		case !figure.Rendered():
			return alttext.Description{}, drawings.ErrNoDrawing
		case len(figure.Places) != 1:
			return alttext.Description{}, errors.New("the picture stands in several places")
		}
		place := figdesc.Place{File: figure.Places[0].File, Line: figure.Places[0].Line}
		if onLine[place] > 1 {
			return alttext.Description{}, errors.New("several pictures stand on that line of the source")
		}
		words, err := read().Describe(place.File, place.Line)
		return alttext.Description{Alt: words.Alt, Long: words.Long, Details: words.Details}, err
	}
}

// kept is what a finished conversion keeps of the paper.
type kept struct {
	files, main string
	converted   time.Time
	outside     map[string][]string // the files it read elsewhere, by their names without the folder
}

// keptSources are the files the conversion was made from, as it kept them, and its main file: the places in the document are theirs,
// and the author may have edited the paper since.
func (p altPlace) keptSources() kept {
	product := realpathOrSame(p.output)
	attempts := attemptsOf(product)
	if len(attempts) == 0 {
		if wrote := productWrittenTo(product); wrote != "" {
			attempts = attemptsOf(realpathOrSame(wrote))
		}
	}
	bundle := p.bundle()
	for _, attempt := range attempts {
		pipeline.ExpandAtRest(attempt)
		files, main := filepath.Join(attempt, "layers", "01-input", "input", "files"), recordText(filepath.Join(attempt, "run.json"), "main")
		record, err := os.Stat(filepath.Join(attempt, "run.json"))
		if err == nil && main != "" && p.madeFrom(product, main) && readSource(bundle, main) && sameSources(bundle, files) {
			return kept{files: files, main: main, converted: record.ModTime(), outside: outsideFiles(attempt, main)}
		}
	}
	failRuntime("The sources of the conversion in %s are no longer kept: convert the paper again, then describe its drawings", p.output)
	return kept{}
}

// madeFrom tells that the product says it was made from this main file: another conversion into the same folder may have had another one.
func (altPlace) madeFrom(product, main string) bool {
	said := recordText(filepath.Join(product, "provenance.json"), "main")
	return said == "" || said == main
}

// outsideFiles are the files a conversion read outside of its own folders, from the list LaTeX wrote.
func outsideFiles(attempt, main string) map[string][]string {
	found := map[string][]string{}
	lists, _ := filepath.Glob(filepath.Join(attempt, "layers", "02-engine", "source-probe-*", "control", "output", engine.JobName(main)+".fls"))
	for _, list := range lists {
		for _, name := range inputsOf(list) {
			found[filepath.Base(name)] = append(found[filepath.Base(name)], realpathOrSame(name))
		}
	}
	return found
}

// inputsOf are the files with a full path that LaTeX read, from the list it wrote.
func inputsOf(recorder string) []string {
	data, err := os.ReadFile(recorder)
	if err != nil {
		panic(systemCall(err))
	}
	var names []string
	for line := range strings.Lines(string(data)) {
		if name, input := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "INPUT "); input && filepath.IsAbs(name) {
			names = append(names, name)
		}
	}
	return names
}

// readSource tells that the conversion read a file of the paper.
func readSource(bundle map[string]any, name string) bool {
	sources, _ := bundle["source_map"].(map[string]any)
	files, _ := sources["source_files"].(map[string]any)
	_, read := files[name]
	return read
}

// changedSince says why what the run read outside of its own folder is not what the conversion read, "" when it is: a style file the
// author shares between papers may draw another arrow now, and so may one of the same name from another folder.
func (k kept) changedSince(recorder, own string) string {
	own = realpathOrSame(own)
	for _, name := range inputsOf(recorder) {
		found := realpathOrSame(name)
		if fspath.Within(own, found) {
			continue
		}
		if info, err := os.Stat(name); err == nil && info.Mode().IsRegular() && info.ModTime().After(k.converted) {
			return name + " is newer than the conversion"
		}
		if before := k.outside[filepath.Base(name)]; len(before) > 0 && !slices.Contains(before, found) {
			return "the conversion read " + before[0] + ", and now LaTeX finds " + name
		}
	}
	return ""
}

// readDrawings runs LaTeX on a copy of the kept sources with the module loaded and reads what it wrote.
func (p altPlace) readDrawings() *drawings.Book {
	sources := p.keptSources()
	work, err := os.MkdirTemp(workspaceRoot(filepath.Join(projectScratch(p.directory), "drawings-work")), "run-*")
	if err != nil {
		panic(systemCall(err))
	}
	defer func() { _ = os.RemoveAll(work) }()
	source, output := filepath.Join(work, "source"), filepath.Join(work, "output")
	if err = os.CopyFS(source, os.DirFS(sources.files)); err != nil {
		panic(systemCall(err))
	}
	if err = os.MkdirAll(output, 0o755); err != nil {
		panic(systemCall(err))
	}
	run, err := engine.PreambleRun{Engine: papersource.DefaultEngine(), Resources: p.root, Modules: []string{drawingsModule}, Source: source, Main: sources.main,
		Output: output, Host: engine.SearchHost(os.Getenv("TEXINPUTS"), realpath(p.directory)),
		Wrapper: "\\AddToHook{begindocument/before}{\\RequirePackage{relatex-drawings}}\n", Timeout: drawingsLimit}.RunWhole()
	if err != nil {
		panic(err)
	}
	if run.TimedOut {
		failRuntime("LaTeX ran out of time while it was asked for the drawings")
	}
	if why := sources.changedSince(filepath.Join(output, engine.JobName(sources.main)+".fls"), work); why != "" {
		failRuntime("%s: convert the paper again, then describe its drawings", why)
	}
	file, err := os.Open(filepath.Join(output, engine.JobName(sources.main)+".drawings.jsonl"))
	if os.IsNotExist(err) {
		return drawings.NewBook(nil)
	}
	if err != nil {
		panic(systemCall(err))
	}
	defer func() { _ = file.Close() }()
	records, err := drawings.Read(file)
	if err != nil {
		failRuntime("%v", err)
	}
	for index := range records {
		records[index].File = path.Join(path.Dir(filepath.ToSlash(sources.main)), filepath.ToSlash(records[index].File))
	}
	return drawings.NewBook(records)
}
