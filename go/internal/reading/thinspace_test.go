package reading

import "testing"

// These are the two units, font and kern widths from the abstract of papers/0210.
func thinTextItems(text string) []any {
	items := make([]any, 0, len(text))
	for _, char := range text {
		items = append(items, map[string]any{"type": "text", "style": int64(16), "space": "", "text": string(char)})
	}
	return items
}

func thinKern(owner, slot, width int64) map[string]any {
	return map[string]any{"kind": "slot_fact", "type": "kern", "owner": owner, "slot": slot, "width": width}
}

func thinRecords(items []any, extra ...map[string]any) []map[string]any {
	const font = int64(16)
	style := map[string]any{"source": "nfss-font-id", "font_id": font, "font_name": "LMRoman9-Regular",
		"generic": "serif", "size_sp": int64(589824), "encoding": "TU", "shape": "n", "family": "lmr", "series": "m"}
	records := []map[string]any{
		{"kind": "header", "protocol": "0.6", "adapter": "external", "extensions": []any{"text-style-0.1"}},
		{"kind": "font", "type": "declared", "seq": int64(5), "source": "nfss-selectfont", "font": font, "style": style},
		{"kind": "font", "type": "source", "font": font, "parameters": map[string]any{"quad": int64(589824)}},
	}
	records = append(records, extra...)
	return append(records, map[string]any{"kind": "flow_candidate", "seq": int64(16), "owner": int64(4), "items": items})
}

func thinCandidateSlots(t *testing.T, records []map[string]any) map[KernSlot]int64 {
	t.Helper()
	input, err := DecodeStream(records)
	if err != nil {
		t.Fatal(err)
	}
	slots := map[KernSlot]int64{}
	for key, candidate := range input.ThinSpaces {
		slots[key] = candidate.Width
	}
	return slots
}

func TestReadingKeepsAnObservedThinSpace(t *testing.T) {
	records := thinRecords(thinTextItems("1.5K–110K."),
		thinKern(4, 3, 98307), thinKern(4, 8, 98307), // after each final digit, before K
		thinKern(4, 1, 98306),                        // just under the exact width
		thinKern(4, 4, 98307), thinKern(4, 4, 98307), // a compound move
		thinKern(5, 6, 98307), // the slot of another owner
	)
	input, err := DecodeStream(records)
	if err != nil {
		t.Fatal(err)
	}
	want := map[KernSlot]int64{{Owner: 4, Slot: 3}: 98307, {Owner: 4, Slot: 8}: 98307}
	if len(input.ThinSpaces) != len(want) {
		t.Fatalf("thin spaces: %+v, want %+v", input.ThinSpaces, want)
	}
	for key, candidate := range input.ThinSpaces {
		if want[key] != candidate.Width {
			t.Fatalf("unexpected candidate at %+v, width %d", key, candidate.Width)
		}
		candidate.Keep()
	}
	e := &Evidence{textStyles: input.styles}
	block := &Block{}
	for _, item := range input.FlowCandidates[0].Items {
		requireReadingSuccess(t, e.appendText(block, item, spanPaint{}, nil))
	}
	if len(block.Content) != 1 || block.Content[0].Text != "1.5\u2009K–110\u2009K." {
		t.Fatalf("reading spans: %+v", encodeBlocksSlice([]*Block{block})[0]["content"])
	}
}

func TestReadingThinSpaceNeedsAnExactTextKern(t *testing.T) {
	cases := []struct {
		name    string
		width   int64
		items   []any
		group   string
		role    string
		kernFor int64
	}{
		{"an ordinary font kern", 3000, thinTextItems("AV"), "", "", 4},
		{"a zero kern", 0, thinTextItems("AV"), "", "", 4},
		{"a negative kern", -98307, thinTextItems("AV"), "", "", 4},
		{"a large word space", 196608, thinTextItems("AV"), "", "", 4},
		{"a math flow", 98307, thinTextItems("AV"), "math", "", 4},
		{"a code role", 98307, thinTextItems("AV"), "", "code", 4},
		{"another owner", 98307, thinTextItems("AV"), "", "", 5},
		{"a space already printed", 98307, []any{
			map[string]any{"type": "text", "style": int64(16), "space": "", "text": "1"},
			map[string]any{"type": "text", "style": int64(16), "space": " ", "text": "5"},
		}, "", "", 4},
		{"a non-text neighbour", 98307, []any{
			map[string]any{"type": "text", "style": int64(16), "space": "", "text": "1"},
			map[string]any{"type": "math", "space": "", "text": "5"},
		}, "", "", 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			records := thinRecords(tc.items, thinKern(tc.kernFor, 2, tc.width))
			candidate := inputFlowCandidate(t, records, tc.group, tc.role)
			if candidate == nil {
				t.Fatal("flow candidate missing")
			}
			if slots := thinCandidateSlots(t, records); len(slots) != 0 {
				t.Fatalf("thin spaces: %+v, want none", slots)
			}
		})
	}
}

