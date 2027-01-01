package cli

import (
	"maps"
	"os"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/alttext"
	"github.com/sarielhp/relatex/internal/figdesc"
)

// Read the selected product once for decisions tied to a picture or a bulk review.
// Handwritten descriptions and hashless sidecars can still be edited offline.
type altReviewProduct struct {
	root, directory, output string
	figures                 map[string]*figdesc.Figure
}

func (p *altReviewProduct) figure(key string) *figdesc.Figure {
	if p.figures == nil {
		place := newAltPlace(p.root, []string{p.directory}, p.output)
		p.output = place.output
		p.figures = make(map[string]*figdesc.Figure)
		for _, figure := range place.sidecar().NameWholes(figdesc.Figures(p.root, place.document())) {
			if _, exists := p.figures[figure.Key]; exists {
				p.figures[figure.Key] = nil
				continue
			}
			p.figures[figure.Key] = figure
		}
	}
	return p.figures[key]
}

// A stale model draft is withheld by the exporter. Changing its provenance
// without checking the picture would put that text back into the next export.
func (p *altReviewProduct) refusal(key string, entry *figdesc.Entry, decision *figdesc.Decision) string {
	bound := entry != nil && entry.SHA256 != ""
	if !bound && (decision == nil || decision.SHA256 == "" && decision.ReviewID == "") {
		return ""
	}
	figure := p.figure(key)
	if figure == nil {
		return "no unique figure in this export. Run relatex alt review again"
	}
	if figure.MixedViews() {
		return "different views share this key. Give each use its own alternative in the LaTeX source and convert again"
	}
	identity := figure.Identity()
	if decision != nil && (decision.SHA256 == "" || decision.SHA256 != identity) {
		return "the saved review does not match this picture. Run relatex alt review again"
	}
	if decision != nil && decision.ReviewID != "" && decision.ReviewID != alttext.ReviewID(figure, entry) {
		return "the picture, context or saved description changed. Run relatex alt review again"
	}
	if bound && !entry.Matches(identity) {
		return "the recorded picture or view is uncertain. Check this figure in relatex alt review"
	}
	if _, ok := figure.VerifiedDisplay(p.output); !ok {
		return "the display file is missing or changed. Convert again before review"
	}
	return ""
}

// A draft hidden by source text was not shown for review. Promoting it
// would let it override a source macro or derived description on export.
// Keep named acceptance explicit and old hashless sidecars usable offline.
func (p *altReviewProduct) acceptRefusal(key string, entry *figdesc.Entry, all bool) string {
	if !figdesc.HasText(entry.Alt) {
		return "no alt text to accept. Write a description in relatex alt review"
	}
	if reason := p.refusal(key, entry, nil); reason != "" || !all {
		return reason
	}
	if p.figures == nil && p.output == "" {
		place := newAltPlace(p.root, []string{p.directory}, "")
		if _, err := os.Stat(filepath.Join(place.output, "document.json.gz")); os.IsNotExist(err) {
			return ""
		}
		p.output = place.output
	}
	figure := p.figure(key)
	if figure == nil || figure.MixedViews() {
		return "no unique picture for this draft. Check the figure in relatex alt review"
	}
	if figure.DecisionUse().UsesSourceText(entry) {
		return "the review shows the source or inferred description. Check the hidden draft in " + figdesc.FileName + " before accepting it by name"
	}
	return ""
}

func (p *altReviewProduct) importDecisions(sidecar *figdesc.Sidecar, decisions []figdesc.Decision) (figdesc.Outcome, error) {
	current := make([]figdesc.Decision, 0, len(decisions))
	refused := map[string]string{}
	for i := range decisions {
		decision := &decisions[i]
		if reason := p.refusal(decision.Key, sidecar.Entries[decision.Key], decision); reason != "" {
			refused[decision.Key] = reason
			continue
		}
		current = append(current, *decision)
	}
	outcome, err := sidecar.Import(current, today())
	maps.Copy(outcome.Refused, refused)
	return outcome, err
}
