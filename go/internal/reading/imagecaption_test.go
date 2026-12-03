package reading

import "testing"

// aipproc sets a figure's picture and its caption in one paragraph: the caption line opens after the
// picture, and the label names that paragraph (papers3/0852).
func TestFigureLabelNamesACaptionOpeningAfterItsPicture(t *testing.T) {
	figure := &Block{ID: "figure", Type: "paragraph", Entity: int64(6), Content: []*Span{
		{Type: "image"}, {Type: "text", Text: " FIGURE 1. Luminosity function", HasText: true}}}
	e := testEvidence(nil, []*Block{figure})
	label := &LabelRecord{Name: "FigLF", Counter: "figure", Number: "1", Anchor: "figure.1",
		Entity: int64(6), TargetEntity: int64(0), Seq: int64(10)}

	if got := blockIDs(testTargetBlocks(t, e, label)); len(got) != 1 || got[0] != "figure" {
		t.Fatalf("figure label targets %v, want the picture's caption paragraph", got)
	}
}
