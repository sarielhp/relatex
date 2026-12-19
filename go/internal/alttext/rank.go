package alttext

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/figdesc"
)

// QualityReview is independent of drafting and of the two-judge approval
// round. Only AllowUpload can initiate a request, even after a draft approval.
type QualityReview struct {
	Product, Cache  string
	Endpoint, Model string
	FigureKey       string
	AllowUpload     bool
	Limit, StartAt  int
	Assess          func(prompt, path string, figure *figdesc.Figure) (string, error)
}

// Finding describes the largest problem the reviewer could substantiate.
type Finding struct {
	Issue  string `json:"issue"`
	Quote  string `json:"quote"`
	Reason string `json:"reason"`
	Action string `json:"action"`
}

// Priority is one occurrence, including unassessed pictures and the reason
// they were skipped. Rank is zero outside the list of actionable findings.
type Priority struct {
	Finding
	Rank, Position                     int
	Key, Location, Origin, Provenance  string
	ReviewID, PlacementID              string
	Alt, Long, Details, Caption, Panel string
	Assessment                         string
}

// QuoteLocation identifies every field containing the reviewer's exact
// words. A repeated phrase alone cannot tell us which use they meant.
func (r Priority) QuoteLocation() string {
	if r.Quote == "" {
		return ""
	}
	var matches []string
	for _, field := range [][2]string{{"Alternative text", r.Alt}, {"Short description", r.Long}, {"Details", r.Details}} {
		if strings.Contains(field[1], r.Quote) {
			matches = append(matches, field[0])
		}
	}
	return strings.Join(matches, ", ")
}

// Ranking counts new attempts separately from cache hits and failed requests.
type Ranking struct {
	FigureKey, Model                          string
	Rows                                      []Priority
	NextOccurrence                            int // first eligible request held back by the limit
	Requests, Cached, Failed, Unsaved, Ranked int
}

// Inconclusive keeps pending or unsuccessful checks separate from
// adequate descriptions and intentional decorations.
func (r Priority) Inconclusive() bool {
	return r.Rank == 0 && r.Issue != "adequate" && r.Issue != "decorative"
}

// UnapprovedDraft describes the text actually being assessed. Stale model
// text is withheld, and a source alternative can take precedence over it.
func (r Priority) UnapprovedDraft() bool {
	return r.Provenance == figdesc.Model && r.Alt != ""
}

// DraftOccurrences counts uses, including repeated uses of one draft.
func (r Ranking) DraftOccurrences() int {
	n := 0
	for _, row := range r.Rows {
		if row.UnapprovedDraft() {
			n++
		}
	}
	return n
}

// Unassessed counts the pictures a reviewer still needs to check by hand.
func (r Ranking) Unassessed() int {
	n := 0
	for _, row := range r.Rows {
		if row.Inconclusive() {
			n++
		}
	}
	return n
}

