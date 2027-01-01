package pipeline

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/frontmatter"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mathintent"
	"github.com/sarielhp/relatex/internal/ojson"
)

// mathMeaningsPath is the paper's model-drafted math meanings sidecar (decision 207):
// relatex/math-meanings.toml beside relatex/alt.toml. It is empty before the input is captured.
func (c *conversion) mathMeaningsPath() string {
	alt := c.altTextPath()
	if alt == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(alt), filepath.Base(authordir.MathMeanings))
}

// applyMathMeanings reads the paper's math-meanings sidecar, counts what each math node's
// projection does with the entries (the author's own intent wins), stores the non-rejected Core entries in the document extra
// and emits the review diagnostics. A missing sidecar changes nothing; an unreadable one gives
// math.invalid and no meaning is used. The conversion goes on in both cases.
func (c *conversion) applyMathMeanings() {
	named := map[string]bool{}
	defer func() { c.dropFormerFormulas(named) }()
	path := c.mathMeaningsPath()
	if path == "" {
		return
	}
	drafts, err := mathexport.ReadMeaningSidecar(path)
	if err != nil {
		c.diagnostics.Add("math.invalid", err.Error()+"; no math meaning from it is used", nil)
		return
	}
	if len(drafts) == 0 {
		return
	}
	for _, draft := range drafts {
		named[draft.Formula] = true
	}
	drafts = c.carriedMeanings(drafts)
	report, seen, dropped := countMathMeaningReports(c.document, drafts)
	stored := mathMeaningCarrier(drafts, seen)
	if len(stored) > 0 {
		before := digest(c.document)
		c.document["math_meanings"] = stored
		if c.sourceMap != nil && c.sourceMap["document_sha256"] == before {
			c.sourceMap["document_sha256"] = digest(c.document)
		}
	}
	c.mathMeaningDiagnostics(report, staleMeaningNames(drafts, seen), droppedMeaningNames(dropped))
}

// carriedMeanings are the entries with those made for a formula's former form on the document's.
func (c *conversion) carriedMeanings(drafts []mathexport.MeaningDraft) []mathexport.MeaningDraft {
	return mathexport.CarryMeanings(mathexport.FormerFormulas(c.document), drafts)
}

// dropFormerFormulas takes the former forms out of the document that no entry of the sidecar names.
func (c *conversion) dropFormerFormulas(named map[string]bool) {
	kept, _ := c.document[mathexport.FormerKey].(map[string]any)
	if len(kept) == 0 {
		return
	}
	bound := c.sourceMap != nil && c.sourceMap["document_sha256"] == digest(c.document)
	used := map[string]any{}
	for id, former := range kept {
		if _, hash, ok := mathexport.FormerOf(c.document, id); ok && named[hash] {
			used[id] = former
		}
	}
	if c.document[mathexport.FormerKey] = used; len(used) == 0 {
		delete(c.document, mathexport.FormerKey)
	}
	if bound {
		c.sourceMap["document_sha256"] = digest(c.document)
	}
}

// countMathMeaningReports projects every math node whose formula has drafts as the export does,
// author intent included, and sums what became of the drafts, so every sidecar entry counts once
// even when its formula occurs several times; drafts matching no formula count as stale. It
// also returns the document's formula hashes and the drafts the export dropped, in sidecar order.
func countMathMeaningReports(document map[string]any, drafts []mathexport.MeaningDraft) (mathexport.MeaningReport, map[string]bool, []mathexport.MeaningDraft) {
	grouped := map[string][]mathexport.MeaningDraft{}
	for _, draft := range drafts {
		grouped[draft.Formula] = append(grouped[draft.Formula], draft)
	}
	macros := mathintent.MacrosOf(document)
	tallies := map[string]*mathexport.MeaningTally{}
	seen := map[string]bool{}
	nodes, _ := document["nodes"].(map[string]any)
	for _, value := range nodes {
		info, ok := value.(map[string]any)
		if !ok || info["type"] != "math" {
			continue
		}
		source, _ := info["mathml"].(string)
		if source == "" {
			continue
		}
		root := mathexport.ParsePaper(source)
		hash := mathexport.MeaningHash(root)
		seen[hash] = true
		group := grouped[hash]
		if len(group) == 0 {
			continue
		}
		if tallies[hash] == nil {
			tallies[hash] = mathexport.NewMeaningTally(hash, group)
		}
		tallies[hash].Add(root, info, macros)
	}
	var total mathexport.MeaningReport
	var dropped []mathexport.MeaningDraft
	for _, draft := range drafts {
		tally := tallies[draft.Formula]
		if tally == nil {
			continue
		}
		addMeaningReport(&total, tally.Report())
		dropped = append(dropped, tally.Dropped()...)
		delete(tallies, draft.Formula)
	}
	for _, draft := range drafts {
		if !seen[draft.Formula] {
			total.Stale++
		}
	}
	return total, seen, dropped
}

// addMeaningReport adds the exported counters of part to total.
func addMeaningReport(total *mathexport.MeaningReport, part mathexport.MeaningReport) {
	total.Applied += part.Applied
	total.Confirmed += part.Confirmed
	total.Unreviewed += part.Unreviewed
	total.Held += part.Held
	total.Skipped += part.Skipped
	total.Stale += part.Stale
	total.Dropped += part.Dropped
	total.Corrected += part.Corrected
	total.Rejected += part.Rejected
}

