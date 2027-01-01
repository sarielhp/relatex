// Package reviewpage is `relatex review` (decision 202): a page served on this machine only where the
// author answers the items an AI review round judged (relatex/judge.toml) — figure-description drafts
// and captions that name colours. The queue puts escalations first, then revisions, then a random
// sample of the items the judges accepted; once that sample is answered clean, one bulk accept closes
// the rest as "sampled" (reviewed by AI, sampled by the author), never as the author's own review.
// Every answer is written at once where the checks read it (relatex/alt.toml, relatex/hints.json) and
// recorded in judge.toml.
package reviewpage

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/judgefile"
)

// Kinds of a card.
const (
	FigureCard  = "figure"
	CaptionCard = "caption"
)

// Groups of the queue, in its order.
const (
	GroupEscalate = "escalate"
	GroupRevise   = "revise"
	GroupStale    = "stale"    // a verdict exists, but on an older figure, draft text or caption: judge again
	GroupUnjudged = "unjudged" // no verdict at all: the judge round never covered it
	GroupSample   = "sample"
)

// Paper is one paper directory to review: its relatex/ files and its last export.
type Paper struct {
	Root   string         // repository root where schemas/ lives
	Name   string         // how the page names it (the directory, or a store item)
	Dir    string         // the paper directory holding relatex/
	Output string         // the export directory: figs/, accessibility.json
	Doc    map[string]any // the export's document (document.json.gz), nil without one
	Report map[string]any // the export's accessibility.json, nil without one

}

// Card is one item the page shows.
type Card struct {
	ID         string            `json:"id"`
	Paper      string            `json:"paper"`
	Kind       string            `json:"kind"`
	Key        string            `json:"key"`
	Group      string            `json:"group"`
	Verdict    string            `json:"verdict"`
	Reason     string            `json:"reason"`
	Proposed   map[string]string `json:"proposed,omitempty"`
	Alt        string            `json:"alt,omitempty"`
	Long       string            `json:"long,omitempty"`
	Details    string            `json:"details,omitempty"`
	Caption    string            `json:"caption,omitempty"`
	Images     []string          `json:"images"` // addresses on the page; files holds what they serve
	Answer     string            `json:"answer,omitempty"`
	Pool       string            `json:"pool"`                 // the sample pool: the kind and the judge pair (poolName)
	NoImage    string            `json:"no_image,omitempty"`   // why a card shows no figure
	NeedsText  bool              `json:"needs_text,omitempty"` // editable, but there is no text to accept
	Unverified bool              `json:"unverified,omitempty"` // no proven match between the draft and this export

	paper  int
	files  []reviewImage // the figure files shown, in the export directory
	sha    string        // the figure's or caption's sha256
	accept bool          // a current judge accept: a member of the pool the sample is drawn from
}

// figureCards are a paper's figure cards: every model draft, and the drafts answered on this page
// before (judge.toml author), each with its current verdict.
func figureCards(index int, paper Paper, sidecar *figdesc.Sidecar, judged *judgefile.File) []*Card {
	views := figureViews(paper, sidecar)
	cards := []*Card{}
	for _, key := range sidecar.Keys() {
		entry := sidecar.Entries[key]
		verdict := judged.Figures[key]
		answered := verdict != nil && verdict.Author != ""
		if entry.Provenance != figdesc.Model && !answered {
			continue
		}
		card := &Card{ID: cardID(index, FigureCard, key), Paper: paper.Name, Kind: FigureCard, Key: key, Alt: entry.Alt,
			Long: entry.Long, Details: entry.Details, paper: index, sha: entry.SHA256}
		card.checkView(paper.Output, entry, views[key])
		current := verdict != nil && verdict.SHA256 == entry.SHA256 &&
			(answered || verdict.TextSHA256 == judgefile.TextSHA(entry.Alt, entry.Long, entry.Details))
		judge(card, verdict, current)
		card.Pool = poolName(FigureCard, verdict, judged)
		cards = append(cards, card)
	}
	return cards
}

// judge copies a verdict onto its card and sorts it into a group. A missing verdict is "unjudged" and a verdict on an
// older figure, draft or caption is "stale": both are plain review cards that show no verdict (a stale verdict is never
// presented as the judges' word on this text) and sit outside every sample pool, so no bulk accept reaches them.
func judge(card *Card, verdict *judgefile.Verdict, current bool) {
	if card.Unverified {
		card.Group = GroupStale
		card.Reason = "This description has no verified match to the exported figure view. Check the export and update the description for this view before reviewing it."
		if card.NoImage != "" {
			card.Reason = "Review is unavailable until the exported picture can be verified."
		}
		if verdict == nil {
			card.Group = GroupUnjudged
			card.Reason = "The judges have not seen this item. " + card.Reason
		}
		return
	}
	// An answer to what stood here before is none to what stands here now (a caption whose words changed).
	if current {
		card.Answer = verdict.Author
	}
	if card.Kind == FigureCard && card.Answer == "" && !figdesc.HasText(card.Alt) {
		card.Group, card.NeedsText = GroupEscalate, true
		card.Reason = "No visible alternative. Edit the description or reject the draft."
		return
	}
	switch {
	case verdict == nil:
		card.Group, card.Reason = GroupUnjudged, "The judges have not seen this item: the AI review round did not cover it. Review it yourself."
		return
	case !current:
		card.Group, card.Reason = GroupStale, "The judges saw an older text or figure than this one, so their verdict does not apply here. "+
			"It needs judging again; until then review it yourself."
		return
	}
	card.Verdict, card.Reason, card.Proposed = verdict.Verdict, verdict.Reason, verdict.Proposed
	switch verdict.Verdict {
	case judgefile.Accept:
		card.Group, card.accept = GroupSample, true
	case judgefile.Revise:
		card.Group = GroupRevise
	default:
		card.Group = GroupEscalate
	}
}