// ReviewID binds the form to its displayed occurrence and the other uses
// its decision can change. A direct source alternative is always protected.
// Include a stale entry even though its old text stays out of the report.
func ReviewID(f *figdesc.Figure, entry *figdesc.Entry) string {
	primary := f.DecisionUse()
	if len(primary.IDs) == 0 || primary.IDs[0] == "" {
		return ""
	}
	fields := []any{f.Key, primary.IDs[0], f.Identity(), f.DisplaySHA256, f.Turns,
		f.Caption, f.Context, f.Provenance(), f.Alt(), f.Long(), f.Details(), entry}
	if panelLabel(f.Panel) != "" {
		fields = append(fields, f.Panel)
	}
	for _, use := range f.Uses {
		if use != primary && !use.FromSource() {
			fields = append(fields, ReviewID(use, entry))
		}
	}
	data, err := json.Marshal(fields)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// PlacementIDs links a secondary finding to its context in a shared
// form. Bind both snapshots. A new group, protected source text, or
// a different view of the same file cannot inherit the link.
func PlacementIDs(group *figdesc.Figure, entry *figdesc.Entry) []string {
	ids := make([]string, len(group.Uses))
	if len(group.Uses) == 0 {
		return ids
	}
	primary := group.DecisionUse()
	form := ReviewID(group, entry)
	if form == "" || group.MixedViews() || primary.UsesSourceText(entry) || primary.SHA256 == "" || primary.DisplaySHA256 == "" {
		return ids
	}
	for i, use := range group.Uses {
		if use == primary || use.UsesSourceText(entry) || !samePlacementView(primary, use) {
			continue
		}
		if id := ReviewID(use, entry); id != "" {
			ids[i] = form + ":" + id
		}
	}
	return ids
}

func samePlacementView(a, b *figdesc.Figure) bool {
	return a.Identity() == b.Identity() && a.DisplaySHA256 == b.DisplaySHA256
}

func panelLabel(panel figdesc.Panel) string {
	var parts []string
	if panel.Count > 1 && panel.Index > 0 {
		parts = append(parts, fmt.Sprintf("Picture %d of %d in reading order", panel.Index, panel.Count))
	}
	if panel.Subcaption != "" {
		parts = append(parts, panel.Subcaption)
	}
	if panel.RowText != "" {
		parts = append(parts, "Group text · "+panel.RowText)
	}
	return strings.Join(parts, " · ")
}

// The order is a policy for the author tool, never a numerical model score.
var issueOrder = []string{"missing", "misleading", "stale", "omission", "clarity", "uncertain", "unavailable", "failed", "pending", "adequate", "decorative"}

func (r Priority) order() int { return slices.Index(issueOrder, r.Issue) }

func reviewPlacements(figures []*figdesc.Figure, sidecar *figdesc.Sidecar) (map[*figdesc.Figure]*figdesc.Figure, map[*figdesc.Figure]string) {
	// Keep the displayed occurrence and secondary placements distinct.
	groups := map[*figdesc.Figure]*figdesc.Figure{}
	placements := map[*figdesc.Figure]string{}
	for _, group := range figdesc.GroupFigures(figures) {
		if len(group.Uses) > 0 {
			groups[group.DecisionUse()] = group
			ids := PlacementIDs(group, sidecar.Entries[group.Key])
			for i, use := range group.Uses {
				placements[use] = ids[i]
			}
		}
	}
	return groups, placements
}

// Rank puts reader impact first, breaking ties in document order.
func (q QualityReview) Rank(figures []*figdesc.Figure, sidecar *figdesc.Sidecar) Ranking {
	result := Ranking{FigureKey: q.FigureKey, Model: q.Model}
	groups, placements := reviewPlacements(figures, sidecar)
	for i, f := range figures {
		if q.FigureKey != "" && q.FigureKey != f.Key {
			continue
		}
		entry := sidecar.Entries[f.Key]
		text, fromFile, stale := f.ReviewText(entry)
		row := Priority{Position: i + 1, Key: f.Key, ReviewID: ReviewID(f, entry), Origin: "export", Provenance: text.Provenance,
			Alt: text.Alt, Long: text.Long, Details: text.Details, Caption: f.Caption, Panel: panelLabel(f.Panel), Assessment: "local"}
		row.PlacementID = placements[f]
		if group := groups[f]; group != nil {
			row.ReviewID = ReviewID(group, entry)
		}
		if len(f.Places) > 0 {
			row.Location = fmt.Sprintf("%s:%d", f.Places[0].File, f.Places[0].Line)
		}
		if fromFile {
			row.Origin = figdesc.FileName
			row.Provenance = entry.Provenance
		}
		switch {
		case stale:
			row.Issue, row.Reason = "stale", staleLabel(entry, f)
			_, repeated := placements[f]
			row.Action = staleRecovery(entry, f, repeated)
			if row.Action == "" {
				row.Action = "Check the saved description against the current picture in relatex alt review."
			}
		case text.Decorative:
			row.Issue, row.Reason = "decorative", "Marked decorative."
		case !figdesc.HasText(row.Alt):
			row.Issue, row.Reason = "missing", "No text alternative."
			row.Action = "Describe the figure's purpose or mark it decorative if it conveys no information."
		default:
			q.review(&result, &row, f)
		}
		result.Rows = append(result.Rows, row)
	}
	slices.SortStableFunc(result.Rows, func(a, b Priority) int { return cmp.Compare(a.order(), b.order()) })
	for i, row := range result.Rows {
		if row.order() < slices.Index(issueOrder, "uncertain") {
			result.Ranked++
			result.Rows[i].Rank = result.Ranked
		}
	}
	return result
}

func (q QualityReview) review(result *Ranking, row *Priority, f *figdesc.Figure) {
	path, ok := f.VerifiedDisplay(q.Product)
	if !ok {
		row.Issue, row.Reason = "unavailable", "The displayed file is missing or changed. Convert again."
		return
	}
	prompt, err := reviewPrompt(*row, f.Context, f.Panel)
	if err != nil {
		row.Issue, row.Assessment, row.Reason = "failed", "failed", "Cannot prepare the description for review."
		result.Failed++
		return
	}
	cache := q.cachePath(f, prompt)
	if cache != "" {
		data, _ := os.ReadFile(cache)
		if finding, valid := parseFinding(string(data), *row); valid {
			row.Finding, row.Assessment = finding, "cached"
			result.Cached++
			return
		}
	}
	// A restart only advances new requests. Earlier cache hits and local
	// findings still belong in the report, with their document positions.
	eligible := q.AllowUpload && q.Assess != nil && row.Position >= q.StartAt
	if !eligible || result.Requests >= q.Limit {
		if eligible && result.NextOccurrence == 0 {
			result.NextOccurrence = row.Position
		}
		row.Issue, row.Reason = "pending", "No current AI assessment."
		return
	}
	result.Requests++
	answer, err := q.Assess(prompt, path, f)
	finding, valid := parseFinding(answer, *row)
	if err != nil || !valid {
		row.Issue, row.Assessment = "failed", "failed"
		row.Reason = "Cannot prepare the picture or contact the reviewer. Check the image tools and endpoint."
		if errors.Is(err, errIncompleteAnswer) {
			row.Reason = "The reviewer declined or did not finish. Check this picture manually."
		} else if err == nil {
			row.Reason = "The reviewer returned an invalid finding or quoted text absent from the description."
		}
		result.Failed++
		return
	}
	row.Finding, row.Assessment = finding, "new"
	if cache != "" && !saveFinding(cache, finding) {
		result.Unsaved++
	}
}

// The prompt includes the rubric, all three texts and the surrounding prose.
// Bind the advice to the view, displayed bytes and reviewer as well.
func (q QualityReview) cachePath(f *figdesc.Figure, prompt string) string {
	if q.Cache == "" || q.Endpoint == "" || q.Model == "" {
		return ""
	}
	// Earlier cache entries carry no evidence that the response was final.
	data, err := json.Marshal([]any{"quality-v2", q.Endpoint, q.Model, f.DisplaySHA256, f.Identity(), f.Turns, prompt})
	if err != nil {
		return ""
	}
	return filepath.Join(q.Cache, fmt.Sprintf("%x.json", sha256.Sum256(data)))
}

func saveFinding(path string, finding Finding) bool {
	data, err := json.Marshal(finding)
	return err == nil && os.MkdirAll(filepath.Dir(path), 0o700) == nil && canonjson.WriteAtomic(path, data) == nil
}
