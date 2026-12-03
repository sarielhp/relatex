package reading

import (
	"testing"
)

func captionContext(entity, float, seq int64) map[string]any {
	return map[string]any{"kind": "caption", "type": "context", "entity": entity, "float": float, "numbered": true, "seq": seq}
}

func TestFloatCaptionEntity(t *testing.T) {
	e := testEvidence([]map[string]any{captionContext(2, 1, 12), captionContext(4, 3, 35)}, nil)
	subfigure := func(float, target, seq int64, counter string) *LabelRecord {
		return &LabelRecord{Counter: counter, Entity: float, TargetEntity: target, Seq: seq}
	}
	cases := map[string]struct {
		label *LabelRecord
		want  int64
	}{
		"a subfigure label before its caption names its own float's caption": {subfigure(3, 2, 21, "subfigure"), 4},
		"a subfigure label after its caption keeps it":                       {subfigure(3, 4, 40, "subfigure"), 4},
		"a subfigure label recording its own float names its caption":        {subfigure(3, 3, 21, "subfigure"), 4},
		"a figure label keeps its target":                                    {subfigure(3, 2, 21, "figure"), 2},
		"no caption follows in the float":                                    {subfigure(5, 2, 50, "subfigure"), 2},
	}
	for name, test := range cases {
		if got := e.floatCaptionEntity(test.label, test.label.TargetEntity); !equalValues(got, test.want) {
			t.Errorf("%s: entity %v, want %d", name, got, test.want)
		}
	}
}

func TestBoxedCaptionLabelNamesTheCaptionBlock(t *testing.T) {
	picture := textBlock("paragraph", "paragraph", int64(5), "")
	caption := textBlock("paragraph", "paragraph", int64(6), "Figure 3. A wrapped figure.")
	e := testEvidence([]map[string]any{captionContext(6, 5, 12)}, []*Block{picture, caption})
	label := &LabelRecord{Name: "fig:wrap", Number: "3", Entity: int64(5), TargetEntity: int64(6), Seq: int64(13)}
	got := e.boxedCaptionBlocks(label)
	if len(got) != 1 || !equalValues(got[0].Entity, int64(6)) {
		t.Errorf("caption blocks %v, want the block of entity 6", got)
	}
}

func TestSubfigureLabelSkipsTheFloatsOwnCaption(t *testing.T) {
	caption := textBlock("b1", "paragraph", int64(15), "Figure 1.", " projection of copper.")
	ctx := captionContext(15, 14, 520)
	ctx["category"] = "figure"
	e := testEvidence([]map[string]any{ctx}, []*Block{caption})
	label := &LabelRecord{Counter: "subfigure", Number: "1(a)", Entity: int64(14), Seq: int64(493)}
	if got := e.followingCaptionBlocks(label); len(got) != 0 {
		t.Errorf("subfigure label named the float's own caption: %v", got)
	}
	label.Counter = "figure"
	if got := e.followingCaptionBlocks(label); len(got) != 1 {
		t.Errorf("figure label lost the following caption: %v", got)
	}
}

func TestInlineMathInAnHboxJoinsTheHboxBlock(t *testing.T) {
	host := &FlowCandidate{Owner: int64(184), Group: "hbox", Entity: int64(15), Items: []*FlowItem{{}, {}, {}}}
	math := &FlowCandidate{Owner: int64(183), Group: "math", Entity: int64(15)}
	caption := textBlock("b1", "paragraph", int64(15), "Figure 1.")
	e := testEvidence(nil, nil)
	e.lastBlocks[partition{}] = caption
	e.lastKeys[partition{}] = blockKey{int64(184), 0}
	e.owners.Set(int64(184), host)
	e.ownerProgress.Set(int64(184), 1)
	if got := e.inlineMathBlock(math, int64(1)); got.ID != "b1" {
		t.Errorf("math block %v, want the hbox block b1", got)
	}
}

func TestPictureOnlyTargetFallsToBoxedCaption(t *testing.T) {
	picture := &Block{Entity: int64(6), Type: "paragraph", Content: []*Span{{Type: "image"}}}
	caption := textBlock("paragraph", "paragraph", int64(5), "Figure 3. A wrapped figure.")
	e := testEvidence([]map[string]any{captionContext(6, 5, 12)}, []*Block{picture, caption})
	label := &LabelRecord{Name: "fig:wrap", Number: "3", Counter: "figure", Entity: int64(5), TargetEntity: int64(6), Seq: int64(13)}
	got := testTargetBlocks(t, e, label)
	if len(got) != 1 || !equalValues(got[0].Entity, int64(5)) {
		t.Errorf("target blocks %v, want the caption block of entity 5", got)
	}
}

// A formula that ends a one-line caption ("inside $S_j$") joins the caption's block: the box has no
// text left to read, but it recorded the formula (math_space), so the formula is its own.
func TestFormulaEndingAnHboxJoinsTheHboxBlock(t *testing.T) {
	host := &FlowCandidate{Owner: int64(184), Group: "hbox", Entity: int64(15), Items: []*FlowItem{{}, {}, {}}}
	math := &FlowCandidate{Owner: int64(190), Group: "math", Entity: int64(15)}
	caption := textBlock("b1", "paragraph", int64(15), "Figure 1.")
	e := testEvidence(nil, nil)
	e.lastBlocks[partition{}] = caption
	e.lastKeys[partition{}] = blockKey{int64(184), 0}
	e.mathSpace[ruleKey{int64(190), int64(1)}] = ""
	e.activeSlot = 1
	e.owners.Set(int64(184), host)
	e.ownerProgress.Set(int64(184), 3)
	if got := e.inlineMathBlock(math, int64(1)); got.ID != "b1" {
		t.Errorf("math block %v, want the hbox block b1", got)
	}
	delete(e.mathSpace, ruleKey{int64(190), int64(1)})
	if e.insideReadAgainBox(math) {
		t.Errorf("a formula the box never recorded is inside the finished box")
	}
}

func TestSubsectionLabelBeforeACaptionKeepsItsHeading(t *testing.T) {
	e := testEvidence([]map[string]any{captionContext(2, 1, 12)}, nil)
	label := &LabelRecord{Counter: "subsection", Entity: int64(1), TargetEntity: int64(9), Seq: int64(5)}
	if got := e.floatCaptionEntity(label, label.TargetEntity); !equalValues(got, int64(9)) {
		t.Errorf("a subsection label names entity %v, want its heading 9", got)
	}
}
