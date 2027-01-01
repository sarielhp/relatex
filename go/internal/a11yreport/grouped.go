package a11yreport

import (
	"fmt"
	"html"
	"strings"

	"github.com/sarielhp/relatex/internal/a11ylint"
)

// groupedOver is how many tables a document may list one by one.
const groupedOver = 10

// writeKindItems lists one kind's items; more than groupedOver tables without a header row are one
// entry for each distinct fix, naming its tables.
func writeKindItems(out *strings.Builder, kind string, items []a11ylint.Item) {
	if kind != "table" || len(items) <= groupedOver {
		for _, item := range items {
			writeLintItem(out, item)
		}
		return
	}
	fixes, places := []string{}, map[string][]string{}
	for _, item := range items {
		if _, seen := places[item.Fix]; !seen {
			fixes = append(fixes, item.Fix)
		}
		place := fmt.Sprintf("%s:%d", item.File, item.Line)
		if item.Table != "" {
			place += " (" + item.Table + ")"
		}
		places[item.Fix] = append(places[item.Fix], place)
	}
	for _, fix := range fixes {
		fmt.Fprintf(out, "<li class=\"grouped\">%d tables have no header row: <code class=\"location\">%s</code>"+
			"<br><span class=\"fix\">Fix, for each: %s</span></li>\n", len(places[fix]),
			html.EscapeString(strings.Join(places[fix], "; ")), html.EscapeString(fix))
	}
}

// writeReportTables lists the tables without header cells as the export found them.
func writeReportTables(out *strings.Builder, web map[string]any) {
	if web == nil {
		return
	}
	items := a11ylint.ReportTables(web)
	if len(items) == 0 {
		return
	}
	out.WriteString("<h3>" + html.EscapeString(kindTitle("table")) + "</h3>\n<ul class=\"items\">\n")
	writeKindItems(out, "table", items)
	out.WriteString("</ul>\n")
}

// writePictureMessages lists what each picture that holds text needs.
func writePictureMessages(out *strings.Builder, web *WebReport) {
	if web == nil {
		return
	}
	for _, row := range web.Structural {
		if row.Check != "images_of_text" || len(row.Messages) == 0 {
			continue
		}
		out.WriteString("<h2>Pictures that hold text</h2>\n<ul class=\"items pictures\">\n")
		for _, message := range row.Messages {
			out.WriteString("<li class=\"picture\">" + html.EscapeString(message) + "</li>\n")
		}
		out.WriteString("</ul>\n")
	}
}
