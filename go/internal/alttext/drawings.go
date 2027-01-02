package alttext

import (
	"github.com/sarielhp/relatex/internal/figdesc"
)

// DrawingModel is the model name of a draft that no model wrote: the drawing is described from what TeX said of it.
const DrawingModel = "relatex (no AI)"

// Drawer describes a figure that TeX explained; an error says why it cannot.
type Drawer func(figure *figdesc.Figure) (Description, error)

// RunDrawings drafts the figures that d.Drawings describes, and no others: each gets its words as a draft for review, and every
// other figure is reported with the reason.
func (d *Drafter) RunDrawings(document map[string]any, sidecar *figdesc.Sidecar) (Outcome, error) {
	outcome := Outcome{}
	sent := 0
	figures := sidecar.NameWholes(figdesc.Figures(d.Root, document))
	ambiguous := sidecar.LegacyCropDrafts(figures)
	for _, figure := range figures {
		entry, identity := sidecar.Entries[figure.Key], figure.Identity()
		if d.preexisting(figure, entry, &outcome) {
			continue
		}
		if other := sidecar.BySHA(identity, figure.Key, ambiguous); other != nil && !d.Redraft {
			if err := d.reuseDraft(sidecar, figure, other, &outcome); err != nil {
				return outcome, err
			}
			continue
		}
		words, err := d.Drawings(figure)
		if err != nil {
			reason := err.Error()
			outcome.Undescribed = append(outcome.Undescribed, map[string]any{"figure": figure.Key, "reason": reason})
			d.notify(figure.Key, "not described: "+reason)
			continue
		}
		if d.Limit > 0 && sent >= d.Limit {
			outcome.Waiting = append(outcome.Waiting, figure.Key)
			continue
		}
		sent++
		tooLong, err := d.draftDrawing(sidecar, figure, identity, words)
		if err != nil {
			return outcome, err
		}
		if tooLong {
			outcome.TooLong = append(outcome.TooLong, figure.Key)
		}
		outcome.Drafted = append(outcome.Drafted, figure.Key)
		d.notify(figure.Key, "described: "+words.Alt)
	}
	return outcome, nil
}

// draftDrawing writes a drawing's words into sidecar as a draft for review, and reports whether
// they are over the length limits.
func (d *Drafter) draftDrawing(sidecar *figdesc.Sidecar, figure *figdesc.Figure, identity string, words Description) (bool, error) {
	draft := figdesc.Entry{Key: figure.Key, Alt: words.Alt, Long: words.Long, Details: words.Details, Model: DrawingModel,
		SHA256: identity, Drafted: d.Today, Covers: figure.Whole()}
	return words.TooLong(), d.save(sidecar, draft)
}

// drawFirst drafts a figure from what TeX said of it, when that is asked for: such a figure is not sent to the describer.
func (d *Drafter) drawFirst(figure *figdesc.Figure, sidecar *figdesc.Sidecar, identity string, outcome *Outcome) (bool, error) {
	if d.Drawings == nil {
		return false, nil
	}
	words, err := d.Drawings(figure)
	if err != nil {
		return false, nil
	}
	tooLong, err := d.draftDrawing(sidecar, figure, identity, words)
	if err != nil {
		return false, err
	}
	if tooLong {
		outcome.TooLong = append(outcome.TooLong, figure.Key)
	}
	outcome.Drafted = append(outcome.Drafted, figure.Key)
	d.notify(figure.Key, "described: "+words.Alt)
	return true, nil
}
