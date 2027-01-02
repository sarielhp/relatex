package cli

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/alttext"
	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/meaningfile"
	"github.com/sarielhp/relatex/internal/ojson"
)

// altLong is the alt command's help (decision 086).
const altLong = "Figure descriptions in DIRECTORY/" + figdesc.FileName + ", read by the next conversion:\n" +
	"  relatex alt draft [DIRECTORY]     draft the missing ones with the configured command (alt_text.command); --drawings without a model\n" +
	"  relatex alt rank [DIRECTORY]      prioritize figures to fix, optionally using a vision model\n" +
	"  relatex alt review [DIRECTORY]    write " + alttext.ReviewName + " in the output directory: each figure with its description, each drafted math meaning\n" +
	"  relatex alt accept NAME...|--all [DIRECTORY]  mark drafts reviewed: their text becomes yours and is never replaced\n" +
	"  relatex alt import FILE [DIRECTORY]  apply the review page's saved decisions: accepted drafts reviewed, edits yours\n" +
	"  relatex alt set NAME [DIRECTORY] --alt|--long|--details TEXT  write a figure's alternative, short description or details\n" +
	"  relatex alt describe FIGURE       describe one figure via the configured vision endpoint (prompt on stdin)\n" +
	"  relatex alt geometry --pdf FILE [--page N] [--json]  what a figure page draws (groups, paths, marks, labels)"

// altSpec is relatex alt: drafting, reviewing and accepting figure descriptions.
func altSpec(root string) commandSpec {
	return commandSpec{name: "alt", description: "Draft, review and accept the descriptions of figures", long: altLong,
		usage:       Name + " alt draft|rank|review|accept|import|set|describe|geometry ...",
		subcommands: []commandSpec{altDraftSpec(root), altRankSpec(root), altReviewSpec(root), altAcceptSpec(root), altImportSpec(root), altSetSpec(), altDescribeSpec(), altGeometrySpec(root)}}
}

// paperArg resolves a positional paper argument, as convert and doctor take it: a .tex file is its
// directory with that file as the main file; a directory (or a path that is not a file yet) passes
// as is. Any other regular file is refused with the paper forms named, never an internal path.
func paperArg(path string) (directory, main string) {
	info, err := os.Stat(expandPath(path))
	if err != nil || !info.Mode().IsRegular() {
		return path, ""
	}
	if !strings.EqualFold(filepath.Ext(path), ".tex") {
		fail(path + " is a file: expected a paper directory or a .tex file")
	}
	return filepath.Dir(path), filepath.Base(path)
}

// isTexFile is whether path is an existing regular .tex file.
func isTexFile(path string) bool {
	info, err := os.Stat(expandPath(path))
	return err == nil && info.Mode().IsRegular() && strings.EqualFold(filepath.Ext(path), ".tex")
}

// altPlace is a paper directory and its output directory, from the arguments and the settings.
type altPlace struct {
	root              string
	directory, output string
	main              string // the main file, when the argument was a .tex file
	settings          ojson.Object
}

func newAltPlace(root string, rest []string, output string) altPlace {
	if len(rest) > 1 {
		fail("at most one paper directory is expected, not " + strings.Join(rest, " "))
	}
	place := altPlace{root: root, directory: ".", output: output}
	if len(rest) == 1 {
		place.directory, place.main = paperArg(rest[0])
	}
	place.settings, _ = loadConfig(place.directory)
	if place.output == "" {
		place.output = lastProductIfDirectory(place.directory, place.settings)
	}
	place.directory, place.output = expandPath(place.directory), expandPath(place.output)
	return place
}

func (p altPlace) sidecar() *figdesc.Sidecar {
	sidecar, err := figdesc.Read(filepath.Join(p.directory, figdesc.FileName))
	if err != nil {
		failRuntime("%v", err)
	}
	return sidecar
}

