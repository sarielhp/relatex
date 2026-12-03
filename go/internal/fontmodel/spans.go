package fontmodel

import (
	"fmt"
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// FontStyle is the part of a text style used to capture its source font.
// Field errors are deferred until capture needs the corresponding value.
type FontStyle struct {
	Name, Family, Generic                string
	NameError, FamilyError, GenericError error
}

type spanRecord struct {
	style   any
	text    any
	hasText bool
}

// PresentationSpan holds the font identity and text used to check a browser's render.
// TextError is reported when checking a linked span's text.
type PresentationSpan struct {
	Text      string
	TextError error
	fontName  any
	fontError error
}

// LookupFont finds the font record for this span's style.
func (sp PresentationSpan) LookupFont(document map[string]any) (_ map[string]any, err error) {
	defer stagefail.Recover(&err)
	if sp.fontError != nil {
		return nil, sp.fontError
	}
	return lookupFont(document, sp.fontName), nil
}

// ReadStyles reads the first observed style for each font, in document order.
func ReadStyles(document map[string]any) (_ []FontStyle, err error) {
	defer stagefail.Recover(&err)
	return readStyles(document)
}

func readStyles(document map[string]any) ([]FontStyle, error) {
	seen := map[string]bool{}
	invalidNames := map[string]bool{}
	var styleErr error
	styles := []FontStyle{}
	walkSpans("", document, false, func(span spanRecord) {
		if styleErr != nil {
			return
		}
		style, readErr := readStyle(span.style)
		if readErr != nil {
			styleErr = readErr
			return
		}
		record := decodeStyle(style)
		if record.NameError == nil {
			if seen[record.Name] {
				return
			}
			seen[record.Name] = true
		} else if key, ok := fontNameKey(style["font_name"]); ok {
			if invalidNames[key] {
				return
			}
			invalidNames[key] = true
		}
		styles = append(styles, record)
	})
	if styleErr != nil {
		return nil, styleErr
	}
	return styles, nil
}

// Normalize numbers before indexing malformed names, since JSON equality compares numeric values.
func fontNameKey(value any) (string, bool) {
	encoded, err := canonjson.Marshal(normalizeNumbers(value))
	return string(encoded), err == nil
}

func normalizeNumbers(value any) any {
	if number, ok := canonjson.AsNumber(value); ok {
		if number == 0 {
			return float64(0)
		}
		return number
	}
	switch typed := value.(type) {
	case []any:
		items := make([]any, len(typed))
		for i, item := range typed {
			items[i] = normalizeNumbers(item)
		}
		return items
	case map[string]any:
		fields := make(map[string]any, len(typed))
		for key, field := range typed {
			fields[key] = normalizeNumbers(field)
		}
		return fields
	default:
		return value
	}
}

func readStyle(value any) (map[string]any, error) {
	style, ok := value.(map[string]any)
	if !ok {
		return nil, stagefail.Failure{Message: fmt.Sprintf("expected an object, got %T", value)}
	}
	return style, nil
}

func decodeStyle(fields map[string]any) FontStyle {
	rawName, hasName := fields["font_name"]
	name, nameErr := requiredString(rawName, hasName, "font_name")
	family, familyErr := styleString(fields, "family", "")
	generic, genericErr := styleString(fields, "generic", "unknown")
	return FontStyle{Name: name, NameError: nameErr, Family: family, FamilyError: familyErr, Generic: generic, GenericError: genericErr}
}

func styleString(fields map[string]any, name, fallback string) (string, error) {
	value, exists := fields[name]
	if !exists {
		return fallback, nil
	}
	return requiredString(value, true, name)
}

func requiredString(value any, present bool, key string) (string, error) {
	if !present {
		return "", missingField(key)
	}
	if text, ok := value.(string); ok {
		return text, nil
	}
	return "", stagefail.Failure{Message: fmt.Sprintf("expected a string, got %T", value)}
}

func missingField(key string) stagefail.Failure {
	return stagefail.Failure{Message: fmt.Sprintf("key not found: %q", key), Lookup: true}
}

func styledFontNames(document map[string]any) ([]string, error) {
	var fieldErr error
	names := []string{}
	walkSpans("", document, false, func(span spanRecord) {
		if fieldErr != nil {
			return
		}
		style, readErr := readStyle(span.style)
		if readErr != nil {
			fieldErr = readErr
			return
		}
		rawName, hasName := style["font_name"]
		name, nameErr := requiredString(rawName, hasName, "font_name")
		fieldErr = nameErr
		names = append(names, name)
	})
	return names, fieldErr
}

// PresentationSpans reads the styled spans in browser display order, including repeated table
// headers and footers.
func PresentationSpans(root string, document map[string]any) (_ []PresentationSpan, err error) {
	defer recoverPresentation(&err)
	result := []PresentationSpan{}
	walkSpans(root, document, true, func(span spanRecord) {
		result = append(result, decodePresentationSpan(span))
	})
	return result, nil
}

func decodePresentationSpan(span spanRecord) PresentationSpan {
	text, textErr := requiredString(span.text, span.hasText, "text")
	result := PresentationSpan{Text: text, TextError: textErr}
	style, err := readStyle(span.style)
	if err != nil {
		result.fontError = err
		return result
	}
	name, ok := style["font_name"]
	if !ok {
		result.fontError = missingField("font_name")
		return result
	}
	result.fontName = CloneValue(name)
	return result
}

func recoverPresentation(err *error) {
	recovered := recover()
	switch failure := recovered.(type) {
	case tablemodel.ModelError:
		*err = failure
	case schema.ContractError:
		*err = failure
	default:
		stagefail.Handle(recovered, err)
	}
}

func walkSpans(root string, document map[string]any, presentation bool, visit func(spanRecord)) {
	nodes := reqMap(document, "nodes")
	notes := noteLabels(document)
	for _, id := range reqList(document, "block_order") {
		notes(id, visit)
		content := reqList(reqMap(nodes, toString(id)), "content")
		if presentation {
			for _, span := range inline.Flat(root, content, true) {
				recordSpan(span, visit)
			}
		} else {
			walkContent(content, visit)
		}
	}
	if !presentation {
		for _, row := range frontpage.DecorationRecords(document) {
			runs, _ := toMap(row)["runs"].([]any)
			for _, run := range runs {
				recordSpan(toMap(run), visit)
			}
		}
	}
}

// NoteLabelSpans reads the styled note labels belonging to a reading block.
func NoteLabelSpans(document map[string]any, block any) (_ []map[string]any, err error) {
	defer stagefail.Recover(&err)
	result := []map[string]any{}
	noteLabels(document)(block, func(span spanRecord) {
		record := map[string]any{"style": CloneValue(span.style)}
		if span.hasText {
			record["text"] = CloneValue(span.text)
		}
		result = append(result, record)
	})
	return result, nil
}

// Index labels during the first block's scan, when the legacy walk first reads them.
// Later labels are decoded only when their own block is reached.
func noteLabels(document map[string]any) func(any, func(spanRecord)) {
	byBlock := map[string][][]any{}
	indexed := false
	return func(block any, visit func(spanRecord)) {
		name, isString := block.(string)
		if indexed && isString {
			for _, labels := range byBlock[name] {
				visitLabels(labels, visit)
			}
			return
		}
		order, _ := document["note_order"].([]any)
		for _, id := range order {
			labels := reqList(reqMap(reqMap(document, "nodes"), toString(id)), "labels")
			if len(labels) != 0 {
				owner := reqKey(toMap(labels[0]), "block")
				if ownerName, ok := owner.(string); ok && !indexed {
					byBlock[ownerName] = append(byBlock[ownerName], labels)
				}
				if canonjson.Equal(owner, block) {
					visitLabels(labels, visit)
				}
			}
		}
		indexed = true
	}
}

func visitLabels(labels []any, visit func(spanRecord)) {
	for _, value := range labels {
		recordSpan(toMap(value), visit)
	}
}

func recordSpan(fields map[string]any, visit func(spanRecord)) {
	style, ok := fields["style"]
	if ok {
		text, hasText := fields["text"]
		visit(spanRecord{style: style, text: text, hasText: hasText})
	}
}

func walkContent(content []any, visit func(spanRecord)) {
	for _, value := range content {
		span := toMap(value)
		if span["type"] != "table_grid" {
			recordSpan(span, visit)
			continue
		}
		grid := reqMap(span, "grid")
		if grid["schema_version"] != tablemodel.Version {
			walkClassicGrid(grid, visit)
			continue
		}
		for _, cell := range richCells(grid) {
			walkContent(cell.content, visit)
		}
	}
}

type tableCell struct {
	row, column float64
	content     []any
}

func richCells(grid map[string]any) []tableCell {
	values := reqList(grid, "cells")
	cells := make([]tableCell, len(values))
	for i, value := range values {
		cell := toMap(value)
		row, _ := canonjson.AsNumber(cell["row"])
		column, _ := canonjson.AsNumber(cell["column"])
		content, _ := cell["content"].([]any)
		cells[i] = tableCell{row: row, column: column, content: content}
	}
	slices.SortStableFunc(cells, func(a, b tableCell) int {
		if a.row != b.row {
			return comparePosition(a.row, b.row)
		}
		return comparePosition(a.column, b.column)
	})
	return cells
}

func comparePosition(a, b float64) int {
	if a == b {
		return 0
	}
	if a < b {
		return -1
	}
	return 1
}

func walkClassicGrid(grid map[string]any, visit func(spanRecord)) {
	for _, row := range reqList(grid, "rows") {
		for _, value := range toList(row) {
			cell := toMap(value)
			if _, hasRuns := cell["runs"]; !hasRuns {
				reqKey(cell, "text")
				continue
			}
			for _, run := range reqList(cell, "runs") {
				recordSpan(toMap(run), visit)
			}
		}
	}
}
