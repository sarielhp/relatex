package cli

import (
	"net/url"
	"path/filepath"
	"slices"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/alttext"
	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/mathdraft"
	"github.com/sarielhp/relatex/internal/meaningfile"
	"github.com/sarielhp/relatex/internal/ojson"
)

// mathLong is the math command's help (decision 207).
const mathLong = "Model-drafted math meanings in DIRECTORY/" + authordir.MathMeanings + ", read by the next conversion:\n" +
	"  relatex math draft [DIRECTORY]  draft meanings for ambiguous parts of the last conversion's formulas\n" +
	"  relatex math review [DIRECTORY]  write " + alttext.ReviewName + " and list the meanings with their names\n" +
	"  relatex math confirm NAME... [DIRECTORY]  the drafted meaning is right\n" +
	"  relatex math correct NAME [DIRECTORY] --concept CONCEPT  it means something else\n" +
	"  relatex math reject NAME... [DIRECTORY] [--all]  the part does not mean that (--all: none of the part's suggestions)"

// mathSpec is relatex math: drafting and reviewing the meanings of ambiguous formula parts.
func mathSpec(root string) commandSpec {
	return commandSpec{name: "math", description: "Draft and review the meanings of ambiguous formula parts",
		long: mathLong, usage: Name + " math draft|review|confirm|correct|reject ...",
		subcommands: []commandSpec{mathDraftSpec(root), mathReviewSpec(root), mathConfirmSpec(root), mathCorrectSpec(root), mathRejectSpec(root)}}
}

// mathDraftRequest is what a math draft command line asked for.
type mathDraftRequest struct {
	model, output       string
	limit               int64
	dryRun, allowUpload bool
}

// mathDraftSpec is the relatex math draft subcommand.
func mathDraftSpec(root string) commandSpec {
	var request mathDraftRequest
	options := []clihelp.Option{
		textFlag("--model <name>", "Model name to ask (overrides math_meanings.models)", &request.model),
		integerFlag("--limit <n>", "Send at most N formulas in this run; the rest wait for the next",
			func(value int64) { request.limit = value }),
		switchFlag("--dry-run", "Ask the model but write nothing; report the entries it would write",
			func() { request.dryRun = true }),
		switchFlag("--allow-upload", "Record your approval to send this paper's formulas and context to the endpoint, then draft",
			func() { request.allowUpload = true }),
		textFlag("-o, --output <dir>", "The conversion's product directory (default: the project cache's)", &request.output),
	}
	return commandSpec{name: "draft", description: "Draft meanings for ambiguous parts of the last conversion's formulas",
		long: "Asks the configured model to name concepts for the ambiguous parts of each formula of the last conversion " +
			"that has candidates, and writes validated high-confidence drafts to " + authordir.MathMeanings + " for review",
		usage:   Name + " math draft [DIRECTORY] [--model NAME] [--limit N] [--dry-run] [--allow-upload] [--output DIR]",
		options: options, args: clihelp.MaximumNArgs(1),
		run: func(rest []string) ojson.Object { return mathDraft(root, rest, request) }}
}

// mathDraft asks the model about the last conversion's candidate formulas and writes the drafts
// to the paper's meanings sidecar.
func mathDraft(root string, rest []string, request mathDraftRequest) ojson.Object {
	place := newAltPlace(root, rest, request.output)
	document := place.documentToSend() // a dry run asks the model too
	settings := mathMeaningsSettings(place.settings)
	settings.checkKeyFile()
	cfg, err := mathDescribeConfig(place.settings, request.model)
	if err != nil {
		failRuntime("%v", err)
	}
	cfg.Log = messages
	sidecar := place.sidecar()
	approveMathUpload(sidecar, request.allowUpload, !request.dryRun)
	path := filepath.Join(place.directory, authordir.MathMeanings)
	existing, err := meaningfile.Read(path)
	if err != nil {
		failRuntime("%v", err)
	}
	warn(messages, "Sending formula TeX or MathML and its surrounding paragraph to "+endpointHost(cfg.Endpoint)+" for math draft")
	drafter := &mathdraft.Drafter{Today: today(), Limit: int(request.limit),
		Ask: func(prompt string) (string, string, error) {
			result, askErr := alttext.AskText(cfg, prompt)
			if askErr != nil {
				return "", "", askErr
			}
			return result.Text, result.AnsweredBy, nil
		}}
	outcome, err := drafter.Run(document, existing)
	if err != nil {
		failRuntime("%v", err)
	}
	if !request.dryRun && len(outcome.Entries) > 0 {
		if err := meaningfile.Write(path, outcome.Entries); err != nil {
			failRuntime("%v", err)
		}
	}
	return mathDraftReport(path, outcome, request.dryRun)
}

// endpointHost is the host part of endpoint, for the upload note; an unparsable endpoint stays.
func endpointHost(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" {
		return endpoint
	}
	return parsed.Host
}

// mathDraftReport builds a run's result object, with the entries listed only for a dry run.
func mathDraftReport(path string, outcome mathdraft.Result, dryRun bool) ojson.Object {
	status := "success"
	if len(outcome.Failed) > 0 {
		status = "diagnostic"
	}
	result := ojson.Object{{"status", status}, {"sidecar", path}, {"asked", int64(outcome.Asked)},
		{"drafted", int64(len(outcome.Entries))}, {"dropped", mathDropped(outcome.Dropped)},
		{"skipped", int64(outcome.Skipped)}, {"failed", mathFailed(outcome.Failed)}, {"dry_run", dryRun}}
	if dryRun {
		return append(result, ojson.Pair{"entries", mathEntryList(outcome.Entries)})
	}
	return append(result, ojson.Pair{"next", "relatex math review, then confirm, correct or reject each draft (kept in " +
		authordir.MathMeanings + "), then convert again"})
}

// mathDropped is the dropped counts by reason, sorted by reason.
func mathDropped(counts map[string]int) ojson.Object {
	reasons := make([]string, 0, len(counts))
	for reason := range counts {
		reasons = append(reasons, reason)
	}
	slices.Sort(reasons)
	result := ojson.Object{}
	for _, reason := range reasons {
		result = append(result, ojson.Pair{reason, int64(counts[reason])})
	}
	return result
}

// mathFailed lists the formulas whose request failed, with their error text.
func mathFailed(failures []mathdraft.Failure) []any {
	result := make([]any, len(failures))
	for index, failure := range failures {
		result[index] = ojson.Object{{"formula", failure.Formula}, {"reason", failure.Reason}}
	}
	return result
}

// mathEntryList lists the drafts a dry run would write, one object per entry.
func mathEntryList(entries []meaningfile.Entry) []any {
	result := make([]any, len(entries))
	for index, entry := range entries {
		result[index] = ojson.Object{{"node", entry.Node}, {"concept", entry.Concept}, {"args", entry.Args},
			{"evidence", entry.Evidence}, {"tex", entry.TeX}}
	}
	return result
}