// lastProductIfDirectory is lastProduct when directory is an existing paper directory; a missing
// path has no conversion to report, so its own path stands as the output.
func lastProductIfDirectory(directory string, settings ojson.Object) string {
	info, err := os.Stat(expandPath(directory))
	if err != nil || !info.IsDir() {
		return directory
	}
	return lastProduct(directory, settings)
}

// document is the last conversion's document, from the output directory's bundle; a conversion of another paper is refused.
func (p altPlace) document() map[string]any {
	bundle := p.bundle()
	if whose, other := p.productOwner(bundle); whose == ownerOther {
		failRuntime("%s is a conversion of %s, not of %s", p.output, other, p.directory)
	}
	return requireMap(bundle["document"])
}

func (p altPlace) bundle() map[string]any {
	path := filepath.Join(p.output, "document.json.gz")
	if _, err := os.Stat(path); err != nil {
		failRuntime("No conversion in %s: convert the paper first (relatex), then run relatex alt", p.output)
	}
	return readBundle(p.root, path)
}

// altDraftRequest is what an alt draft command line asked for.
type altDraftRequest struct {
	output                         string
	allowUpload, redraft, drawings bool
	limit                          int64
}

func altSubSpec(name, description, long, usage string, options []clihelp.Option,
	args clihelp.ArgsValidator, run func([]string) ojson.Object,
) commandSpec {
	return commandSpec{
		name: name, description: description, long: long, usage: Name + " alt " + usage,
		options: options, args: args, human: altHuman(name), run: run,
	}
}

func altDraftSpec(root string) commandSpec {
	var request altDraftRequest
	options := []clihelp.Option{
		textFlag("-o, --output <dir>", "The conversion's product directory (default: the project cache's)", &request.output),
		switchFlag("--allow-upload", "Record your approval to send this paper's figures (with their text, geometry and labels) "+
			"to the command's service, then draft", func() { request.allowUpload = true }),
		integerFlag("--limit <n>", "Send at most N figures in this run; the rest wait for the next", func(value int64) { request.limit = value }),
		switchFlag("--redraft", "Draft again figures whose draft is current (never an entry you wrote or accepted)",
			func() { request.redraft = true }),
		switchFlag("--drawings", "Draft the diagrams that LaTeX explains (tikz-cd, xy-pic, TikZ graphs); nothing is sent and no model is asked",
			func() { request.drawings = true }),
	}
	return altSubSpec("draft",
		"Draft a description for each figure of the last conversion that has none",
		"Drafts a description for each figure of the last conversion that has none, with alt_text.command; --drawings describes diagrams without a model",
		"draft [DIRECTORY] [options]", options, clihelp.MaximumNArgs(1),
		func(rest []string) ojson.Object { return altDraft(root, rest, request) })
}

func altDraft(root string, rest []string, request altDraftRequest) ojson.Object {
	place := newAltPlace(root, rest, request.output)
	if request.drawings {
		return altDraftDrawings(root, place, request)
	}
	allowUpload, limit, redraft := request.allowUpload, int(request.limit), request.redraft
	settings := altTextSettings(place.settings)
	settings.command = defaultDescribeCommand(settings)
	if len(settings.command) == 0 {
		failRuntime("%s", missingDescriberMessage())
	}
	settings.checkKeyFile()
	read := place.document
	if settings.uploads {
		read = place.documentToSend
	}
	document := read()
	sidecar := place.sidecar()
	approve(sidecar, settings, allowUpload)
	drafter := &alttext.Drafter{Root: root, Product: place.output, Command: settings.command, Model: settings.model, Timeout: settings.timeout, Today: today(),
		Env:   settings.environment(),
		Limit: limit, Redraft: redraft,
		Notify: func(key, outcome string) { warn(messages, "figure "+key+": "+outcome) }}
	if settings.drawingsFirst {
		drafter.Drawings = place.drawer(document)
	}
	outcome, err := drafter.Run(document, sidecar)
	if err != nil {
		failRuntime("%v", err)
	}
	status := "success"
	if len(outcome.Failed) > 0 || len(outcome.TooLong) > 0 {
		status = "diagnostic"
	}
	for _, key := range outcome.TooLong {
		warn(messages, "alt.too_long: figure "+key+": the draft is over the length limits after asking again; shorten it in review")
	}
	return draftReport(sidecar, outcome, status)
}

