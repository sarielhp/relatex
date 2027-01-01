package pdftag

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mathintent"
)

// nameHeader gives a header cell the names the page gives it (decision 095, amendment of 2026-12-21).
// In an English header a formula's /Alt is its words; a cell of formulas alone, stacked in nested
// grids or not, has the formulas' names as its own /Alt, which would replace any text beside them.
func (b *builder) nameHeader(element *selem, content []contentItem) {
	alone := !writesMore(content)
	english := mathexport.HeaderEnglish(b.doc.Language.Tag, b.doc.Language.Source, recordedLanguages(content))
	formulas := headerFormulas(element, alone)
	var names, words []string
	for _, formula := range formulas {
		spoken := ""
		if english {
			spoken = b.englishName(formula)
		}
		names, words = append(names, formula.alt), append(words, spoken)
	}
	if alone {
		element.alt = mathexport.HeaderName(names, words)
	}
	// One name for a cell of formulas alone: all in words or none.
	if alone && slices.Contains(words, "") {
		return
	}
	for index, spoken := range words {
		if spoken != "" {
			formulas[index].alt = spoken
		}
	}
}

// headerFormulas are the named formulas of a header cell in order, those in nested grids included. The header
// cells of a nested grid have named their own, so they count only when all stands for one name.
func headerFormulas(element *selem, all bool) []*selem {
	var found []*selem
	for _, kid := range element.kids {
		switch {
		case kid.role == "Formula" && kid.alt != "":
			found = append(found, kid)
		case all || kid.role != "TH":
			found = append(found, headerFormulas(kid, all)...)
		}
	}
	return found
}

// writesMore reports whether a cell's content holds anything but formulas and blank text (the page's
// stackedFormulas).
func writesMore(content []contentItem) bool {
	return slices.ContainsFunc(content, func(item contentItem) bool {
		switch {
		case item.Type == "text":
			return strings.TrimSpace(item.Text) != ""
		case item.Type == "table_grid" && item.Grid != nil:
			return slices.ContainsFunc(item.Grid.Cells, func(cell tableCell) bool { return writesMore(cell.Content) })
		}
		return item.Type != "math"
	})
}

// recordedLanguages are the languages the items record: "" for text without one; a formula or an
// image counts only when it records one.
func recordedLanguages(content []contentItem) []string {
	var result []string
	for _, item := range content {
		if item.Lang != "" || item.Type == "text" && strings.TrimSpace(item.Text) != "" {
			result = append(result, item.Lang)
		}
		if item.Grid != nil {
			for _, cell := range item.Grid.Cells {
				result = append(result, recordedLanguages(cell.Content)...)
			}
		}
	}
	return result
}

// englishName gives a formula the linear form for English ears as its /Alt and returns its words, "" when it
// has none. A formula that cannot be read is reported (Report.UnreadHeaders) and keeps its characters as its
// name (formulaAlt).
func (b *builder) englishName(formula *selem) (words string) {
	defer func() {
		if recover() != nil {
			words, b.unread = "", append(b.unread, formula.leaf)
		}
	}()
	if b.spoken == nil {
		record := map[string]any{"math_macros": wholeNumbers(b.doc.MathMacros), "math_speech": b.doc.MathSpeech, "math_meanings": b.doc.MathMeanings}
		b.spoken = &spokenSources{mathintent.MacrosOf(record), mathexport.MeaningsOf(record)}
	}
	n, author := b.doc.Nodes[formula.leaf], ""
	if n.TeX != nil {
		author = mathexport.AuthorTeXOf(n.TeX.Status, n.TeX.Text)
	}
	math := mathexport.ParsePaper(n.MathML)
	if alt := mathexport.EnglishAltText(math); alt != "" {
		formula.alt = alt
	}
	words, _ = mathexport.SpokenName(math, author, b.spoken.macros, b.spoken.meanings, b.paperSets())
	return words
}

// spokenSources are the author's math macros and the document's math meanings.
type spokenSources struct {
	macros   mathintent.Macros
	meanings mathexport.Meanings
}

// wholeNumbers gives a decoded JSON value the integers canonjson reads, which MacrosOf expects.
func wholeNumbers(value any) any {
	switch value := value.(type) {
	case map[string]any:
		for key, item := range value {
			value[key] = wholeNumbers(item)
		}
	case []any:
		for at, item := range value {
			value[at] = wholeNumbers(item)
		}
	case float64:
		if whole := int64(value); float64(whole) == value {
			return whole
		}
	}
	return value
}
