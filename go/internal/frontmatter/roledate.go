package frontmatter

import (
	"regexp"
	"slices"
	"strings"
)

// A printed date is no affiliation. A style's own \@maketitle that sets \today after the names (arXiv's template,
// papers/0060) prints it while the open names slot still marks (isDateLine). A beamer \institute often holds a date or version line ("Last updated on" then \today): it prints in the institute
// role but is no affiliation. Such a line, exactly a printed date or a date/version label, is not typed; the document
// carries it as a line of its own.
var (
	monthNames = `january|february|march|april|may|june|july|august|september|october|november|december|` +
		`gennaio|febbraio|marzo|aprile|maggio|giugno|luglio|agosto|settembre|ottobre|novembre|dicembre|` +
		`janvier|février|mars|avril|mai|juin|juillet|août|septembre|octobre|novembre|décembre|` +
		`januar|februar|märz|juni|juli|oktober|dezember|` +
		`enero|febrero|abril|mayo|junio|julio|septiembre|octubre|noviembre|diciembre|` +
		`jan|feb|mar|apr|jun|jul|aug|sep|sept|oct|nov|dec`
	printedDate = regexp.MustCompile(`(?i)\A(?:(?:` + monthNames + `)\.?\s+\d{1,2}(?:st|nd|rd|th)?,?\s+\d{4}|\d{1,2}(?:st|nd|rd|th|\.)?\s+(?:` + monthNames +
		`)\.?,?\s+\d{4}|(?:` + monthNames + `)\.?\s+\d{4}|\d{4}-\d{2}-\d{2}|\d{1,2}[./]\d{1,2}[./]\d{2,4})\z`)
	dateLabel = regexp.MustCompile(`(?i)\A(?:last\s+)?(?:updated|update|revised|revision|modified|compiled|version)` +
		`(?:\s+on)?\s*:?\z|\A(?:version|v\.?)\s*\d+(?:\.\d+)*\z`)
)

// dateLine is whether a printed line is a date or a date/version label, exactly.
func dateLine(text string) bool {
	text = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(text), ".,;"))
	return printedDate.MatchString(text) || dateLabel.MatchString(text)
}

// isDateLine is whether a line of the names role is a date alone, its marks aside, which is no affiliation.
func isDateLine(line string) bool {
	return printedDate.MatchString(strings.TrimSpace(strings.TrimRight(strings.TrimSpace(withoutMarkText(line)), ".,;")))
}

// institutes are the address lines a beamer title page prints that are affiliations: its date and version lines are not.
func (s RoleFront) institutes(lines []string) []string {
	if s.Profile != "beamer" {
		return lines
	}
	return slices.DeleteFunc(slices.Clone(lines), dateLine)
}
