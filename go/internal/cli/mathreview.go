package cli

import (
	"path/filepath"
	"slices"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/alttext"
	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/mathdraft"
	"github.com/sarielhp/relatex/internal/meaningfile"
	"github.com/sarielhp/relatex/internal/ojson"
)

// meanings reads the sidecar of the paper's math meanings.
func (p altPlace) meanings() (meaningfile.File, error) {
	return meaningfile.Open(filepath.Join(p.directory, authordir.MathMeanings))
}

// reviewMeanings are the paper's math meanings for the review page. A malformed sidecar is reported
// and leaves the figures reviewable.
func (p altPlace) reviewMeanings(document map[string]any) []meaningfile.ReviewPart {
	file, err := p.meanings()
	if err != nil {
		warn(messages, err.Error()+"; the review page shows no math meanings")
		return nil
	}
	if len(file.Entries) == 0 {
		return nil
	}
	return mathdraft.ReadFormulas(document).Review(file.Entries)
}

// mathReviewSpec is relatex math review: the review page, and the meanings listed with their names.
func mathReviewSpec(root string) commandSpec {
	output := ""
	options := []clihelp.Option{
		textFlag("-o, --output <dir>", "The conversion's product directory (default: the project cache's)", &output),
	}
	return commandSpec{name: "review", description: "Write the review page and list the drafted meanings with their names",
		long: "Writes " + alttext.ReviewName + " (the page relatex alt review writes, figures and math meanings together) and lists each " +
			"suggested meaning with the name the other math commands take, by the formula part it is for: open parts first, those held back from the export ahead of the rest",
		usage: Name + " math review [DIRECTORY] [--output DIR]", options: options, args: clihelp.MaximumNArgs(1),
		human: mathHuman("review"), run: func(rest []string) ojson.Object { return mathReview(root, rest, output) }}
}

// mathReview writes the review page and reports the meanings in review order.
func mathReview(root string, rest []string, output string) ojson.Object {
	place := newAltPlace(root, rest, output)
	file, err := place.meanings()
	if err != nil {
		failRuntime("%v", err)
	}
	document := place.document()
	sidecar := place.sidecar()
	page, meanings := writeReviewPage(place, document, sidecar.NameWholes(figdesc.Figures(root, document)), sidecar, nil)
	list := []any{}
	for index, part := range meanings {
		for _, suggestion := range part.Suggestions {
			entry := suggestion.Entry
			list = append(list, ojson.Object{{"name", entry.ID()}, {"question", int64(index + 1)}, {"part", part.PartText}, {"state", part.Label},
				{"meaning", suggestion.Meaning}, {"concept", entry.Concept}, {"confidence", entry.Confidence}, {"suggestion_state", suggestion.Label},
				{"formula", part.FormulaText}, {"evidence", entry.Evidence}})
		}
	}
	return ojson.Object{{"status", "success"}, {"page", page}, {"sidecar", file.Path}, {"meanings", list}}
}

// mathConfirmSpec is relatex math confirm.
func mathConfirmSpec(root string) commandSpec {
	return mathVerdictSpec(root, meaningfile.VerdictConfirm, "Confirm drafted meanings: the next conversion uses them as yours",
		"NAME... [DIRECTORY]", clihelp.MinimumNArgs(1), nil, verdictOptions{})
}

// mathRejectSpec is relatex math reject.
func mathRejectSpec(root string) commandSpec {
	all := false
	options := []clihelp.Option{
		switchFlag("--all", "Reject every suggestion for the same part: none of these is what it means", func() { all = true }),
	}
	return mathVerdictSpec(root, meaningfile.VerdictReject, "Reject meanings: they are never suggested for that part again",
		"NAME... [DIRECTORY] [--all]", clihelp.MinimumNArgs(1), options, verdictOptions{all: &all})
}

// mathCorrectSpec is relatex math correct: one meaning given another concept.
func mathCorrectSpec(root string) commandSpec {
	var right meaningfile.Decision
	options := []clihelp.Option{
		textFlag("--concept <name>", "The right concept, from the vocabulary the review page offers", &right.Concept),
		textFlag("--args <paths>", "The concept's arguments as node paths below the part, such as \"0 1\" (default: worked out from the part)", &right.Args),
	}
	return mathVerdictSpec(root, meaningfile.VerdictCorrect, "Give one meaning the right concept",
		"NAME [DIRECTORY] --concept CONCEPT [--args PATHS]", clihelp.RangeArgs(1, 2), options, verdictOptions{right: &right})
}

// verdictOptions are what one verdict's own options set: a correction's concept and arguments, and
// whether a rejection covers the whole part.
type verdictOptions struct {
	right *meaningfile.Decision
	all   *bool
}