// mathMeaningSummary is the conversion report's math_meanings object: each entry of the paper's
// math-meanings sidecar counted once under what became of it, so the counts add up to the
// entries. drafted is exported without the author's confirmation; skipped is neither exported nor
// held (a draft below high confidence, or a node that already has an intent). It is false without
// a document or a readable sidecar that has entries, and the report then has no such key.
func (c *conversion) mathMeaningSummary() (ojson.Object, bool) {
	path := c.mathMeaningsPath()
	// A products-only build has no document, so no formula to hold an entry against.
	if path == "" || c.document == nil {
		return nil, false
	}
	drafts, err := mathexport.ReadMeaningSidecar(path)
	if err != nil || len(drafts) == 0 {
		return nil, false
	}
	report, _, _ := countMathMeaningReports(c.document, c.carriedMeanings(drafts))
	return ojson.Object{
		{"drafted", int64(report.Unreviewed)},
		{"confirmed", int64(report.Confirmed - report.Corrected)},
		{"corrected", int64(report.Corrected)},
		{"rejected", int64(report.Rejected)},
		{"held", int64(report.Held)},
		{"dropped", int64(report.Dropped)},
		{"stale", int64(report.Stale)},
		{"skipped", int64(report.Skipped - report.Rejected)},
	}, true
}

// mathMeaningCarrier is the document's math_meanings list: the sidecar entries whose formula
// occurs in the document and which the export gate applies.
func mathMeaningCarrier(drafts []mathexport.MeaningDraft, seen map[string]bool) []any {
	stored := []any{}
	for _, draft := range drafts {
		if !seen[draft.Formula] || mathexport.MeaningFate(draft) != mathexport.MeaningApplied {
			continue
		}
		args := []any{}
		for _, arg := range draft.Args {
			args = append(args, arg)
		}
		stored = append(stored, map[string]any{
			"formula":    draft.Formula,
			"concept":    string(draft.Concept),
			"node":       draft.Node,
			"args":       args,
			"confidence": draft.Confidence,
			"status":     draft.Status,
		})
	}
	return stored
}

// staleNameLength is how much of a stale entry's TeX the warning prints.
const staleNameLength = 60

// staleMeaningNames names the formulas the document no longer has, each once: the TeX it was
// drafted for on one clipped line, or else the start of its hash.
func staleMeaningNames(drafts []mathexport.MeaningDraft, seen map[string]bool) []string {
	names := []string{}
	listedFormulas := map[string]bool{}
	for _, draft := range drafts {
		if seen[draft.Formula] || listedFormulas[draft.Formula] {
			continue
		}
		listedFormulas[draft.Formula] = true
		names = append(names, meaningFormulaName(draft))
	}
	return names
}

// meaningFormulaName names a draft's formula: its TeX on one clipped line, or else the start of its hash.
func meaningFormulaName(draft mathexport.MeaningDraft) string {
	if name := frontmatter.Clip(strings.Join(strings.Fields(draft.TeX), " "), staleNameLength); name != "" {
		return name
	}
	return "formula " + frontmatter.Clip(draft.Formula, 8)
}

// droppedMeaningNames names each dropped entry by its status, concept and formula, the author's
// decisions first: losing one of those must not pass unnoticed.
func droppedMeaningNames(drafts []mathexport.MeaningDraft) []string {
	var decided, drafted []string
	for _, draft := range drafts {
		name := draft.Status + " " + string(draft.Concept) + " in " + meaningFormulaName(draft)
		if draft.Status == mathexport.MeaningDrafted {
			drafted = append(drafted, name)
		} else {
			decided = append(decided, name)
		}
	}
	return append(decided, drafted...)
}

// mathMeaningDiagnostics emits the warning for each non-zero count the sidecar produced.
func (c *conversion) mathMeaningDiagnostics(report mathexport.MeaningReport, stale, dropped []string) {
	if count := report.Unreviewed; count > 0 {
		c.diagnostics.Add("math.unreviewed", fmt.Sprintf("%d drafted math meanings are exported that nobody confirmed; "+
			"decide on them with relatex math review", count), int64(count))
	}
	if count := report.Held; count > 0 {
		c.diagnostics.Add("math.held", fmt.Sprintf("%d drafted math meanings are held back until you confirm them "+
			"(transpose, hermitian-transpose and adjoint always are, and a part with several likely meanings is too); "+
			"decide on them with relatex math review", count), int64(count))
	}
	if count := report.Stale; count > 0 {
		c.diagnostics.Add("math.stale", fmt.Sprintf("%d math meaning entries match no formula of the paper "+
			"(the formula hash changed: %s)", count, listed(stale)), int64(count))
	}
	if count := report.Dropped; count > 0 {
		c.diagnostics.Add("math.dropped", fmt.Sprintf("%d math meaning entries fit no node or arity, "+
			"or use a concept that needs reader support: %s", count, listed(dropped)), int64(count))
	}
}
