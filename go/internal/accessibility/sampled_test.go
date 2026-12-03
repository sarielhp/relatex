package accessibility

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A draft closed as reviewed by AI and sampled by the author is no gap of image_drafts_reviewed, and
// the row counts it apart (decision 202); an unreviewed draft stays a gap.
func TestSampledDraftsCloseTheRowAndAreCounted(t *testing.T) {
	text := func(value string) *string { return &value }
	images := []placedSpan{
		{span: &paperdoc.Span{ID: text("a"), Alt: text("A circle."), AltProvenance: text("sampled")}},
		{span: &paperdoc.Span{ID: text("b"), Alt: text("A square."), AltProvenance: text("reviewed")}},
	}
	row := structuralRowMap(draftRow(images))
	if row["status"] != "pass" || row["count"] != int64(0) || row["sampled"] != int64(1) {
		t.Fatalf("row = %v", row)
	}
	images = append(images, placedSpan{span: &paperdoc.Span{ID: text("c"), Alt: text("A dot."), AltProvenance: text("model")}})
	if row := structuralRowMap(draftRow(images)); row["status"] != "gap" || row["count"] != int64(1) {
		t.Errorf("an unreviewed draft is no gap: %v", row)
	}
}
