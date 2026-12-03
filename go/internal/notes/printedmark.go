package notes

import "github.com/sarielhp/relatex/internal/evidence"

// markReading is the text a note mark prints, read from its observed printed record when present,
// else the legacy reading of the recorded number (expectedMark).
func markReading(printed *evidence.Printed, number string) *string {
	if printed != nil {
		if printed.Text == "" {
			return nil
		}
		text := printed.Text
		return &text
	}
	return expectedMark(stripSpace(number))
}

// shownNumber is the number a retained note reports: the mark its body printed when observed,
// else the mark the recorded number reads as (PrintedMark).
func shownNumber(printed *evidence.Printed, number string) string {
	if printed != nil {
		return printed.Text
	}
	return evidence.PrintedMark(number)
}