// draftReport is the report of an alt draft run.
func draftReport(sidecar *figdesc.Sidecar, outcome alttext.Outcome, status string) ojson.Object {
	return ojson.Object{{"status", status}, {"sidecar", sidecar.Path}, {"drafted", names(outcome.Drafted)},
		{"reused", names(outcome.Reused)}, {"cached", names(outcome.Cached)}, {"kept", names(outcome.Kept)},
		{"stale", names(outcome.Stale)}, {"waiting", names(outcome.Waiting)}, {"failed", anyList(outcome.Failed)}, {"too_long", names(outcome.TooLong)},
		{"next", "relatex alt review, then relatex alt accept NAME (or --all), then convert again"}}
}

// Approval purposes: figure uploads and math uploads need separate recorded consent.
const (
	approvalFigures     = "figures"
	approvalMath        = "math"
	mathApprovalCommand = "math draft"
)

// approve stops a command that sends figures off the machine until the author has approved it
// for this paper; --allow-upload records that approval in the sidecar.
func approve(sidecar *figdesc.Sidecar, settings altSettings, allowUpload bool) {
	if !settings.uploads {
		return
	}
	requireUploadApproval(sidecar, allowUpload, approvalFigures,
		"The drafting command sends figures off this machine (alt_text.uploads is true), each with its caption, the text "+
			"around its references and, for a vector figure, its geometry and label text. Approve it once for this "+
			"paper with relatex alt draft --allow-upload (recorded in "+figdesc.FileName+"), or set alt_text.uploads to false for a local command",
		func() string { return filepath.Base(settings.command[0]) }, true)
}

// approvalRecorded reports whether the approval table of purpose authorizes uploads.
func approvalRecorded(sidecar *figdesc.Sidecar, purpose string) bool {
	if purpose == approvalMath {
		return sidecar.MathApproval.Upload
	}
	return sidecar.Approval.Upload
}

// requireUploadApproval refuses an upload until the author approved it for this paper and
// purpose; when allowUpload is set and record is true it records that approval in sidecar.
func requireUploadApproval(sidecar *figdesc.Sidecar, allowUpload bool, purpose, refusal string, command func() string, record bool) {
	if approvalRecorded(sidecar, purpose) {
		return
	}
	if !allowUpload {
		failRuntime("%s", refusal)
	}
	if !record {
		return
	}
	approval := figdesc.Approval{Upload: true, Approved: today(), Command: command()}
	var err error
	if purpose == approvalMath {
		err = sidecar.RecordMathApproval(approval)
	} else {
		err = sidecar.RecordApproval(approval)
	}
	if err != nil {
		failRuntime("%v", err)
	}
	if err := sidecar.Write(); err != nil {
		panic(systemCall(err))
	}
}

// approveMathUpload stops math drafting, which always sends formulas to the endpoint, until the
// author approved it for this paper; --allow-upload records that approval when record is true.
func approveMathUpload(sidecar *figdesc.Sidecar, allowUpload, record bool) {
	requireUploadApproval(sidecar, allowUpload, approvalMath,
		"The math drafting command sends each formula's TeX or MathML and the paragraph around it off this machine. "+
			"Approve it once for this paper with relatex math draft --allow-upload (recorded in "+figdesc.FileName+")",
		func() string { return mathApprovalCommand }, record)
}

