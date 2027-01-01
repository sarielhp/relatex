package papersource

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// behindText is what the lines still hold, "|" between them, after the words behind the code are taken out. Each line has a
// band of the colour given for it and its first run and every second one after it in that colour.
func behindText(t *testing.T, lines []setLine, inks []string, listings []int64) string {
	t.Helper()
	page, candidates := codePage(t, lines)
	input, records := &reading.StreamInput{FlowCandidates: candidates}, []map[string]any{}
	for index, candidate := range candidates {
		owner := int64(index + 1)
		candidate.BoxEntity = listings[index]
		input.FlowOccurrences = append(input.FlowOccurrences, reading.FlowOccurrence{Owner: owner, First: 1, Last: int64(len(candidate.Items)), Page: int64(1)})
		if inks[index] == "" {
			continue
		}
		records = append(records, map[string]any{"kind": "slot_fact", "type": "rule_paint", "owner": owner, "slot": int64(99), "color": inks[index]})
		slot := int64(0)
		for number, run := range lines[index].runs {
			for range strings.ReplaceAll(run.text, " ", "") {
				if slot++; number%2 == 0 {
					records = append(records, map[string]any{"kind": "slot_fact", "type": "text_paint", "owner": owner, "slot": slot, "page": int64(1), "color": inks[index]})
				}
			}
		}
	}
	behind := behindLines(input, records, []printtree.Entity{{ID: 7, Type: "listing"}, {ID: 8, Type: "listing"}})
	placeBehind(page, behind)
	hidden := map[reading.SlotKey]bool{}
	for _, line := range provenBehind(input, behind) {
		for _, word := range line.words {
			hidden[word] = true
		}
	}
	if added := len(withWordsBehind(records, hidden)) - len(records); added != len(hidden) {
		t.Errorf("%d decoration records for %d glyphs", added, len(hidden))
	}
	kept := make([]string, len(lines))
	for _, row := range withoutSlots(input.FlowOccurrences, hidden) {
		owner := row.Owner.(int64)
		for slot := row.First; slot <= row.Last; slot++ {
			kept[owner-1] += candidates[owner-1].Items[slot-1].Text
		}
	}
	return strings.Join(kept, "|")
}

func TestWordsBehindCode(t *testing.T) {
	const white = "#ffffff"
	behind := func(y int64, code string) setLine { return setLine{y, []setRun{{100, "word"}, {100, code}}} }
	alone := func(y int64) setLine { return setLine{y, []setRun{{100, "word"}}} }
	for name, test := range map[string]struct {
		lines    []setLine
		inks     []string
		listings []int64
		want     string
	}{
		"white words with the code on top are none of the line": {[]setLine{behind(10, "go"), behind(20, "stop")}, []string{white, white}, []int64{7, 7}, "go|stop"},
		"each part of a broken line has them":                   {[]setLine{{10, []setRun{{100, "word"}, {100, "go"}, {100, "word"}, {101, "on"}}}}, []string{white}, []int64{7}, "goon"},
		"white words with room in a broken line stay":           {[]setLine{{10, []setRun{{100, "word"}, {100, "go"}, {120, "word"}, {140, "on"}}}}, []string{white}, []int64{7}, "gowordon"},
		"words in a colour are seen":                            {[]setLine{behind(10, "go")}, []string{"#ffff00"}, []int64{7}, "wordgo"},
		"white words with room of their own stay":               {[]setLine{{10, []setRun{{100, "word"}, {120, "go"}}}}, []string{white}, []int64{7}, "wordgo"},
		"the listing's frame too, inside it and next to it": {[]setLine{alone(10), behind(20, "go"), alone(30), alone(60)},
			[]string{white, white, white, white}, []int64{7, 7, 0, 0}, "|go||word"},
		"white words alone prove nothing":      {[]setLine{alone(10), alone(20)}, []string{white, white}, []int64{7, 7}, "word|word"},
		"another listing is judged for itself": {[]setLine{behind(10, "go"), {20, []setRun{{100, "ab"}}}, alone(30)}, []string{white, "", white}, []int64{7, 0, 8}, "go|ab|word"},
		"outside a listing nothing is code":    {[]setLine{behind(10, "go")}, []string{white}, []int64{0}, "wordgo"},
	} {
		if got := behindText(t, test.lines, test.inks, test.listings); got != test.want {
			t.Errorf("%s: %s, want %s", name, got, test.want)
		}
	}
}

// The copies of the words that TeX holds ready for a line break it did not take are no words of the page, nor the code after them.
func TestWhiteRunsReadPrintedItems(t *testing.T) {
	candidate := &reading.FlowCandidate{}
	white, printed := map[reading.SlotKey]bool{}, map[reading.SlotKey]bool{}
	for index, item := range []struct {
		text           string
		white, printed bool
	}{{"a", true, true}, {"copy", false, false}, {"b", true, true}, {"copy", false, false}, {"code", false, true}, {"c", true, true}} {
		key := reading.SlotKey{Owner: 1, Slot: int64(index + 1)}
		candidate.Items = append(candidate.Items, &reading.FlowItem{Type: "text", Text: item.text})
		white[key], printed[key] = item.white, item.printed
	}
	got := []string{}
	for _, line := range whiteRuns(candidate, 1, white, printed) {
		got = append(got, fmt.Sprint(line.text, " ", line.code, " ", line.alone))
	}
	if text := strings.Join(got, ", "); text != "ab 5 false, c 0 false" {
		t.Errorf("runs %s", text)
	}
}

// The space behind hidden words that open a line is its indentation, which is measured; in a broken line it parts two words.
func TestHiddenWordsLeaveNoSpaceBeforeTheLine(t *testing.T) {
	const paint = "wgwg"
	candidate := &reading.FlowCandidate{}
	white, printed := map[reading.SlotKey]bool{}, map[reading.SlotKey]bool{}
	for index, kind := range paint {
		key := reading.SlotKey{Owner: 1, Slot: int64(index + 1)}
		candidate.Items = append(candidate.Items, &reading.FlowItem{Type: "text", Text: "x", Space: " ", HasSpace: true})
		white[key], printed[key] = kind == 'w', true
	}
	for _, line := range whiteRuns(candidate, 1, white, printed) {
		line.dropSpace()
	}
	if candidate.Items[1].Space != "" || candidate.Items[1].HasSpace || candidate.Items[3].Space != " " {
		t.Errorf("spaces %q and %q", candidate.Items[1].Space, candidate.Items[3].Space)
	}
}

func TestWithoutSlotsKeepsTheParts(t *testing.T) {
	rows := []reading.FlowOccurrence{{Owner: int64(1), First: 1, Last: 6}, {Owner: int64(2), First: 1, Last: 2}, {Owner: int64(3), First: 1, Last: 2}}
	hidden := map[reading.SlotKey]bool{{Owner: 1, Slot: 3}: true, {Owner: 1, Slot: 6}: true, {Owner: 2, Slot: 1}: true, {Owner: 2, Slot: 2}: true}
	got := []string{}
	for _, row := range withoutSlots(rows, hidden) {
		got = append(got, fmt.Sprint(row.Owner, ":", row.First, "-", row.Last))
	}
	if text := strings.Join(got, " "); text != "1:1-2 1:4-5 3:1-2" {
		t.Errorf("parts %s", text)
	}
}
