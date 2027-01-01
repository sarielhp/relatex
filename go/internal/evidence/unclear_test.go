package evidence

import "testing"

// A citation of which the records do not tell the entry loses its own link, and the others keep theirs.
func TestAnUnclearCitationLosesItsOwnLink(t *testing.T) {
	entry := func(id, list int64, key string) []map[string]any {
		return []map[string]any{
			citationEvent("bibliography_entry", map[string]any{"bibliography": list, "entry": id, "key": key}),
			citationEvent("bibliography_anchor", map[string]any{"entry": id, "key": key, "number": "1"}),
			citationEvent("bibliography_entry_end", map[string]any{"entry": id}),
		}
	}
	cite := func(id int64, key string) []map[string]any {
		return []map[string]any{
			citationEvent("citation_call", map[string]any{"citation": id, "requested": key}),
			citationEvent("citation_sorted", map[string]any{"citation": id, "keys": key}),
			citationEvent("citation_link", map[string]any{"citation": id, "citation_link": id, "key": key, "number": "1"}),
			citationEvent("citation_link_end", map[string]any{"citation_link": id}),
			citationEvent("citation_end", map[string]any{"citation": id}),
			citationOwner(id, map[string]any{"citation": id, "citation_link": id}),
			citationOccurrence(id),
			citationEvent("citation_retained", map[string]any{"citation": id, "citation_link": id, "owner": id, "first": int64(1), "last": int64(1), "page": int64(1)}),
		}
	}
	kept := func(id int64) []map[string]any { // the item of an entry in the document
		return []map[string]any{
			citationOwner(10+id, map[string]any{"bibliography_entry": id}), citationOccurrence(10 + id),
			citationEvent("bibliography_retained", map[string]any{"entry": id, "owner": 10 + id, "first": int64(1), "last": int64(1), "page": int64(1)}),
		}
	}
	records := []map[string]any{{"kind": "header", "protocol": "0.6", "collector": "0.6.1", "attempt": "unit", "pass": int64(2), "input": "unit",
		"engine": "unit", "adapter": "external", "extensions": []any{"external-math-0.1", "citations-0.1"}}}
	list := func(id int64, items ...[]map[string]any) {
		records = append(records, citationEvent("bibliography_begin", map[string]any{"bibliography": id}))
		for _, item := range items {
			records = append(records, item...)
		}
		records = append(records, citationEvent("bibliography_end", map[string]any{"bibliography": id}))
	}
	list(1, entry(1, 1, "twice"), entry(2, 1, "once"))
	list(2, entry(3, 2, "twice"), entry(4, 2, "lost"))
	for _, rows := range [][]map[string]any{cite(1, "twice"), cite(2, "once"), cite(3, "lost"), kept(1), kept(2), kept(3)} {
		records = append(records, rows...)
	}
	for index, row := range records {
		row["seq"] = int64(index + 1)
	}
	report := citationReportMap(t, records)
	links := report["links"].([]any)
	if report["status"] != "verified" || len(links) != 1 || links[0].(map[string]any)["key"] != "once" {
		t.Fatalf("status %v, links %v", report["status"], links)
	}
	unclear := []any{}
	for _, warning := range report["warnings"].([]any) {
		if row := warning.(map[string]any); row["code"] == "citation_key_unclear" {
			unclear = append(unclear, row["key"])
		}
	}
	if len(unclear) != 2 || unclear[0] != "twice" || unclear[1] != "lost" {
		t.Fatalf("unclear %v", unclear)
	}
}