func altReviewSpec(root string) commandSpec {
	output, confirmation, model := "", "", ""
	var priorities bool
	options := []clihelp.Option{
		textFlag("-o, --output <dir>", "The conversion's product directory (default: the project cache's)", &output),
		switchFlag("--priorities", "Link local findings and cached AI reviews to the matching forms without uploading anything", func() { priorities = true }),
		textFlag("--model <name>", "Choose whose cached assessments to show with --priorities", &model),
		textFlag("--confirm-view <token>", "Confirm one stale description after checking its exact picture and text on the review page", &confirmation),
	}
	return commandSpec{name: "review", description: "Write the page of every figure with its description, for review",
		long:  "Writes " + alttext.ReviewName + " in the output directory (the current directory unless the output setting says otherwise): each figure with its caption, the text citing it and its description",
		usage: Name + " alt review [DIRECTORY] [--output DIR] [--priorities [--model NAME] | --confirm-view TOKEN]", options: options, args: clihelp.MaximumNArgs(1),
		human: altHuman("review"), run: func(rest []string) ojson.Object {
			if priorities && confirmation != "" {
				fail("choose either --priorities or --confirm-view")
			}
			if !priorities && model != "" {
				fail("--model needs --priorities")
			}
			return altReview(root, rest, output, confirmation, priorities, model)
		}}
}

func altReview(root string, rest []string, output, confirmation string, priorities bool, model string) ojson.Object {
	place := newAltPlace(root, rest, output)
	document := place.document()
	sidecar := place.sidecar()
	occurrences := sidecar.NameWholes(figdesc.Occurrences(root, document))
	figures := figdesc.GroupFigures(occurrences)
	if confirmation != "" {
		key, err := sidecar.ConfirmView(figures, place.output, confirmation, today())
		if err != nil {
			failRuntime("%v", err)
		}
		if err := sidecar.Write(); err != nil {
			panic(systemCall(err))
		}
		return ojson.Object{{"status", "success"}, {"sidecar", sidecar.Path}, {"confirmed", key},
			{"next", "convert again to use the confirmed description"}}
	}
	var ranking *alttext.Ranking
	if priorities {
		review := rankReviewer(altTextSettings(place.settings), rankRequest{model: model})
		review.Product, review.Cache = place.output, filepath.Join(projectScratch(place.directory), "alt-rank")
		result := review.Rank(occurrences, sidecar)
		ranking = &result
	}
	page, meanings := writeReviewPage(place, document, figures, sidecar, ranking)
	counts := map[string][]any{}
	for _, state := range alttext.States(figures, sidecar) {
		counts[state.Class] = append(counts[state.Class], state.Key)
	}
	report := ojson.Object{{"status", "success"}, {"page", page}, {"sidecar", sidecar.Path}, {"figures", int64(len(figures))},
		{"drafts", nonNil(counts["draft"])}, {"missing", nonNil(counts["missing"])}, {"stale", nonNil(counts["stale"])},
		{"done", nonNil(counts["done"])}}
	if len(meanings) > 0 {
		report = report.Set("math_meanings", meaningCounts(meanings))
	}
	if ranking != nil {
		report = report.Set("priorities", ojson.Object{{"ranked", ranking.Ranked}, {"cached", ranking.Cached}, {"model", ranking.Model}})
	}
	return report
}

// writeReviewPage writes the review page of a conversion's figures and math meanings, and returns its
// path and the meanings it shows. The page is what the command was asked for: it goes to the output
// directory, not the product.
func writeReviewPage(place altPlace, document map[string]any, figures []*figdesc.Figure, sidecar *figdesc.Sidecar,
	ranking *alttext.Ranking,
) (string, []meaningfile.ReviewPart) {
	directory := expandPath(requireString(place.settings.Get("output")))
	if err := os.MkdirAll(directory, 0o755); err != nil {
		panic(systemCall(err))
	}
	page := filepath.Join(directory, alttext.ReviewName)
	meanings := place.reviewMeanings(document)
	content, unavailable := alttext.ReviewWithPriorities(figures, sidecar, place.output, directory, ranking, meanings...)
	for _, key := range unavailable {
		warn(messages, "Figure "+key+" has a missing or changed display file. Convert again before reviewing it.")
	}
	if err := alttext.WritePage(page, content); err != nil {
		failRuntime("%v", err)
	}
	return page, meanings
}

