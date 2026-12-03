package reading

import (
	"strings"
	"testing"
)

func noteStream(notes ...map[string]any) []map[string]any {
	header := map[string]any{"kind": "header", "protocol": "0.6", "adapter": "external", "extensions": []any{"printed-0.1"}}
	records := []map[string]any{header}
	for _, note := range notes {
		if _, ok := note["kind"]; !ok {
			note["kind"] = "diagnostic"
		}
		records = append(records, note)
	}
	return records
}

func TestShadowNoteMarksCountsCallsAndBodiesApart(t *testing.T) {
	records := noteStream(
		map[string]any{"kind": "note", "type": "mark", "number": "1", "printed": printedField("1")},
		map[string]any{"kind": "note", "type": "mark", "number": `\ast `, "printed": printedField("∗")},
		map[string]any{"kind": "note", "type": "mark", "number": `\hbox {$\star $}\relax `, "printed": printedField("⋆")},
		map[string]any{"kind": "note", "type": "mark", "number": "", "printed": printedField("")},
		map[string]any{"kind": "note", "type": "mark", "number": "2", "printed": printedField("3")},
		map[string]any{"kind": "note", "type": "mark", "number": `\thefootnote`, "printed": printedField("7")},
		map[string]any{"kind": "note", "type": "mark", "number": "9", "printed": map[string]any{"unobserved": "no probe"}},
		map[string]any{"kind": "note", "type": "body", "number": "1", "printed": printedField("1")},
		map[string]any{"kind": "note", "type": "body", "number": "marginpar", "printed": map[string]any{"unobserved": "margin note"}},
	)
	shadow, ok := noteShadowFromRecords(records)
	if !ok {
		t.Fatal("a stream with printed-0.1 is compared")
	}
	calls := shadow.Calls
	if calls.Agree != 4 || calls.Disagree != 1 || calls.Unread != 1 || calls.Unobserved != 1 {
		t.Errorf("call counts %+v", calls)
	}
	if len(calls.Examples) != 1 || !strings.Contains(calls.Examples[0], `printed "3"`) {
		t.Errorf("call examples %v", calls.Examples)
	}
	if bodies := shadow.Bodies; bodies.Agree != 1 || bodies.Unobserved != 1 || bodies.Disagree != 0 {
		t.Errorf("body counts %+v", bodies)
	}
	if message := shadow.Message(); !strings.Contains(message, "calls: 4 agree, 1 override it (disagree), 1 legacy (unobserved), 1 supplied where it gave up (unread)") {
		t.Errorf("message %q", message)
	}
}

func TestShadowNoteMarksIgnoresStreamsWithoutTheExtension(t *testing.T) {
	records := []map[string]any{{"kind": "header", "protocol": "0.6", "adapter": "external"},
		{"kind": "note", "type": "mark", "number": "1"}}
	if _, ok := noteShadowFromRecords(records); ok {
		t.Error("a stream without printed-0.1 is not compared")
	}
}

// \textasteriskcentered reads U+2217 and prints "*": the shared asterisk fold makes them agree; an
// unresolved-reference placeholder is unobserved, not a disagreement.
func TestShadowNoteMarksFoldAsterisksAndSkipUnresolvedForms(t *testing.T) {
	header := map[string]any{"kind": "header", "protocol": "0.6", "adapter": "external", "extensions": []any{"printed-0.1"}}
	call := func(number, text string) map[string]any {
		return map[string]any{"kind": "note", "type": "mark", "number": number, "printed": map[string]any{"text": text}}
	}
	shadow, _ := noteShadowFromRecords([]map[string]any{header, call(`\TextOrMath {\textasteriskcentered }{*}`, "*"), call("endnote38", "[endnote38]")})
	if shadow.Calls.Agree != 1 || shadow.Calls.Disagree != 0 || shadow.Calls.Unobserved != 1 {
		t.Errorf("counts %+v", shadow.Calls)
	}
}
