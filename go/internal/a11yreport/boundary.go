package a11yreport

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/a11ylint"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Inputs are what the page reports.
type Inputs struct {
	Root                       string
	Title, Main, Version, Date string
	Document                   map[string]any
	// TypedDocument is the typed paper document; when set it takes precedence over Document.
	TypedDocument *paperdoc.Document
	// Web is accessibility.json (nil when the page was not measured).
	Web map[string]any
	// TypedWeb is the typed accessibility.json report; when set it takes precedence over Web.
	TypedWeb *WebReport
	// EPUB tells whether the package was written; Tagged is the pdf-ua report (nil when not built).
	EPUB   bool
	Tagged ojson.Object
	// Accessible is whether the conversion ran with --accessible (pipeline.Options.Accessible): a standard
	// conversion's report withholds its claim (author decision, 2026-12-12), and the page says so.
	Accessible bool
	// Lint is the source lint's items; LintNote says why there are none to show, "" when it ran.
	Lint     []a11ylint.Item
	LintNote string
	// LintSummary says whether the export would earn the claim once the lint's items are done (a11ylint.ExportSummary), "" without one.
	LintSummary string
}

// resolveWeb returns the typed web report from TypedWeb or by decoding Web.
func resolveWeb(in Inputs) *WebReport {
	if in.TypedWeb != nil {
		return in.TypedWeb
	}
	if in.Web == nil {
		return nil
	}
	return decodeWeb(in.Web)
}

func decodeWeb(m map[string]any) *WebReport {
	report := &WebReport{
		Claim:  strOf(m["claim"]),
		Status: strOf(m["status"]),
		Reason: strOf(m["reason"]),
	}
	for _, value := range listOf(m, "open_items") {
		item, ok := value.(map[string]any)
		if !ok {
			stagefail.Fail("expected an object, got %T", value)
		}
		count, _ := canonjson.AsNumber(item["count"])
		report.OpenItems = append(report.OpenItems, OpenItem{
			Source:    ojson.ToS(item["source"]),
			ID:        ojson.ToS(item["id"]),
			Criterion: ojson.ToS(item["criterion"]),
			Count:     int64(count),
		})
	}
	for _, value := range listOf(m, "structural") {
		row, ok := value.(map[string]any)
		if !ok {
			stagefail.Fail("expected an object, got %T", value)
		}
		report.Structural = append(report.Structural, decodeStructuralRow(row))
	}
	return report
}

func decodeStructuralRow(row map[string]any) StructuralRow {
	count, _ := canonjson.AsNumber(row["count"])
	entry := StructuralRow{
		Check: ojson.ToS(row["check"]),
		Count: int64(count),
	}
	if headers, ok := row["headers"].(map[string]any); ok && len(headers) > 0 {
		entry.Headers = make(map[string]int, len(headers))
		for source, value := range headers {
			number, _ := canonjson.AsNumber(value)
			entry.Headers[source] = int(number)
		}
	}
	for _, value := range listOf(row, "items") {
		item, ok := value.(map[string]any)
		if message := ojson.ToS(item["message"]); ok && message != "" {
			entry.Messages = append(entry.Messages, message)
		}
	}
	for _, attested := range listOf(row, "attested") {
		caption, ok := attested.(map[string]any)
		if !ok {
			stagefail.Fail("expected an object, got %T", attested)
		}
		entry.Attested = append(entry.Attested, AttestedCaption{
			Key:  ojson.ToS(caption["key"]),
			File: ojson.ToS(caption["file"]),
			Line: fmt.Sprint(caption["line"]),
			Text: ojson.ToS(caption["text"]),
			Kind: ojson.ToS(caption["kind"]),
		})
	}
	return entry
}

func listOf(report map[string]any, key string) []any {
	list, _ := report[key].([]any)
	return list
}

func strOf(value any) string {
	text, _ := value.(string)
	return text
}

func resolveDocument(in Inputs) *paperdoc.Document {
	if in.TypedDocument != nil {
		return in.TypedDocument
	}
	if in.Document != nil {
		return paperdoc.FromMap(in.Document)
	}
	return nil
}

func documentLanguageSource(doc *paperdoc.Document) string {
	if doc == nil {
		return ""
	}
	return ojson.ToS(doc.Language["source"])
}

func figureProvenances(in Inputs) []string {
	raw := in.Document
	if raw == nil && in.TypedDocument != nil {
		raw = in.TypedDocument.Map()
	}
	if raw == nil {
		return nil
	}
	figures := figdesc.Figures(in.Root, raw)
	result := make([]string, len(figures))
	for index, figure := range figures {
		result[index] = figure.Provenance()
	}
	return result
}

func taggedField(obj ojson.Object, key string) string {
	return ojson.ToS(obj.Get(key))
}