// meaningCounts counts the page's formula parts by review state.
func meaningCounts(items []meaningfile.ReviewPart) ojson.Object {
	counts := map[string]int64{}
	for _, item := range items {
		counts[item.State]++
	}
	return ojson.Object{{"drafts", counts[meaningfile.ReviewDraft]}, {"stale", counts[meaningfile.ReviewStale]}, {"done", counts[meaningfile.ReviewDone]}}
}

// splitDirectory takes the paper directory out of the positional arguments, as alt draft and alt review
// read it: with --all the one positional is the directory; with names a last argument that is an
// existing directory or a .tex file is (after at least one name). --paper keeps working.
func splitDirectory(rest []string, directory string, all bool) ([]string, string) {
	if all && len(rest) == 1 {
		return nil, rest[0]
	}
	if !all && len(rest) > 1 && (isDirectory(rest[len(rest)-1]) || isTexFile(rest[len(rest)-1])) {
		return rest[:len(rest)-1], rest[len(rest)-1]
	}
	return rest, directory
}

func isDirectory(path string) bool {
	info, err := os.Stat(expandPath(path))
	return err == nil && info.IsDir()
}

func altAcceptSpec(root string) commandSpec {
	directory, output, all := ".", "", false
	options := []clihelp.Option{
		textFlag("--paper <directory>", "The paper directory holding "+figdesc.FileName+" (default .)", &directory),
		textFlag("-o, --output <dir>", "The product directory used for review", &output),
		switchFlag("--all", "Accept visible current drafts and report skipped ones", func() { all = true }),
	}
	return altSubSpec("accept",
		"Mark model drafts reviewed: their text becomes yours",
		"Marks model drafts reviewed (provenance = \"reviewed\"): their text becomes yours",
		"accept NAME... | --all [DIRECTORY] [--paper DIRECTORY] [--output DIR]", options, clihelp.MinimumNArgs(0),
		func(rest []string) ojson.Object { return altAccept(root, rest, directory, output, all) })
}

func altAccept(root string, rest []string, directory, output string, all bool) ojson.Object {
	rest, directory = splitDirectory(rest, directory, all)
	if all == (len(rest) > 0) {
		fail("name the figures to accept, or give --all and no names")
	}
	directory, _ = paperArg(directory)
	place := altPlace{directory: expandPath(directory)}
	sidecar := place.sidecar()
	if all {
		rest = sidecar.Keys()
	}
	product := altReviewProduct{root: root, directory: directory, output: output}
	accepted, unchanged := []any{}, []any{}
	refused := ojson.Object{}
	for _, key := range rest {
		if entry := sidecar.Entries[key]; entry != nil && entry.Provenance == figdesc.Model {
			if reason := product.acceptRefusal(key, entry, all); reason != "" {
				if !all {
					failRuntime("figure %s: %s", key, reason)
				}
				refused = append(refused, ojson.Pair{key, reason})
				continue
			}
		}
		done, err := sidecar.Accept(key, today())
		if err != nil {
			failRuntime("%v", err)
		}
		if done {
			accepted = append(accepted, key)
		} else {
			unchanged = append(unchanged, key)
		}
	}
	if len(accepted) > 0 {
		if err := sidecar.Write(); err != nil {
			panic(systemCall(err))
		}
	}
	result := ojson.Object{{"status", "success"}, {"sidecar", sidecar.Path}, {"accepted", accepted}, {"unchanged", unchanged}}
	if len(refused) > 0 {
		result = append(result, ojson.Pair{"refused", refused})
	}
	return result
}