func TestReadingThinSpaceUsesThePrecedingItemFont(t *testing.T) {
	items := []any{
		map[string]any{"type": "text", "style": int64(15), "space": "", "text": "1"},
		map[string]any{"type": "text", "style": int64(16), "space": "", "text": "K"},
	}
	records := thinRecords(items, thinKern(4, 1, 98307))
	// A 10pt quad (655360 sp) makes its own thin space (109230 sp), not the 9pt one.
	style := map[string]any{"source": "nfss-font-id", "font_id": int64(15), "font_name": "LMRoman10-Regular",
		"generic": "serif", "size_sp": int64(655360), "encoding": "TU", "shape": "n", "family": "lmr", "series": "m"}
	records = append(records,
		map[string]any{"kind": "font", "type": "declared", "seq": int64(6), "source": "nfss-selectfont", "font": int64(15), "style": style},
		map[string]any{"kind": "font", "type": "source", "font": int64(15), "parameters": map[string]any{"quad": int64(655360)}})
	if slots := thinCandidateSlots(t, records); len(slots) != 0 {
		t.Fatalf("thin spaces: %+v, want none", slots)
	}
}

func inputFlowCandidate(t *testing.T, records []map[string]any, group, role string) *FlowCandidate {
	t.Helper()
	if group != "" || role != "" {
		last := records[len(records)-1]
		last["group"], last["role"] = group, role
	}
	input, err := DecodeStream(records)
	if err != nil {
		t.Fatal(err)
	}
	if len(input.FlowCandidates) != 1 {
		t.Fatalf("flow candidates: %d, want 1", len(input.FlowCandidates))
	}
	return input.FlowCandidates[0]
}

// TeX cuts off the part of a width below 1 sp, and amsmath's \, is a little wider than LaTeX's \thinspace.
func TestThinSpaceHasTheWidthOfTeX(t *testing.T) {
	for _, row := range []struct {
		name        string
		width, quad int64
		want        bool
	}{
		{"LaTeX at 10 pt", 109230, 655360, true},
		{"amsmath at 10 pt", 109250, 655360, true},
		{"LaTeX at 11 pt", 119606, 717619, true},
		{"amsmath at 11 pt", 119628, 717619, true},
		{"rounded up", 119607, 717619, false},
		{"between the two", 109240, 655360, false},
		{"one point", 65536, 655360, false},
		{"no quad", 0, 0, false},
	} {
		if got := spaceOf(thinSpaceFractions, row.width, row.quad); got != row.want {
			t.Errorf("%s: spaceOf(thin, %d, %d) = %v, want %v", row.name, row.width, row.quad, got, row.want)
		}
	}
}

// The kerns \: and \; leave in a text part two words as a space does (papers2/0433); a kern close to one does not.
func TestReadingKeepsAWiderSpaceAsAWordSpace(t *testing.T) {
	for _, row := range []struct {
		name  string
		width int64
		want  string
	}{
		{"\\;", 163791, " "},
		{"\\:", 131058, " "},
		{"\\,", 98307, "\u2009"},
		{"a kern of 2.5pt", 163840, ""},
	} {
		input, err := DecodeStream(thinRecords(thinTextItems("AV"), thinKern(4, 1, row.width)))
		requireReadingSuccess(t, err)
		for _, candidate := range input.ThinSpaces {
			candidate.Keep()
		}
		if got := input.FlowCandidates[0].Items[1].Space; got != row.want {
			t.Errorf("%s: space %q, want %q", row.name, got, row.want)
		}
	}
}

// The heading of the abstract in the class cas-dc is A\,B\,S\,T\,R\,A\,C\,T: one word, not eight.
func TestReadingKeepsAWordSetWideWhole(t *testing.T) {
	kerns := func(slots ...int64) (found []map[string]any) {
		for _, slot := range slots {
			found = append(found, thinKern(4, slot, 98307))
		}
		return found
	}
	for _, test := range []struct {
		text  string
		slots []int64
		want  int
	}{
		{"ABSTRACT", []int64{1, 2, 3, 4, 5, 6, 7}, 0},
		{"ABC", []int64{1, 2}, 2},               // too short for a word
		{"1234", []int64{1, 2, 3}, 3},           // digits
		{"AB5CD", []int64{1, 2, 3, 4}, 4},       // not letters only
		{"ABSTx5kg", []int64{1, 2, 3, 6}, 1},    // the word, then "5 kg"
		{"ABSTRACT", []int64{1, 2, 3, 5, 6}, 2}, // "RAC" is three letters
	} {
		if found := thinCandidateSlots(t, thinRecords(thinTextItems(test.text), kerns(test.slots...)...)); len(found) != test.want {
			t.Errorf("%s with thin spaces at %v: %v, want %d", test.text, test.slots, found, test.want)
		}
	}
}
