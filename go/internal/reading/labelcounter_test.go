package reading

import "testing"

// The counter a label's number is printed from stands before the one in force: algpseudocode's lines leave the algorithm's
// in force, amsmath's rows the section's.
func TestNumberCounter(t *testing.T) {
	record := func(counter, tex string) *LabelRecord {
		return &LabelRecord{Counter: counter, Printed: &PrintedValue{Raw: map[string]any{"tex": tex}}}
	}
	for _, row := range []struct {
		label *LabelRecord
		want  string
	}{
		{record("algorithm", `\theALG@line `), "ALG@line"}, {record("section", `\p@equation \theequation `), "equation"},
		{record("figure", "3"), "figure"}, {&LabelRecord{Counter: "table"}, "table"}, {nil, ""},
	} {
		if got := numberCounter(row.label); got != row.want {
			t.Errorf("%+v: %q, want %q", row.label, got, row.want)
		}
	}
}
