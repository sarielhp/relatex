package reading

import (
	"testing"
)

// A class's own algorithm item (\refstepcounter{MYitem}\textbf{\theMYitem)}) records its counter's
// anchor: the label names the next paragraph of its context when that line prints "3)", after the
// algorithmic line number or not (papers5/1242 subalg, rule).
func TestCustomItemLabelNamesTheLinePrintingItsMarker(t *testing.T) {
	cases := map[string]struct {
		text string
		want int
	}{
		"a bare item":              {" 3) Based on Algorithm 2", 1},
		"after a line number":      {"15: 3) Update", 1},
		"a line numbered 3":        {"3: 1) Calculate", 0},
		"another item's marker":    {" 4) Based on Algorithm 2", 0},
		"the number inside a word": {"3)x", 0},
	}
	for name, test := range cases {
		line := textBlock("line", "paragraph", int64(99), test.text)
		line.Owner = int64(8348)
		e := testEvidence([]map[string]any{
			{"kind": "flow_candidate", "seq": int64(20), "entity": int64(99), "group": "paragraph", "owner": int64(8348)},
		}, []*Block{line})
		label := &LabelRecord{Name: "subalg", Counter: "MYitem", Number: "3", Anchor: "MYitem.1.3",
			Entity: int64(99), TargetEntity: int64(0), Seq: int64(10)}
		if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != test.want {
			t.Errorf("%s: item label targets %v, want %d blocks", name, got, test.want)
		}
	}
}

// A class's own list (siamltex's remunerate: items printing "1.") without hyperref records an empty
// anchor: the label still names the next paragraph of its context that opens with its marker, and never
// one that opens with another (1212.1200 cond:2pos).
func TestCustomItemLabelWithoutAnchorNamesTheLinePrintingItsMarker(t *testing.T) {
	for text, want := range map[string]int{" 1. Delta(P) is positive": 1, " 2. Delta(P) is zero": 0, "(i) Delta(P)": 0} {
		line := textBlock("line", "paragraph", int64(99), text)
		line.Owner = int64(8348)
		e := testEvidence([]map[string]any{
			{"kind": "flow_candidate", "seq": int64(20), "entity": int64(99), "group": "paragraph", "owner": int64(8348)},
		}, []*Block{line})
		label := &LabelRecord{Name: "cond:2pos", Counter: "muni", Number: "1", Anchor: "",
			Entity: int64(99), TargetEntity: int64(0), Seq: int64(10)}
		if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != want {
			t.Errorf("%q: label targets %v, want %d blocks", text, got, want)
		}
	}
}

// A class's own algorithm environment captions "Algorithm 1." under its MYalgorithmic counter, beside
// a "Stage 1:" line: the label names the caption whose name its counter holds (papers5/1242 alg1).
func TestCustomAlgorithmLabelNamesItsCaption(t *testing.T) {
	caption := textBlock("caption", "paragraph", int64(99), "Algorithm 1. Road-traffic-aware allocation")
	stage := textBlock("stage", "paragraph", int64(99), "Stage 1: Long-term allocation")
	e := testEvidence(nil, []*Block{caption, stage})
	label := &LabelRecord{Name: "alg1", Counter: "MYalgorithmic", Number: "1", Anchor: "MYalgorithmic.1",
		Entity: int64(99), TargetEntity: int64(0), Seq: int64(10)}
	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "caption" {
		t.Fatalf("algorithm label targets %v, want its caption", got)
	}
}