// altImport is relatex alt import: the decisions saved from the review page (decision 112) applied to
// the sidecar. Only the figures the author ticked are in the file; a decision about a text that
// changed since the page was written is refused.
func altImportSpec(root string) commandSpec {
	directory, output := ".", ""
	strict := false
	options := []clihelp.Option{
		switchFlag("--strict", "If any decision is refused, leave all entries unchanged and exit with status 1", func() { strict = true }),
		textFlag("--paper <directory>", "The paper directory holding "+figdesc.FileName+" (default .)", &directory),
		textFlag("-o, --output <dir>", "The product directory used for review", &output),
	}
	return commandSpec{name: "import", description: "Take the decisions saved from the review page into the sidecar",
		long: "Takes the decisions saved from " + alttext.ReviewName + " (" + alttext.ReviewFile + ") into " + figdesc.FileName + ":\n" +
			"a draft accepted as shown becomes reviewed, a text you edited or wrote becomes yours; nothing else changes.\n" +
			"Decisions on math meanings go to " + authordir.MathMeanings,
		usage: Name + " alt import FILE [DIRECTORY] [--paper DIRECTORY] [--output DIR] [--strict]", options: options, args: clihelp.RangeArgs(1, 2),
		human: altHuman("import"), run: func(rest []string) ojson.Object { return altImport(root, rest, directory, output, strict) }}
}

func altImport(root string, rest []string, directory, output string, strict bool) ojson.Object {
	if len(rest) == 2 {
		directory = rest[1]
	}
	directory, _ = paperArg(directory)
	decisions, err := figdesc.ReadReview(expandPath(rest[0]))
	if err != nil {
		failRuntime("%v", err)
	}
	mathDecisions, err := meaningfile.ReadDecisions(expandPath(rest[0]))
	if err != nil {
		failRuntime("%v", err)
	}
	sidecar := altPlace{directory: expandPath(directory)}.sidecar()
	product := altReviewProduct{root: root, directory: directory, output: output}
	outcome, err := product.importDecisions(sidecar, decisions)
	if err != nil {
		failRuntime("%v", err)
	}
	refused := ojson.Object{}
	for _, decision := range decisions {
		if reason, ok := outcome.Refused[decision.Key]; ok {
			refused = append(refused, ojson.Pair{decision.Key, reason})
		}
	}
	var meanings meaningBatch
	if len(mathDecisions) > 0 {
		meanings = decideMeanings(newAltPlace(root, []string{directory}, output), mathDecisions)
	}
	for _, decision := range mathDecisions {
		if reason, ok := meanings.outcome.Refused[decision.ID]; ok {
			refused = append(refused, ojson.Pair{decision.ID, reason})
		}
	}
	// Import works on newly read sidecars in memory. A strict import
	// publishes them only when all the decisions are still current.
	if strict && len(refused) > 0 {
		return ojson.Object{{"status", "failed"}, {"sidecar", sidecar.Path}, {"reason", "No decisions saved. Check the refused decisions and review again."}, {"refused", refused}}
	}
	// Both files are ready before the first is written, and a failed second write takes the first back.
	files := meanings.file()
	if len(outcome.Accepted)+len(outcome.Edited) > 0 {
		files = append([]authordir.File{sidecar.File()}, files...)
	}
	if err := authordir.WriteFiles(files); err != nil {
		failRuntime("no decisions saved: %v", err)
	}
	report := ojson.Object{{"status", "success"}, {"sidecar", sidecar.Path}, {"accepted", names(outcome.Accepted)},
		{"edited", names(outcome.Edited)}, {"unchanged", names(outcome.Unchanged)}, {"refused", refused}}
	if len(mathDecisions) > 0 {
		report = report.Set("math_meanings", meanings.report())
	}
	return report
}

