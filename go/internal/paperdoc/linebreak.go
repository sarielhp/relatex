package paperdoc

// validateLineBreak: the break between two lines of a heading's title box (decision 126) is a text
// span of one space marked line_break; the space is what every text reader reads between the lines.
func validateLineBreak(span *Span) {
	if raw, marked := span.Extra["line_break"]; marked {
		if raw != true || span.Type != "text" || textOf(span.Text) != " " {
			fail("Invalid heading line break")
		}
		return
	}
	if span.BoxEnd && !span.LineBreak {
		fail("Invalid end of a box")
	}
	if span.LineBreak && (span.Type != "text" || textOf(span.Text) != " ") {
		fail("Invalid heading line break")
	}
}
