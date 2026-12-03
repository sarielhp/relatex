package reading

import (
	"fmt"
	"strings"

	"github.com/sarielhp/relatex/internal/notes"
)

// NoteShadow counts what the collector's printed note marks (extension printed-0.1) say against the
// current note mark reading (notes.ExpectedMark): the note half of collector step 2,
// docs/reviews/collector-2026-11.md. Calls are the marks a note call prints (\@makefnmark), bodies the marks
// a note body prints (\@thefnmark). Since collector step 3 the printed mark is used where observed
// (notes.markReading); the counts say what the cut-over changed, as Shadow's do.
type NoteShadow struct {
	Calls, Bodies Shadow
}

// ShadowNoteMarksTyped compares every note_mark and note_body diagnostic's printed mark with the reading of its
// recorded number. It reports false when printed-0.1 is not enabled.
func ShadowNoteMarksTyped(enabled bool, diags []*DiagnosticRecord) (NoteShadow, bool) {
	if !enabled {
		return NoteShadow{}, false
	}
	var shadow NoteShadow
	for _, record := range diags {
		switch record.Code {
		case "note_mark":
			shadow.Calls.addNote(record, "call")
		case "note_body":
			shadow.Bodies.addNote(record, "body")
		}
	}
	return shadow, true
}

// addNote counts one note record; role names it in an example.
func (s *Shadow) addNote(record *DiagnosticRecord, role string) {
	if record.Printed == nil || !record.Printed.Observed {
		s.Unobserved++
		return
	}
	text := record.Printed.Text
	switch shadowNoteMark(record, text) {
	case shadowAgree:
		s.Agree++
	case shadowUnread:
		s.Unread++
	default:
		s.Disagree++
		if len(s.Examples) < maxShadowExamples {
			s.Examples = append(s.Examples, fmt.Sprintf("%s %v: legacy reading %q, printed %q (used)", role,
				record.Number, readNoteMark(record.Number), text))
		}
	}
}

// readNoteMark is the current reading of a recorded note number: what it prints, "" for a number the
// reading says prints nothing.
func readNoteMark(number string) string {
	if reading := notes.ExpectedMark(number); reading != nil {
		return *reading
	}
	return ""
}

// shadowNoteMark compares the text a note mark printed with the reading of the recorded number. A number
// the reading gives up on (code it cannot read, so it says "prints nothing") against printed text is
// unread, not a disagreement.
func shadowNoteMark(record *DiagnosticRecord, printed string) int {
	number := record.Number
	reading := readNoteMark(number)
	if sameNumber(reading, printed) {
		return shadowAgree
	}
	if reading == "" && strings.ContainsAny(number, "\\${}") {
		return shadowUnread
	}
	return shadowDisagree
}

// Message is the note shadow's text: calls and bodies, each counted apart.
func (s NoteShadow) Message() string {
	return "printed note marks against the legacy reading, calls: " + counts(s.Calls) +
		"; bodies: " + counts(s.Bodies)
}

func counts(s Shadow) string {
	return s.named(fmt.Sprintf("%d agree, %d override it (disagree), %d legacy (unobserved), %d supplied where it gave up (unread)",
		s.Agree, s.Disagree, s.Unobserved, s.Unread))
}

// named is message followed by the facts the shadow names, if any.
func (s *Shadow) named(message string) string {
	if len(s.Examples) > 0 {
		message += " (" + strings.Join(s.Examples, "; ") + ")"
	}
	return message
}