// altSetSpec is relatex alt set: a figure's alternative, short description (decision 110) or details
// (decision 125) written into the sidecar, the rest of its entry kept.
func altSetSpec() commandSpec {
	directory := "."
	fields, whole := map[string]string{}, false
	field := func(key string) func(string) error {
		return func(value string) error { fields[key] = value; return nil }
	}
	options := []clihelp.Option{
		textFlag("--paper <directory>", "The paper directory holding "+figdesc.FileName+" (default .)", &directory),
		valueFlag("--alt <text>", "The alternative: one sentence of at most 150 characters", field("alt")),
		valueFlag("--long <text>", "The short description: at most 40 words, purpose first", field("long")),
		valueFlag("--details <text>", "Details beyond the short description, only when a reader needs them (HTML and EPUB show them)",
			field("details")),
		switchFlag("--whole-figure", "The text describes all the pictures of the figure NAME stands in: a reader hears it once, and nothing for the others",
			func() { whole = true }),
	}
	return commandSpec{name: "set", description: "Write a figure's alternative, short description or details into the sidecar",
		long:  "Writes a figure's text into " + figdesc.FileName + "; --long \"\" or --details \"\" removes it. A draft stays a draft until accepted",
		usage: Name + " alt set NAME [DIRECTORY] [--alt TEXT] [--long TEXT] [--details TEXT] [--whole-figure] [--paper DIRECTORY]", options: options,
		args: clihelp.RangeArgs(1, 2), human: altHuman("set"), run: func(rest []string) ojson.Object { return altSet(rest, directory, fields, whole) }}
}

func altSet(rest []string, directory string, fields map[string]string, whole bool) ojson.Object {
	if len(fields) == 0 && !whole {
		fail("give --alt, --long or --details")
	}
	if len(rest) == 2 {
		directory = rest[1]
	}
	directory, _ = paperArg(directory)
	sidecar := altPlace{directory: expandPath(directory)}.sidecar()
	if err := sidecar.SetTexts(rest[0], fields); err != nil {
		failRuntime("%v", err)
	}
	if whole {
		if err := sidecar.Cover(rest[0]); err != nil {
			failRuntime("%v", err)
		}
	}
	if err := sidecar.Write(); err != nil {
		panic(systemCall(err))
	}
	entry := sidecar.Entries[rest[0]]
	result := ojson.Object{{"status", "success"}, {"sidecar", sidecar.Path}, {"figure", rest[0]}}
	if entry != nil {
		result = append(result, ojson.Object{{"alt", entry.Alt}, {"long", entry.Long}, {"details", entry.Details}, {"provenance", entry.Provenance}}...)
		if entry.Decorative {
			result = append(result, ojson.Pair{"decorative", true}, ojson.Pair{"warning",
				"Saved text stays hidden while decorative = true. Check " + figdesc.EntryHeader(rest[0]) + " before converting again."})
		}
	}
	return result
}

func today() string { return time.Now().Format("2006-01-02") }

func names(list []string) []any {
	result := make([]any, len(list))
	for index, name := range list {
		result[index] = name
	}
	return result
}

func anyList(maps []map[string]any) []any {
	result := make([]any, len(maps))
	for index, item := range maps {
		result[index] = ojson.Object{{"figure", item["figure"]}, {"reason", item["reason"]}}
	}
	return result
}

func nonNil(list []any) []any {
	if list == nil {
		return []any{}
	}
	return list
}

// altSettings is the alt_text section of the global configuration.
type altSettings struct {
	command       []string
	uploads       bool
	drawingsFirst bool
	model         string
	timeout       time.Duration
	describerSettings
}

func altTextSettings(settings ojson.Object) altSettings {
	section, _ := settings.Get("alt_text").(ojson.Object)
	result := altSettings{uploads: section.Get("uploads") != false, timeout: 120 * time.Second}
	list, _ := section.Get("command").([]any)
	for _, item := range list {
		result.command = append(result.command, requireString(item))
	}
	if len(result.command) > 0 {
		result.command[0] = expandHome(result.command[0])
		result.model = filepath.Base(result.command[0])
	}
	result.describerSettings = readDescriberSettings(section)
	result.describerSettings.section = "alt_text"
	if len(result.models) > 0 {
		result.model = result.models[0]
	}
	if model, ok := section.Get("model").(string); ok {
		result.model = model
	}
	if seconds, ok := section.Get("timeout_seconds").(int64); ok {
		result.timeout = time.Duration(seconds) * time.Second
	}
	if drawingsFirst, ok := section.Get("drawings_first").(bool); ok {
		result.drawingsFirst = drawingsFirst
	}
	return result
}

// expandHome is a leading ~/ as the home directory; a bare program name stays one, for PATH.
func expandHome(path string) string {
	if path != "~" && fspath.ExpandHome(path) != path {
		return expandPath(path)
	}
	return path
}

