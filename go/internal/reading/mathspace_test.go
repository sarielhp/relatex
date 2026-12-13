package reading

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/textstyle"
)

// A one-line caption is an hbox around formulas already captured: "of $d$ and $\alpha$" lost the
// space before each formula (folded_polygons Fig. 12). The box records it (math_space), and the
// formula's span gets it as a run of its own.
func TestRecordedSpaceBeforeACapturedFormula(t *testing.T) {
	e := newTestEvidence(t, []map[string]any{{"kind": "slot_fact", "type": "math_space", "owner": int64(7), "slot": int64(1), "space": " "}}, nil, nil)
	owner := &FlowCandidate{Owner: int64(7)}
	e.activeSlot = 1
	if got := e.spaceBeforeMath(&FlowItem{Space: ""}, owner); got != " " {
		t.Errorf("space before the captured formula = %q, want one space", got)
	}
	if got := e.spaceBeforeMath(&FlowItem{Space: ""}, &FlowCandidate{Owner: int64(8)}); got != "" {
		t.Errorf("another owner's formula got %q", got)
	}
	if got := e.spaceBeforeMath(&FlowItem{Space: " "}, owner); got != " " {
		t.Errorf("the item's own space is kept, got %q", got)
	}
}

// A text box an enclosing box reads again loses the space ahead of its glyph the same way a formula
// does: "OH \tablenotemark{b}" in a cell (papers5/1210) read "OHb". The cell walk records the space
// (math_space, keyed by the mark's own owner and slot) and the reading puts it before the mark's text;
// without the record the words stay joined, as a mark set solid prints.
func TestRecordedSpaceBeforeACapturedTextBox(t *testing.T) {
	reportText := func(recorded bool) string {
		records := []map[string]any{
			{"kind": "header", "protocol": "0.6", "adapter": "external", "extensions": []any{"external-math-0.1"}, "seq": int64(1)},
			{"kind": "font", "type": "declared", "font": int64(15), "style": map[string]any{"font_name": "LMRoman10-Regular", "size_sp": int64(655360)}, "seq": int64(2)},
			{"kind": "font", "type": "source", "font": int64(15), "font_name": "LMRoman10-Regular", "size_sp": int64(655360), "seq": int64(3)},
			{"kind": "font", "type": "declared", "font": int64(26), "style": map[string]any{"font_name": "LMRoman7-Regular", "size_sp": int64(458752)}, "seq": int64(4)},
			{"kind": "font", "type": "source", "font": int64(26), "font_name": "LMRoman7-Regular", "size_sp": int64(458752), "seq": int64(5)},
			{"kind": "flow_candidate", "owner": int64(5), "group": "hbox", "role": "paragraph", "entity": int64(0), "seq": int64(6),
				"items": []any{map[string]any{"type": "text", "text": "b", "space": "", "style": int64(26), "table": int64(1), "table_cell": int64(1)}}},
			{"kind": "flow_candidate", "owner": int64(6), "group": "align_set", "role": "paragraph", "entity": int64(0), "seq": int64(7),
				"items": []any{map[string]any{"type": "text", "text": "OH", "space": "", "style": int64(15), "table": int64(1), "table_cell": int64(1)}}},
			{"kind": "flow_occurrence", "owner": int64(6), "first": int64(1), "last": int64(1), "page": int64(1), "seq": int64(8)},
			{"kind": "flow_occurrence", "owner": int64(5), "first": int64(1), "last": int64(1), "page": int64(1), "seq": int64(9)},
		}
		seq := int64(10)
		if recorded {
			records = append(records, map[string]any{"kind": "slot_fact", "type": "math_space", "owner": int64(5), "slot": int64(1), "space": " ", "seq": seq})
			seq++
		}
		records = append(records, map[string]any{"kind": "end", "seq": seq, "pages": int64(1)})
		e := testEvidence(records, nil).Retain(&MathRetention{Status: "verified"})
		e.initDiagnostics(e.input.Diagnostics)
		e.textStyles = testCatalog(textstyle.Catalog{
			15: {"font_id": int64(15), "family": "lmr", "series": "m", "shape": "n", "generic": "serif", "size_sp": int64(655360)},
			26: {"font_id": int64(26), "family": "lmr", "series": "m", "shape": "n", "generic": "serif", "size_sp": int64(458752)},
		})
		e.pages = &pageEvidence{input: e.input}
		report, err := e.Report()
		if err != nil {
			t.Fatal(err)
		}
		var text strings.Builder
		for _, block := range report.Blocks {
			for _, span := range block.Content {
				text.WriteString(span.Text)
			}
		}
		return text.String()
	}
	if got := reportText(true); got != "OH b" {
		t.Errorf("with the recorded space the cell reads %q, want %q", got, "OH b")
	}
	if got := reportText(false); got != "OHb" {
		t.Errorf("without it the mark stays solid: %q, want %q", got, "OHb")
	}
}
