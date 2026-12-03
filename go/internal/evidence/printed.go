package evidence

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/fold"
)

// unresolvedForm is what a probe typesets for a reference that did not resolve in its group (the endnotes
// package's \endnotemark prints [endnote38] there): a word in brackets. It is not what the page prints, so
// such a value is never an observation.
var unresolvedForm = regexp.MustCompile(`\A\[[^\[\]\s]*[A-Za-z]{3}[^\[\]\s]*\]\z`)

// Printed is what the collector saw a label number or a note mark print (extension printed-0.1):
// the glyphs as folded text, and one character per glyph telling the baseline ("-"), raised ("^")
// or lowered ("_") ones.
type Printed struct {
	Text, Scripts string
}

// RawPrinted is the typed representation of a record's "printed" object.
type RawPrinted struct {
	Present    bool
	IsObject   bool
	HasText    bool
	Text       string
	Scripts    string
	Unobserved string
}

// ParsePrinted folds an observed printed text and rejects unresolved reference placeholders.
func ParsePrinted(raw RawPrinted) (Printed, bool) {
	if !raw.HasText || unresolvedForm.MatchString(strings.TrimSpace(raw.Text)) {
		return Printed{}, false
	}
	return Printed{Text: fold.PrintedText(raw.Text), Scripts: raw.Scripts}, true
}

// ParsePrintedNumber returns the folded printed number when observed and non-empty.
func ParsePrintedNumber(raw RawPrinted) (Printed, bool) {
	printed, observed := ParsePrinted(raw)
	return printed, observed && printed.Text != ""
}
