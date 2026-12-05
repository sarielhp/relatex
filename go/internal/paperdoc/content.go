package paperdoc

import (
	"fmt"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// mathControl is PaperDocument::MATH_CONTROLS.
func mathControl(character rune) bool {
	return character <= 0x08 || character == 0x0B || character == 0x0C || (character >= 0x0E && character <= 0x1F) ||
		(character >= 0x7F && character <= 0x9F)
}

// presentationForm: shaped Arabic glyphs map to presentation forms; text keeps the letters
// they show.
func presentationForm(character rune) bool {
	return (character >= 0xFB50 && character <= 0xFDFF) || (character >= 0xFE70 && character <= 0xFEFE)
}

func mathChildren(content []*Span) []string {
	children := []string{}
	for _, span := range deepSpans(content) {
		if span.Type == "math" {
			children = append(children, textOf(span.Node))
		}
	}
	return children
}

var replacements = strings.NewReplacer(unmapped, "\ufffd", painted, "")

func normalizedText(text string) string {
	text = replacements.Replace(text)
	if !strings.ContainsFunc(text, presentationForm) {
		return text
	}
	var builder strings.Builder
	for _, character := range text {
		if presentationForm(character) {
			builder.WriteString(norm.NFKC.String(string(character)))
		} else {
			builder.WriteRune(character)
		}
	}
	return builder.String()
}

func (r resolvedIn) unresolved() bool {
	return r.block == nil && r.row == nil && r.pageTotal == nil
}

func (b *builder) referenceTarget(name string, target resolvedIn) string {
	if target.pageTotal != nil {
		return b.uid("document_page_total", *target.pageTotal)
	}
	if target.row != nil {
		return b.uid("row", *target.row)
	}
	if target.block == nil {
		lookupFail(fmt.Sprintf("key not found: %q", "target_block"))
	}
	return b.cellOrBlock(name, *target.block)
}