// captionCards are a paper's colour-caption cards: the use_of_color gaps of its accessibility.json,
// and captions answered here before, keyed as decision 188 keys them.
func captionCards(index int, paper Paper, judged *judgefile.File) []*Card {
	figures, floats := []*figdesc.Figure{}, (*floatIndex)(nil)
	if paper.Doc != nil {
		figures, floats = figdesc.Figures(paper.Root, paper.Doc), newFloatIndex(paper.Doc)
	}
	cards := []*Card{}
	gaps := colourGaps(paper.Report)
	keys := captionKeys(gaps)
	for at, item := range gaps {
		key := keys[at]
		if key == "" {
			continue
		}
		sha, caption := text(item["sha256"]), text(item["text"])
		if place := text(item["caption"]); len(place) > len(caption) {
			caption = place
		}
		card := &Card{ID: cardID(index, CaptionCard, key), Paper: paper.Name, Kind: CaptionCard, Key: key, Caption: caption,
			paper: index, sha: sha}
		images, why := captionImages(paper, floats, figures, item)
		card.NoImage = why
		card.attachImages(paper.Output, images)
		verdict := judged.Captions[key]
		if number := judged.Captions[text(item["number"])]; verdict == nil && number != nil && number.SHA256 == sha {
			verdict = number
		}
		judge(card, verdict, verdict != nil && verdict.SHA256 == sha)
		card.Pool = poolName(CaptionCard, verdict, judged)
		cards = append(cards, card)
	}
	return cards
}

// captionName is how a caption begins: "Figure 1" of "Figure 1: The red line".
var captionName = regexp.MustCompile(`^\s*\p{L}+\.?[\s\x{a0}]+[A-Z0-9.]*[A-Z0-9]`)

// captionKeys are the keys of the captions' answers: a caption's label, else its number, else, where a figure and a table have the same
// number, its own name.
func captionKeys(gaps []map[string]any) []string {
	keys := make([]string, len(gaps))
	count := map[string]int{}
	for at, item := range gaps {
		keys[at] = text(item["label"])
		if keys[at] == "" {
			keys[at] = text(item["number"])
		}
		count[keys[at]]++
	}
	for at, item := range gaps {
		if name := strings.TrimSpace(captionName.FindString(text(item["text"]))); count[keys[at]] > 1 && text(item["label"]) == "" && name != "" {
			keys[at] = name
		}
	}
	return keys
}

// colourGaps are the use_of_color row's gap items of an accessibility report.
func colourGaps(report map[string]any) []map[string]any {
	rows, _ := report["structural"].([]any)
	for _, raw := range rows {
		row, _ := raw.(map[string]any)
		if text(row["check"]) != "use_of_color" {
			continue
		}
		items, _ := row["items"].([]any)
		gaps := make([]map[string]any, 0, len(items))
		for _, item := range items {
			if found, ok := item.(map[string]any); ok {
				gaps = append(gaps, found)
			}
		}
		return gaps
	}
	return nil
}

// figureViews groups the exported views by sidecar key.
func figureViews(paper Paper, sidecar *figdesc.Sidecar) map[string][]*figdesc.Figure {
	images := map[string][]*figdesc.Figure{}
	if paper.Doc == nil {
		return images
	}
	for _, figure := range sidecar.NameWholes(figdesc.Figures(paper.Root, paper.Doc)) {
		images[figure.Key] = append(images[figure.Key], figure)
	}
	return images
}

// The judge and draft can agree even when both refer to an older crop.
// Require the same placement evidence as the exporter before offering review.
func (c *Card) checkView(output string, entry *figdesc.Entry, views []*figdesc.Figure) {
	c.Unverified = len(views) == 0
	for _, view := range views {
		if view.MixedViews() || view.SHA256 == "" || !entry.Matches(view.Identity()) {
			c.Unverified = true
		}
	}
	c.attachImages(output, views)
}

func (c *Card) attachImages(output string, views []*figdesc.Figure) {
	for _, view := range views {
		file, ok := view.VerifiedDisplay(output)
		if !ok {
			c.Unverified = true
			c.files = nil
			c.NoImage = "A picture is missing or differs from the export. Convert again before reviewing it."
			return
		}
		c.files = append(c.files, reviewImage{path: file, digest: view.DisplaySHA256})
	}
}

func text(value any) string {
	found, _ := value.(string)
	return found
}

// poolName is the sample pool of a card: its kind and the judge pair of its verdict (the verdict's own judges, else
// the file's). Each pair's accepts are sampled apart, so the author's sample measures each pair's error rate on its
// own (decision 202: the first round used three pairs).
func poolName(kind string, verdict *judgefile.Verdict, file *judgefile.File) string {
	judges := ""
	if file != nil {
		judges = file.Models
	}
	if verdict != nil && verdict.Judges != "" {
		judges = verdict.Judges
	}
	return kind + " judged by " + judges
}
