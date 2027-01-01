package evidence

import (
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// authorYearRecords: two items, alpha cited once, each anchor printing the given label text (nil
// records no printed text) under the counter TeX gave it.
func authorYearRecords(texts []any, numbers []string) []map[string]any {
	anchor := func(entry int64, key string) map[string]any {
		row := map[string]any{"entry": entry, "key": key, "number": numbers[entry-1]}
		if texts[entry-1] != nil {
			row["printed"] = map[string]any{"tex": numbers[entry-1], "text": texts[entry-1], "scripts": ""}
		}
		return row
	}
	records := []map[string]any{
		{"kind": "header", "protocol": "0.6", "collector": "0.6.1", "attempt": "unit", "pass": int64(2), "input": "unit",
			"engine": "unit", "adapter": "external", "extensions": []any{"external-math-0.1", "citations-0.1", "printed-0.1"}},
		citationEvent("bibliography_begin", map[string]any{"bibliography": int64(1)}),
		citationEvent("bibliography_entry", map[string]any{"bibliography": int64(1), "entry": int64(1), "key": "alpha"}),
		citationEvent("bibliography_anchor", anchor(1, "alpha")),
		citationEvent("bibliography_entry_end", map[string]any{"entry": int64(1)}),
		citationEvent("bibliography_entry", map[string]any{"bibliography": int64(1), "entry": int64(2), "key": "beta"}),
		citationEvent("bibliography_anchor", anchor(2, "beta")),
		citationEvent("bibliography_entry_end", map[string]any{"entry": int64(2)}),
		citationEvent("bibliography_end", map[string]any{"bibliography": int64(1)}),
		citationEvent("citation_call", map[string]any{"citation": int64(1), "requested": "alpha"}),
		citationEvent("citation_sorted", map[string]any{"citation": int64(1), "keys": "alpha"}),
		citationEvent("citation_link", map[string]any{"citation": int64(1), "citation_link": int64(1), "key": "alpha", "number": numbers[0]}),
		citationEvent("citation_link_end", map[string]any{"citation_link": int64(1)}),
		citationEvent("citation_end", map[string]any{"citation": int64(1)}),
		citationOwner(1, map[string]any{"citation": int64(1), "citation_link": int64(1)}),
		citationOwner(2, map[string]any{"bibliography_entry": int64(1)}),
		citationOwner(3, map[string]any{"bibliography_entry": int64(2)}),
		citationOccurrence(1), citationOccurrence(2), citationOccurrence(3),
		citationEvent("citation_retained", map[string]any{"citation": int64(1), "citation_link": int64(1), "owner": int64(1),
			"first": int64(1), "last": int64(1), "page": int64(1)}),
		citationEvent("bibliography_retained", map[string]any{"entry": int64(1), "owner": int64(2), "first": int64(1), "last": int64(1), "page": int64(1)}),
		citationEvent("bibliography_retained", map[string]any{"entry": int64(2), "owner": int64(3), "first": int64(1), "last": int64(1), "page": int64(1)}),
	}
	for index, row := range records {
		row["seq"] = int64(index + 1)
	}
	return records
}

func numbersOf(t *testing.T, report map[string]any, field string) []any {
	t.Helper()
	if report["status"] != "verified" {
		t.Fatalf("status = %v, diagnostics %v", report["status"], report["diagnostics"])
	}
	numbers := []any{}
	for _, row := range report[field].([]any) {
		numbers = append(numbers, row.(map[string]any)["number"])
	}
	return numbers
}

// An author-year list (natbib's \bibitem[\protect\citeauthoryear{...}], REVTeX's rmp; papers3:0599,
// papers5:1192) prints no label before its items: the collector records the printed text "" under
// TeX's counter. An entry's number is its printed label (decision 196, citations rule 2), so the
// document holds no number, and its links none either; the link's record still agrees with the
// item's counter, so no warning is raised.
func TestAnAuthorYearListHoldsNoNumbers(t *testing.T) {
	report := citationReportMap(t, authorYearRecords([]any{"", ""}, []string{"1", "2"}))
	if entries := numbersOf(t, report, "entries"); !canonjson.Equal(entries, []any{"", ""}) {
		t.Fatalf("entry numbers = %v, want none", entries)
	}
	if links := numbersOf(t, report, "links"); !canonjson.Equal(links, []any{""}) {
		t.Fatalf("link numbers = %v, want none", links)
	}
	if warnings := report["warnings"].([]any); len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}
}

// biblatex's author-year and author-title styles give an entry no label at all: its number is empty and nothing is unresolved.
// An empty number of natbib's belongs to an item merged under the one before it, and the first item has none before it.
func TestABiblatexListWithoutLabels(t *testing.T) {
	records := authorYearRecords([]any{nil, nil}, []string{"", ""})
	if report := citationReportMap(t, records); report["status"] == "verified" {
		t.Fatal("natbib's first item without a number is verified")
	}
	for _, row := range records {
		if _, sourced := row["source"]; sourced {
			row["source"] = biblatexSource
		}
	}
	report := citationReportMap(t, records)
	if entries, links := numbersOf(t, report, "entries"), numbersOf(t, report, "links"); !canonjson.Equal(entries, []any{"", ""}) || !canonjson.Equal(links, []any{""}) {
		t.Fatalf("numbers of entries %v and links %v, want none", entries, links)
	}
}

// A numbered list keeps the numbers it prints, and an anchor without printed text (an older
// stream) keeps TeX's number: only an observed empty label empties it.
func TestANumberedListKeepsItsPrintedNumbers(t *testing.T) {
	for _, texts := range [][]any{{"[1]", "[2]"}, {nil, nil}} {
		report := citationReportMap(t, authorYearRecords(texts, []string{"1", "2"}))
		if entries := numbersOf(t, report, "entries"); !canonjson.Equal(entries, []any{"1", "2"}) {
			t.Fatalf("printed %v: entry numbers = %v", texts, entries)
		}
		if links := numbersOf(t, report, "links"); !canonjson.Equal(links, []any{"1"}) {
			t.Fatalf("printed %v: link numbers = %v", texts, links)
		}
	}
}

// An entry merged into an item that prints no label (a REVTeX \cite{a,*b} under an author-year
// style) would leave a block two unlabelled entries own, which the document cannot tell from a
// wrong reading: the evidence is refused, and the citations degrade to text.
func TestAMergedEntryUnderAnUnlabelledItemIsRefused(t *testing.T) {
	records := authorYearRecords([]any{"", ""}, []string{"1", ""})
	_, err := CitationReport(records)
	checkRefusal(t, err, "Merged bibliography item under an item that prints no label", false)
}
