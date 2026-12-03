package evidence

import (
	"maps"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

func citationEvent(code string, fields map[string]any) map[string]any {
	row := map[string]any{"kind": "diagnostic", "code": code, "source": "latex-command-hooks"}
	maps.Copy(row, fields)
	return row
}

func citationOwner(id int64, metadata map[string]any) map[string]any {
	item := map[string]any{"type": "text", "text": "1", "space": ""}
	maps.Copy(item, metadata)
	return map[string]any{"kind": "flow_candidate", "owner": id, "entity": int64(0), "role": "paragraph", "group": "paragraph",
		"items": []any{item}}
}

func citationOccurrence(id int64) map[string]any {
	return map[string]any{"kind": "flow_occurrence", "owner": id, "first": int64(1), "last": int64(1), "page": int64(1)}
}

// Two \bibitem{alpha}: LaTeX numbers alpha's citations with the last item, 2. Each item keeps
// its own number, and the citation targets the last one (third cohort 563, 841).
func TestRepeatedBibliographyKeyCitesTheLastItem(t *testing.T) {
	records := []map[string]any{
		{"kind": "header", "protocol": "0.6", "collector": "0.6.1", "attempt": "unit", "pass": int64(2), "input": "unit",
			"engine": "unit", "adapter": "external", "extensions": []any{"external-math-0.1", "citations-0.1"}},
		citationEvent("bibliography_begin", map[string]any{"bibliography": int64(1)}),
		citationEvent("bibliography_entry", map[string]any{"bibliography": int64(1), "entry": int64(1), "key": "alpha"}),
		citationEvent("bibliography_anchor", map[string]any{"entry": int64(1), "key": "alpha", "number": "1"}),
		citationEvent("bibliography_entry_end", map[string]any{"entry": int64(1)}),
		citationEvent("bibliography_entry", map[string]any{"bibliography": int64(1), "entry": int64(2), "key": "alpha"}),
		citationEvent("bibliography_anchor", map[string]any{"entry": int64(2), "key": "alpha", "number": "2"}),
		citationEvent("bibliography_entry_end", map[string]any{"entry": int64(2)}),
		citationEvent("bibliography_end", map[string]any{"bibliography": int64(1)}),
		citationEvent("citation_call", map[string]any{"citation": int64(1), "requested": "alpha"}),
		citationEvent("citation_sorted", map[string]any{"citation": int64(1), "keys": "alpha"}),
		citationEvent("citation_link", map[string]any{"citation": int64(1), "citation_link": int64(1), "key": "alpha", "number": "2"}),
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
	report := citationReportMap(t, records)
	if report["status"] != "verified" {
		t.Fatalf("status = %v, diagnostics %v", report["status"], report["diagnostics"])
	}
	entries := report["entries"].([]any)
	if len(entries) != 2 || entries[0].(map[string]any)["number"] != "1" || entries[1].(map[string]any)["number"] != "2" {
		t.Fatalf("entries = %v", entries)
	}
	call := report["calls"].([]any)[0].(map[string]any)
	if !canonjson.Equal(call["targets"].([]any), []any{int64(2)}) {
		t.Fatalf("targets = %v", call["targets"])
	}
	warnings := report["warnings"].([]any)
	if len(warnings) != 1 || warnings[0].(map[string]any)["code"] != "bibliography_key_repeated" {
		t.Fatalf("warnings = %v", warnings)
	}
}

func citationReportMap(t *testing.T, records []map[string]any) map[string]any {
	t.Helper()
	report, err := CitationReport(records)
	if err != nil {
		t.Fatal(err)
	}
	return report.Map()
}

// alpha's \etalchar{+} records a superscript formula in the label: FHM{$^{+}$}20 prints FHM+20
// (third cohort 660, 853).
func TestPrintedLabelReadsSuperscriptFormula(t *testing.T) {
	cases := map[string]string{"FHM{$^{+}$}20": "FHM+20", "Sz{é}20": "Szé20", "AB$^*$01": "AB*01", "12": "12"}
	for recorded, want := range cases {
		if got := printedLabel(recorded); got != want {
			t.Errorf("printedLabel(%q) = %q, want %q", recorded, got, want)
		}
	}
}

// REVTeX 4 allows a note in a key list, \cite{[{Supplementary material at}] supp}; the note may hold
// commas and braces and is no key (arXiv 1501.07799).
func TestKeyNotesAreNotKeys(t *testing.T) {
	for text, want := range map[string][]string{
		"[{Supplementary\nmatrial at}] supp": {"supp"},
		`[{see {\em x}, p. 3}] a,b`:          {"a", "b"},
		"a,b":                                {"a", "b"},
		",a":                                 {"a"},
		"a,,b,":                              {"a", "b"},
	} {
		got, err := citationKeys(text)
		if err != nil {
			t.Fatalf("citationKeys(%q) failed: %v", text, err)
		}
		if len(got) != len(want) {
			t.Fatalf("citationKeys(%q) = %q, want %q", text, got, want)
		}
		for index := range want {
			if got[index] != want[index] {
				t.Errorf("citationKeys(%q) = %q, want %q", text, got, want)
			}
		}
	}
}
