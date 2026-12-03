package reading

import (
	"github.com/sarielhp/relatex/internal/canonjson"
	"testing"

	"github.com/sarielhp/relatex/internal/textstyle"
)

// \texttt{repeat} \texttt{repeat} (papers4/0919): the roman space between two typewriter words is a
// run of its own in the roman font, so the two typewriter runs stay apart (decided 2026-11-09). A
// space of the words' own font keeps the words in one run.
func TestForeignSpaceIsARunOfItsOwn(t *testing.T) {
	roman := map[string]any{"font_id": int64(1), "family": "lmr", "series": "m", "shape": "n", "generic": "serif"}
	mono := map[string]any{"font_id": int64(2), "family": "lmtt", "series": "m", "shape": "n", "generic": "monospace"}
	e := &Evidence{textStyles: testCatalog(textstyle.Catalog{1: roman, 2: mono})}
	block := &Block{}
	requireReadingSuccess(t, e.appendText(block, &FlowItem{Text: "repeat", HasText: true, Space: "", HasSpace: true, Style: int64(2), HasStyle: true}, spanPaint{}, nil))
	requireReadingSuccess(t, e.appendText(block, &FlowItem{Text: "repeat", HasText: true, Space: " ", HasSpace: true, Style: int64(2), HasStyle: true, SpaceStyle: int64(1), HasSpaceStyle: true}, spanPaint{}, nil))
	requireReadingSuccess(t, e.appendText(block, &FlowItem{Text: "again", HasText: true, Space: " ", HasSpace: true, Style: int64(2), HasStyle: true}, spanPaint{}, nil))
	want := []struct {
		text  string
		style map[string]any
	}{{"repeat", mono}, {" ", roman}, {"repeat again", mono}}
	if len(block.Content) != len(want) {
		t.Fatalf("spans = %v", block.Content)
	}
	for index, expected := range want {
		span := block.Content[index]
		if span.Text != expected.text || span.Style == nil || !canonjson.Equal(span.Style.record(), expected.style) {
			t.Errorf("span %d = %+v, want %q in %v", index, span, expected.text, expected.style)
		}
	}
}
