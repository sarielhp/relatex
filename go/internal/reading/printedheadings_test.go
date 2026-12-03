package reading

import (
	"testing"
)

// Since the heading-number switch the printed number is used; where the heading's text is read to open with another
// number, the shadow lists the disagreement, which the reconcile stage reports as collector.printed_heading_number.
// An unread number (the expression reads none) and an unnumbered heading are no disagreement.
func TestHeadingNumberDisagreementIsListed(t *testing.T) {
	records := factStream("heading_number",
		map[string]any{"entity": int64(2), "printed": printedField("1.")},
		map[string]any{"entity": int64(3), "printed": printedField("2")},
		map[string]any{"entity": int64(4), "printed": printedField("§5")},
		map[string]any{"entity": int64(5), "printed": map[string]any{"unobserved": "unnumbered"}},
	)
	blocks := []map[string]any{entityBlock(2, "1. Introduction"), entityBlock(3, "3 Results"), entityBlock(4, "§5 Notes"),
		entityBlock(5, "4 Typed by hand")}
	shadow, ok := headingShadowFromRecords(records, blocks, testChapterNumber)
	if !ok || shadow.Agree != 1 || shadow.Disagree != 1 || shadow.Unread != 1 {
		t.Fatalf("shadow %+v (%s)", shadow.Shadow, shadow.Message())
	}
	want := Disagreement{What: "heading 3", Derived: "3", Printed: "2"}
	if len(shadow.Disagreements) != 1 || shadow.Disagreements[0] != want {
		t.Errorf("disagreements %+v, want %+v", shadow.Disagreements, want)
	}
}
