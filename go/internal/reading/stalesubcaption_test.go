package reading

import (
	"testing"
)

// papers4/1538: acronym's first \acs{NLP} in subfigure (b)'s drawing writes sub@acro:NLP with subfigure (a)'s
// letter, its \phantomsection's counter and anchor, and the section heading as its target: it is read as caption
// (a)'s label, the one object printing "a". A sub@ label of a subfigure counter, one whose letter no earlier
// subcaption of its float set, and one outside a float are left as recorded.
func TestStaleSubcaptionLabelNamesTheCaptionPrintingItsLetter(t *testing.T) {
	captionA := map[string]any{"kind": "label", "name": "sub@fig:lexicon", "counter": "subfigure", "number": "a", "entity": int64(11),
		"target_entity": int64(12), "title": "The lexicon project", "seq": int64(363), "anchor": "figure.caption.11"}
	e := testEvidence([]map[string]any{
		captionContext(12, 11, 353), captionA,
		{"kind": "label", "name": "sub@acro:NLP", "seq": int64(369)},
	}, nil)
	stale := &LabelRecord{Name: "sub@acro:NLP", Counter: "section", Number: "a", Entity: int64(11),
		TargetEntity: int64(3), Title: "Background", HasTitle: true, Anchor: "section*.14", Seq: int64(369)}
	got := e.staleSubcaptionLabel(stale)
	if !equalValues(got.TargetEntity, int64(12)) || got.Counter != "subfigure" || got.Title != "The lexicon project" {
		t.Fatalf("stale subcaption label read as %+v", got)
	}
	if got.Anchor != "section*.14" || got.Number != "a" || got.Name != "sub@acro:NLP" {
		t.Errorf("the label's own name, number and anchor changed: %+v", got)
	}
	copyWith := func(fn func(*LabelRecord)) *LabelRecord {
		cp := *stale
		fn(&cp)
		return &cp
	}
	unchanged := map[string]*LabelRecord{
		"another letter":     copyWith(func(l *LabelRecord) { l.Number = "b" }),
		"a subfigure label":  copyWith(func(l *LabelRecord) { l.Counter = "subfigure" }),
		"outside a float":    copyWith(func(l *LabelRecord) { l.Entity = int64(5) }),
		"not a sub@ label":   copyWith(func(l *LabelRecord) { l.Name = "acro:NLP" }),
		"before any caption": copyWith(func(l *LabelRecord) { l.Seq = int64(360) }),
	}
	for name, label := range unchanged {
		if got := e.staleSubcaptionLabel(label); !equalValues(got.TargetEntity, int64(3)) {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
}
