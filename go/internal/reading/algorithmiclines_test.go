package reading

import (
	"testing"
)

// A \label on an algorithmic line outside a float records the line number with no item context:
// it names the nearest paragraph opening with "N:", and none when two lines tie.
func TestAlgorithmicLineLabelNamesItsLine(t *testing.T) {
	line := func(id string, owner int64, text string) *Block {
		block := textBlock(id, "paragraph", int64(0), text)
		block.Owner = owner
		return block
	}
	row := func(owner, seq int64, text string) map[string]any {
		return map[string]any{"kind": "flow_candidate", "group": "paragraph", "owner": owner, "seq": seq, "entity": int64(0),
			"items": []any{map[string]any{"type": "text", "text": text, "space": ""}}}
	}
	label := &LabelRecord{Name: "l:b", Counter: "ALC@unique", Number: "2", HasNumber: true, Anchor: "ALC@unique.5",
		Entity: int64(0), TargetEntity: int64(0), Seq: int64(50)}
	cases := map[string]struct {
		rows []map[string]any
		want []string
	}{
		"the nearest line":  {[]map[string]any{row(1, 10, "2:"), row(2, 52, "2:"), row(3, 51, "3:")}, []string{"b2"}},
		"two equal lines":   {[]map[string]any{row(1, 48, "2:"), row(2, 52, "2:")}, []string{}},
		"another line only": {[]map[string]any{row(3, 51, "3:")}, []string{}},
	}
	for name, test := range cases {
		e := testEvidence(test.rows, []*Block{line("b1", 1, "2: x"), line("b2", 2, "2: if"), line("b3", 3, "3: y")})
		got := blockIDs(testTargetBlocks(t, e, label))
		if len(got) != len(test.want) || len(got) == 1 && got[0] != test.want[0] {
			t.Errorf("%s: label targets %v, want %v", name, got, test.want)
		}
	}
}
