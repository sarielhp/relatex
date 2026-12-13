// Package fontmodel is the document model's fonts (decision 102): the fonts.items document.json
// holds (SourceFonts.validate!, the schema and the linked-file names), the styled spans that need
// a font, the font of a style, and the linked font files written beside a page. The core
// (sourcefonts) captures them from the PDF; every reader of the model reads them here.
package fontmodel

import "regexp"

type fontError string

func (e fontError) Error() string { return string(e) }

var linkedName = regexp.MustCompile(`\A[0-9a-f]{16}-[A-Za-z0-9_.-]+\z`)

// FontFamily holds the ordered CSS names and the final generic family of a font.
type FontFamily struct {
	Names   []string
	Generic string
}

// FontItem is the typed view of one entry in document.json's fonts.items.
type FontItem struct {
	FontName  string
	CSSFamily string
	Families  []string
	Generic   string
	File      *LinkedFont
}

// ValidateItems checks uniqueness, linked font naming/family safety, and styled-span coverage.
func ValidateItems(items []FontItem, usedFontNames []string) error {
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if seen[item.FontName] {
			return fontError("Duplicate source font binding")
		}
		seen[item.FontName] = true
	}
	for _, item := range items {
		if item.File == nil {
			continue
		}
		if len(item.File.SHA256) < 16 || item.CSSFamily != "ltd-"+item.File.SHA256[:16] {
			return fontError("Unsafe linked font family")
		}
		if !linkedName.MatchString(item.File.Name) {
			return fontError("Unsafe linked font file name")
		}
	}
	for _, name := range usedFontNames {
		if !seen[name] {
			return fontError("Missing source font for styled text")
		}
	}
	return nil
}
