package paperdoc

import (
	"fmt"
	"strings"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/inline"
)

// place is row's table, page and block fields as a diagnostic location.
func place(row DegradationRow) []diagnostics.Place {
	places := []diagnostics.Place{}
	if row.Table != nil {
		places = append(places, diagnostics.Place{Key: "table", Value: row.Table})
	}
	if row.Page != nil {
		places = append(places, diagnostics.Place{Key: "page", Value: row.Page})
	}
	if row.Block != nil {
		places = append(places, diagnostics.Place{Key: "block", Value: row.Block})
	}
	return places
}

var fixedMessages = map[string]string{
	"interleaved_reading_paragraph":     "a paragraph continues after material printed inside it",
	"incomplete_reading_paragraph":      "the end of a paragraph was not observed and is missing",
	"reference_inside_math_unsupported": "a reference inside a formula prints its number, unlinked",
	"footnote_call_number_mismatch":     "a footnote mark differs from its recorded number; the printed mark is kept",
	"footnote_body_number_mismatch":     "a footnote mark differs from its recorded number; the printed mark is kept",
	"footnote_body_without_call":        "a footnote has no call in the text; its body is kept",
	"footnote_title_note":               "an author note's mark is printed by the class in the author line, unlinked; its body is kept",
	"unresolved_footnote_call":          "a footnote call has no footnote text; its mark prints unlinked",
	"footnote_body_unshipped":           "a footnote's body never reached the page; its printed call links an empty note",
	"footnote_body_untreed":             "a footnote body the print tree does not place reads as main text; its call prints unlinked",
	"float_membership_untreed":          "the lists, theorems, displays and body paragraphs of a float the print tree does not place read in the main flow",
	"table_membership_untreed":          "the text a column template sets beside a table cell (an @{...} insertion) the print tree does not place stays outside the cells",
	"formula_membership_untreed":        "formulas the print tree does not place read without their display's lines: a multline set in parts reads as several displays, unlabelled gather rows have no rows of their own, a label keeps the row it recorded",
	"heading_membership_untreed":        "sectioning labels the print tree does not bind to their heading: each names the block of its counter's last heading context, which after an unnumbered heading or in a class's own sectioning may be another heading",
	"list_membership_untreed":           "lists the print tree does not place: a list set inside a drawing is not declared drawn, so its loss is not named",
	"equation_number_in_formula":        "the number of an equation reads as a part of its formula and does not stand at the edge of the line",
	"unread_math_nodes":                 "formula nodes outside the reading flow print from the formula's MathML",
	"citation_inside_math":              "citations inside a formula print in it, unlinked",
	"unsupported_qed_definition":        "an end-of-proof mark other than the default prints as its own content, untyped",
	"unsupported_graphic_transform":     "a graphic scaled or rotated as a group is not transformed; it prints as its own content",
	"unsupported_qed_context":           "an end-of-proof mark other than the default prints as its own content, untyped",
}

var placedMessages = map[string]string{
	"unmapped_reading_glyph":    "a glyph without a Unicode mapping prints as U+FFFD",
	"unsupported_reading_node":  "a painted rule is omitted",
	"unclassified_running_rule": "a painted rule is omitted",
	"table_inside_formula":      "a table set inside a formula reads as part of its MathML, not as a grid",
	"clamped_multirow":          `a \multirow reaching past the last row spans the rows that exist`,
}