// mathVerdictSpec is a command that records one verdict on the meanings its words name.
func mathVerdictSpec(root, verdict, description, usage string, args clihelp.ArgsValidator, options []clihelp.Option,
	extra verdictOptions,
) commandSpec {
	output := ""
	options = append(options, textFlag("-o, --output <dir>", "The product directory used for review", &output))
	return commandSpec{name: verdict, description: description,
		long:  description + ". Writes the verdict to " + authordir.MathMeanings + "; relatex math review lists the names",
		usage: Name + " math " + verdict + " " + usage + " [--output DIR]", options: options, args: args,
		human: mathHuman(verdict), run: func(rest []string) ojson.Object {
			decision := meaningfile.Decision{Verdict: verdict}
			if right := extra.right; right != nil {
				if right.Concept == "" {
					fail("--concept is required: the right concept")
				}
				decision.Concept, decision.Args = right.Concept, right.Args
			}
			return mathDecide(root, rest, output, decision, extra.all != nil && *extra.all)
		}}
}

// mathDecide records the decision for every named meaning, or for none when one is refused; all takes the
// other suggestions for the same parts too.
func mathDecide(root string, rest []string, output string, decision meaningfile.Decision, all bool) ojson.Object {
	ids, directory := splitDirectory(rest, ".", false)
	if decision.Verdict == meaningfile.VerdictCorrect && len(ids) != 1 {
		fail("a correction names one meaning")
	}
	place := newAltPlace(root, []string{directory}, output)
	if all {
		ids = place.partNames(ids)
	}
	decisions := make([]meaningfile.Decision, len(ids))
	for index, id := range ids {
		decisions[index] = decision
		decisions[index].ID = id
	}
	batch := decideMeanings(place, decisions)
	for _, id := range ids {
		if reason, refused := batch.outcome.Refused[id]; refused {
			failRuntime("meaning %s: %s", id, reason)
		}
	}
	batch.write()
	return append(ojson.Object{{"status", "success"}, {"sidecar", batch.sidecar.Path}}, append(batch.report(),
		ojson.Pair{"next", "convert again to carry the decision into the outputs"})...)
}

// partNames adds to the named meanings the other suggestions for the same parts.
func (p altPlace) partNames(ids []string) []string {
	file, err := p.meanings()
	if err != nil {
		failRuntime("%v", err)
	}
	result := []string{}
	for _, id := range ids {
		index, err := meaningfile.Find(file.Entries, id)
		if err != nil {
			failRuntime("meaning %s: %v", id, err)
		}
		for _, entry := range file.Entries {
			if entry.SamePart(file.Entries[index]) && !slices.Contains(result, entry.ID()) {
				result = append(result, entry.ID())
			}
		}
	}
	return result
}

// meaningBatch is a batch of math decisions applied in memory, not yet written.
type meaningBatch struct {
	sidecar meaningfile.File
	entries []meaningfile.Entry
	outcome mathdraft.Outcome
	means   []string // each part given a meaning and what it now means, in words
}

// decideMeanings applies the decisions to the paper's meanings in memory. Only a confirmation or a
// correction has to fit the last conversion's formula, so rejecting needs no conversion.
func decideMeanings(place altPlace, decisions []meaningfile.Decision) meaningBatch {
	sidecar, err := place.meanings()
	if err != nil {
		failRuntime("%v", err)
	}
	document := map[string]any{}
	for _, decision := range decisions {
		if decision.Verdict != meaningfile.VerdictReject {
			document = place.document()
			break
		}
	}
	batch := meaningBatch{sidecar: sidecar}
	formulas := mathdraft.ReadFormulas(document)
	batch.entries, batch.outcome = formulas.Decide(sidecar.Entries, decisions)
	for _, entry := range batch.entries {
		if entry.Settled() && !slices.Contains(sidecar.Entries, entry) {
			batch.means = append(batch.means, entry.ID()+": "+formulas.Meaning(entry))
		}
	}
	return batch
}

// file is the sidecar with the batch applied, ready to write; none when the batch changed nothing.
func (b meaningBatch) file() []authordir.File {
	if !b.outcome.Changed() {
		return nil
	}
	file, err := b.sidecar.Prepare(b.entries)
	if err != nil {
		failRuntime("%v", err)
	}
	return []authordir.File{file}
}

// write saves the batch when it changed anything.
func (b meaningBatch) write() {
	if err := authordir.WriteFiles(b.file()); err != nil {
		failRuntime("%v", err)
	}
}

// report lists what the batch did.
func (b meaningBatch) report() ojson.Object {
	report := ojson.Object{{"confirmed", names(b.outcome.Confirmed)}, {"corrected", names(b.outcome.Corrected)},
		{"rejected", names(b.outcome.Rejected)}, {"unchanged", names(b.outcome.Unchanged)}}
	if len(b.means) > 0 {
		report = append(report, ojson.Pair{"means", names(b.means)})
	}
	return report
}
