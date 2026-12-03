package reading

import "testing"

func TestTextPaintIsRecordedPerSlotAndConflictsStayBlack(t *testing.T) {
	e := &Evidence{textPaint: map[ruleKey]string{}, activeSlot: 3}
	owner := &FlowCandidate{Owner: int64(7)}
	e.recordTextPaint(&DiagnosticRecord{Owner: int64(7), Slot: int64(3), Color: "#ff0000"})
	e.recordTextPaint(&DiagnosticRecord{Owner: int64(7), Slot: int64(4), Color: "#00ff00"})
	if got := e.textColor(owner); got != "#ff0000" {
		t.Errorf("slot 3 color = %q, want #ff0000", got)
	}
	e.activeSlot = 9
	if got := e.textColor(owner); got != "" {
		t.Errorf("an unrecorded slot has color %q, want black (empty)", got)
	}
	e.recordTextPaint(&DiagnosticRecord{Owner: int64(7), Slot: int64(3), Color: "#0000ff"})
	e.activeSlot = 3
	if got := e.textColor(owner); got != "" {
		t.Errorf("a slot shipped in two colors has color %q, want none", got)
	}
}

func TestColorValueIsAbsentForBlack(t *testing.T) {
	black := spanToMap(&Span{Type: "text", Text: "x", HasText: true, Color: ""})
	red := spanToMap(&Span{Type: "text", Text: "x", HasText: true, Color: "#ff0000"})
	if black["color"] != nil || red["color"] != "#ff0000" {
		t.Error("color must be nil for black and the color otherwise")
	}
}