// validateAltText checks the "alt_text" section of the global configuration.
func validateAltText(value any, path string) {
	section, ok := value.(ojson.Object)
	if !ok {
		failRuntime("%s: \"alt_text\" must be an object", path)
	}
	for _, pair := range section {
		valid := true
		switch pair.Key() {
		case "command":
			valid = pair.Value() == nil || stringList(pair.Value())
		case "uploads":
			valid = pair.Value() == true || pair.Value() == false
		case "drawings_first":
			valid = pair.Value() == true || pair.Value() == false
		case "model":
			text, isString := pair.Value().(string)
			valid = pair.Value() == nil || isString && text != ""
		case "endpoint", "models", "key_file":
			checkDescriberSetting("alt_text", pair.Key(), pair.Value(), path)
			continue
		case "timeout_seconds":
			number, isNumber := pair.Value().(int64)
			valid = isNumber && number >= 1 && number <= 3600
		default:
			failRuntime("%s: unknown setting \"alt_text.%s\"", path, pair.Key())
		}
		if !valid {
			failRuntime("%s: \"alt_text.%s\" must be %s", path, pair.Key(), altExpected[pair.Key()])
		}
	}
}

var altExpected = map[string]string{"command": "null or a list of strings (the program, then its arguments)",
	"uploads": "true or false", "drawings_first": "true or false", "model": "null or a name", "timeout_seconds": "a number of seconds from 1 to 3600",
	"endpoint": "an http:// or https:// address", "models": "a non-empty list of model names",
	"key_file": "a file name (the file holding the API key, mode 600)"}

// describerSettingCheck returns the validator of a describer key shared by alt_text and
// math_meanings, or nil when key is not one of them.
func describerSettingCheck(key string) func(any) bool {
	switch key {
	case "endpoint":
		return httpURL
	case "models":
		return stringList
	case "key_file":
		return nonEmptyString
	}
	return nil
}

// checkDescriberSetting validates one describer setting of section and reports whether key is
// one of them; a bad value fails with the setting named as section.key.
func checkDescriberSetting(section, key string, value any, path string) bool {
	check := describerSettingCheck(key)
	if check == nil {
		return false
	}
	if !check(value) {
		failRuntime("%s: \"%s.%s\" must be %s", path, section, key, altExpected[key])
	}
	return true
}

// validateMathMeanings checks the "math_meanings" section of the global configuration: only the
// describer settings endpoint, models and key_file, with the same rules as alt_text.
func validateMathMeanings(value any, path string) {
	section, ok := value.(ojson.Object)
	if !ok {
		failRuntime("%s: \"math_meanings\" must be an object", path)
	}
	for _, pair := range section {
		if !checkDescriberSetting("math_meanings", pair.Key(), pair.Value(), path) {
			failRuntime("%s: unknown setting \"math_meanings.%s\"", path, pair.Key())
		}
	}
}

func stringList(value any) bool {
	list, ok := value.([]any)
	if !ok || len(list) == 0 {
		return false
	}
	for _, item := range list {
		if text, isString := item.(string); !isString || text == "" {
			return false
		}
	}
	return true
}

// refuseProjectAltText: a paper's own relatex/config.jsonc may not choose a program to run or say that
// it keeps figures local; a paper from someone else could otherwise run code or skip the approval.
func refuseProjectAltText(values ojson.Object, path string) {
	if values.Has("alt_text") {
		failRuntime("%s: \"alt_text\" may be set only in the global configuration (%s)", path, globalConfigPath())
	}
}

// refuseProjectMathMeanings: a paper's own relatex/config.jsonc may not point math drafting at
// another service; math_meanings is read from the global file only, like alt_text.
func refuseProjectMathMeanings(values ojson.Object, path string) {
	if values.Has("math_meanings") {
		failRuntime("%s: \"math_meanings\" may be set only in the global configuration (%s)", path, globalConfigPath())
	}
}