// degradation is the message and location of a degraded reading diagnostic.
func degradation(row DegradationRow) (string, []diagnostics.Place) {
	if message, ok := fixedMessages[row.Code]; ok {
		return message, nil
	}
	if row.Name != nil && row.Code == "unmapped_reading_glyph" {
		return fmt.Sprintf("the glyph %s has no Unicode character; it prints as U+FFFD, named %q for screen readers",
			*row.Name, inline.GlyphLabel(*row.Name)), place(row)
	}
	if message, ok := placedMessages[row.Code]; ok {
		return message, place(row)
	}
	label := func() []diagnostics.Place { return []diagnostics.Place{{Key: "label", Value: row.Label}} }
	switch row.Code {
	case "unresolved_reference_use":
		return fmt.Sprintf("reference to %s prints as unlinked text", toS(row.Target)),
			[]diagnostics.Place{{Key: "reference", Value: row.Reference}}
	case "unverified_page_reference":
		pages := make([]string, 0, len(row.Pages))
		for _, page := range row.Pages {
			pages = append(pages, toS(page))
		}
		where := "an unknown page"
		if len(pages) > 0 {
			where = "page " + strings.Join(pages, ", ")
		}
		return fmt.Sprintf("page reference to %s prints %q, but its target is set on %s; it prints as unlinked text",
				toS(row.Target), toS(row.Printed), where),
			[]diagnostics.Place{{Key: "reference", Value: row.Reference}}
	case "unsupported_table_layout":
		reason := row.Reason
		if !row.HasReason {
			reason = "unsupported layout"
		}
		return fmt.Sprintf("table read as plain text, without its rules (%s)", toS(reason)), place(row)
	case "unsupported_graphic_source":
		reason := toS(row.Reason)
		if row.Image != nil && *row.Image != "" {
			reason += ": " + *row.Image
		}
		return fmt.Sprintf("a picture the converter cannot read is not reproduced (%s)", reason), place(row)
	case "unsupported_external_alignment":
		return fmt.Sprintf("a row of %s reads with its formula but not as a separate row", toS(row.Environment)), nil
	case "unsupported_list_context":
		return fmt.Sprintf("a list inside %s reads without its list structure", toS(row.Environment)), nil
	case "unclosed_structural_context":
		contexts := make([]string, 0, len(row.Contexts))
		for _, context := range row.Contexts {
			contexts = append(contexts, toS(context))
		}
		return strings.Join(contexts, ", ") + " never closed; what follows may sit inside it", nil
	case "heading_inside_block":
		return fmt.Sprintf("a %s heading at %s:%s is set inside an open %s and stays text of it, outside the outline and contents",
			toS(row.Counter), toS(row.File), toS(row.Line), toS(row.Block)), nil
	case "unsupported_external_link":
		return fmt.Sprintf("a link to %s prints as plain text (%s)", toS(row.Href), toS(row.Reason)), nil
	case "tabularray_formula":
		return fmt.Sprintf("a tabularray table (input line %s) reads as one formula of positioned text, without its cells, "+
			"spans and rules: TeX records no cells for tabularray", toS(row.Line)), place(row)
	case "upward_multirow":
		return upwardMultirowMessage(row), place(row)
	case "dropped_columns":
		return droppedColumnsMessage(row), place(row)
	case "cut_multirow":
		return cutMultirowMessage(row), place(row)
	case "list_in_drawing":
		return drawnListMessage(row), nil
	case "hook_unattached":
		return fmt.Sprintf("the collector hook %s did not attach (%s); what it records is missing", toS(row.Hook), toS(row.Reason)), nil
	case "multiply_defined_label":
		return fmt.Sprintf("label %s is defined twice; references use the last, as LaTeX does", toS(row.Label)), label()
	}
	if row.Marker != nil {
		// The exact form the labels check accepts (LabelsObserved): the label's name and the text its uses print.
		return fmt.Sprintf("label %s is set on no element and prints «%s»", toS(row.Label), *row.Marker), label()
	}
	return fmt.Sprintf("label %s has no verified numbered element", toS(row.Label)), label()
}

// drawnListMessage names a list TeX set inside a picture (reading.declareDrawnLists) by its kind, entity, item
// count and picture, with its printed text: the exact form the lists check accepts (ListsObserved::Drawn, lib/relatex).
func drawnListMessage(row DegradationRow) string {
	return fmt.Sprintf("%s %s (%s items) is drawn inside picture %s and prints only there: «%s»", toS(row.Role),
		toS(row.List), toS(row.Items), toS(row.Picture), toS(row.Text))
}

// cutMultirowMessage names a \multirow cut short (tables.cutAtOccupiedRows) in TeX's terms, the
// exact form the floats check accepts (FloatsObservedCells, lib/relatex): its table, cell, row and
// column, the rows it spans of those it named, and the row that prints in its columns.
func cutMultirowMessage(row DegradationRow) string {
	if row.HasRuleAfter {
		return fmt.Sprintf(`a \multirow (table %s, cell %s at row %s, column %s) spans %s of the %s rows it names: `+
			"a rule printed across its columns follows row %s", toS(row.Table), toS(row.Cell),
			toS(row.Row), toS(row.Column), toS(row.Kept),
			toS(row.Rowspan), toS(row.RuleAfter))
	}
	return fmt.Sprintf(`a \multirow (table %s, cell %s at row %s, column %s) spans %s of the %s rows it names: `+
		"row %s prints its own text in its columns", toS(row.Table), toS(row.Cell),
		toS(row.Row), toS(row.Column), toS(row.Kept),
		toS(row.Rowspan), toS(row.PrintedRow))
}

// upwardMultirowMessage names a \multirow{-n} (tables.declare) in TeX's terms, the exact form the floats
// check accepts (FloatsObservedCells, lib/relatex): its table, cell, row and column and the rows it names
// above its own. The cell prints in its own row, not across them.
func upwardMultirowMessage(row DegradationRow) string {
	return fmt.Sprintf(`an upward \multirow (table %s, cell %s at row %s, column %s) names the %s rows above its own: `+
		"it prints in its own row, not across them", toS(row.Table), toS(row.Cell),
		toS(row.Row), toS(row.Column), toS(row.Rowspan))
}

// droppedColumnsMessage names the columns a table's grid dropped (tables.dropHiddenColumns) as TeX numbers
// them, the exact form the floats check reads each cell's place through (FloatsObservedCells, lib/relatex):
// a column that measures a scaled point and holds no cell of its own has no area on the page.
func droppedColumnsMessage(row DegradationRow) string {
	numbers := make([]string, 0, len(row.Columns))
	for _, column := range row.Columns {
		numbers = append(numbers, toS(column))
	}
	return fmt.Sprintf("columns %s of table %s measure a scaled point and hold no cell of their own: the document has none of them",
		strings.Join(numbers, ", "), toS(row.Table))
}
