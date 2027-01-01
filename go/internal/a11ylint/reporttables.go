package a11ylint

import "fmt"

// ReportTables are the items of an export's tables without header cells, from its accessibility.json
// alone, for a conversion whose source has no lines to lint (an archive input).
func ReportTables(report map[string]any) []Item {
	items := []Item{}
	for _, row := range decodeExportReport(report).Structural {
		if row.Check != "table_headers" || row.Status != "gap" {
			continue
		}
		for _, entry := range row.Items {
			gap := ExportGap{Check: row.Check, Cells: entry.Cells, File: entry.File, Line: entry.Line, Head: entry.Head,
				Float: entry.Float, Label: entry.Label, Number: entry.Number, Table: entry.Table, Of: entry.Of}
			items = append(items, Item{Kind: "table", File: gap.File, Line: gap.Line, Table: tablePosition(gap), Fix: tableGapFix(gap),
				Message: fmt.Sprintf("a table of the export has no header cells (%d cells, %s)", gap.Cells, tablePosition(gap))})
		}
	}
	return items
}
