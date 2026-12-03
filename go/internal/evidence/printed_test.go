package evidence

import "testing"

func TestObservedPrintedFoldsTextAndKeepsScripts(t *testing.T) {
	record := map[string]any{"printed": map[string]any{"text": " Pτ  A′ ", "scripts": "-_-"}}
	printed, ok := ObservedPrinted(record)
	if !ok || printed.Text != "Pτ A'" || printed.Scripts != "-_-" {
		t.Errorf("ObservedPrinted = %+v, %v", printed, ok)
	}
}

func TestObservedPrintedIsFalseWithoutAnObservation(t *testing.T) {
	for name, record := range map[string]map[string]any{
		"no field":   {"number": "3"},
		"unobserved": {"printed": map[string]any{"unobserved": "no probe"}},
	} {
		if _, ok := ObservedPrinted(record); ok {
			t.Errorf("%s: observed", name)
		}
	}
}

// A label that printed nothing has no number to prefer; a note mark that printed nothing is observed.
func TestPrintedNumberNeedsText(t *testing.T) {
	empty := map[string]any{"printed": map[string]any{"text": ""}}
	if _, ok := ObservedPrinted(empty); !ok {
		t.Error("an empty text is an observation")
	}
	if _, ok := PrintedNumber(empty); ok {
		t.Error("an empty text is no label number")
	}
}

// A probe's unresolved-reference placeholder ([endnote38], endnotes' \endnotemark) is no observation; real
// bracketed marks are.
func TestObservedPrintedRefusesUnresolvedReferenceForms(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"[endnote38]", false}, {" [endnote38] ", false}, {"[1]", true}, {"[a]", true},
		{"[12]", true}, {"*", true}, {"endnote38", true},
	}
	for _, c := range cases {
		_, ok := ObservedPrinted(map[string]any{"printed": map[string]any{"text": c.text}})
		if ok != c.want {
			t.Errorf("%q observed = %v, want %v", c.text, ok, c.want)
		}
	}
}

// Step 7 facts: an observed text (folded), an observed "prints none" (unnumbered) as an empty text; a fact the probe
// did not observe, a fact of another role and every fact of a stream without printed-0.1 are absent.
func TestObservedFactsKeepObservationsOnly(t *testing.T) {
	fact := func(entity int64, role string, printed map[string]any) map[string]any {
		return map[string]any{"kind": "diagnostic", "code": "printed_fact", "role": role, "entity": entity, "printed": printed}
	}
	records := []map[string]any{{"kind": "header", "adapter": "external", "protocol": "0.6", "extensions": []any{"printed-0.1"}},
		fact(1, "heading_number", map[string]any{"text": " 2.1 "}), fact(2, "heading_number", map[string]any{"unobserved": "unnumbered"}),
		fact(3, "heading_number", map[string]any{"unobserved": "no probe"}), fact(4, "page_number", map[string]any{"text": "iv"})}
	facts := observedHeadingFacts(t, records)
	if len(facts) != 2 || facts["1"].Text != "2.1" || facts["2"] != (Printed{}) {
		t.Errorf("facts %+v", facts)
	}
	records[0]["extensions"] = []any{}
	if facts := observedHeadingFacts(t, records); len(facts) != 0 {
		t.Errorf("without the extension: %+v", facts)
	}
}

// The heading-number switch: a heading's semantics carry the number the collector saw it print (its trailing period
// aside), "" when it was observed unnumbered, and nothing when the probe did not observe it or the stream has no
// printed-0.1 (the readers then derive it from the heading's text).
func TestSemanticReportCarriesThePrintedHeadingNumber(t *testing.T) {
	heading := func(entity int64) map[string]any {
		return map[string]any{"kind": "heading", "type": "context", "entity": entity, "counter": "section", "level": int64(1)}
	}
	fact := func(entity int64, printed map[string]any) map[string]any {
		return map[string]any{"kind": "diagnostic", "code": "printed_fact", "role": "heading_number", "entity": entity, "printed": printed}
	}
	// A chapter or part prints its number after a name: it is read with paperdoc.ChapterNumber.
	chapter := func(entity int64, counter string) map[string]any {
		return map[string]any{"kind": "heading", "type": "context", "entity": entity, "counter": counter, "level": int64(0)}
	}
	records := []map[string]any{{"kind": "header", "adapter": "external", "protocol": "0.6", "extensions": []any{"printed-0.1"}},
		heading(1), heading(2), heading(3), fact(1, map[string]any{"text": "IV."}), fact(2, map[string]any{"unobserved": "unnumbered"}),
		fact(3, map[string]any{"unobserved": "no probe"}),
		chapter(4, "chapter"), chapter(5, "part"), chapter(6, "part"), fact(4, map[string]any{"text": "Chapter 1"}),
		fact(5, map[string]any{"text": "Part IV"}), fact(6, map[string]any{"text": "Part B."})}
	report := semanticReportMap(t, records)
	for key, want := range map[string]any{"1": "IV", "2": "", "3": nil, "4": "1", "5": "Part IV", "6": "B"} {
		if got := report[key].(map[string]any)["printed_number"]; got != want {
			t.Errorf("heading %s: printed_number %#v, want %#v", key, got, want)
		}
	}
	records[0]["extensions"] = []any{}
	if _, found := semanticReportMap(t, records)["1"].(map[string]any)["printed_number"]; found {
		t.Error("a stream without printed-0.1 carries no printed number")
	}
}

// The theorem-head switch: a theorem's semantics carry the head the collector saw it print (folded), "" for a head
// observed empty, and nothing when the probe did not observe it or the stream has no printed-0.1.
func TestSemanticReportCarriesThePrintedTheoremHead(t *testing.T) {
	theorem := func(entity int64) map[string]any {
		return map[string]any{"kind": "theorem", "type": "context", "entity": entity, "title": "Lemma"}
	}
	fact := func(entity int64, printed map[string]any) map[string]any {
		return map[string]any{"kind": "diagnostic", "code": "printed_fact", "role": "theorem_head", "entity": entity, "printed": printed}
	}
	records := []map[string]any{{"kind": "header", "adapter": "external", "protocol": "0.6", "extensions": []any{"printed-0.1"}},
		theorem(1), theorem(2), theorem(3), fact(1, map[string]any{"text": "▶ Lemma 2.1 (Mertens’ lemma)."}),
		fact(2, map[string]any{"text": ""}), fact(3, map[string]any{"unobserved": "no probe"})}
	report := semanticReportMap(t, records)
	for key, want := range map[string]any{"1": "▶ Lemma 2.1 (Mertens' lemma).", "2": "", "3": nil} {
		if got := report[key].(map[string]any)["printed_head"]; got != want {
			t.Errorf("theorem %s: printed_head %#v, want %#v", key, got, want)
		}
	}
	records[0]["extensions"] = []any{}
	if _, found := semanticReportMap(t, records)["1"].(map[string]any)["printed_head"]; found {
		t.Error("a stream without printed-0.1 carries no printed head")
	}
}

// The caption-head switch: a caption whose head the collector saw print gets an entry of kind caption carrying it
// ("" for \caption*); one it says is unnumbered, one it did not observe and any caption of a stream without
// printed-0.1 get none.
func TestSemanticReportCarriesThePrintedCaptionHead(t *testing.T) {
	fact := func(entity int64, printed map[string]any) map[string]any {
		return map[string]any{"kind": "diagnostic", "code": "printed_fact", "role": "caption_head", "entity": entity, "printed": printed}
	}
	records := []map[string]any{{"kind": "header", "adapter": "external", "protocol": "0.6", "extensions": []any{"printed-0.1"}},
		fact(1, map[string]any{"text": "Figure  1.1"}), fact(2, map[string]any{"text": ""}), fact(3, map[string]any{"unobserved": "unnumbered"}),
		fact(4, map[string]any{"unobserved": "no probe"})}
	report := semanticReportMap(t, records)
	if got := report["1"].(map[string]any); got["kind"] != "caption" || got["printed_head"] != "Figure 1.1" || got["entity"] != int64(1) {
		t.Errorf("caption 1: %v", got)
	}
	if got := report["2"].(map[string]any)["printed_head"]; got != "" {
		t.Errorf("caption 2: %#v", got)
	}
	for _, key := range []string{"3", "4"} {
		if _, found := report[key]; found {
			t.Errorf("caption %s has an entry", key)
		}
	}
	records[0]["extensions"] = []any{}
	if len(semanticReportMap(t, records)) != 0 {
		t.Error("a stream without printed-0.1 carries no printed caption head")
	}
}

func observedHeadingFacts(t *testing.T, records []map[string]any) map[string]Printed {
	t.Helper()
	facts, err := ReadPrintedFacts(records)
	if err != nil {
		t.Fatal(err)
	}
	return ObservedFactsTyped(true, facts, "heading_number")
}

func semanticReportMap(t *testing.T, records []map[string]any) map[string]any {
	t.Helper()
	report, err := SemanticReport(records)
	if err != nil {
		t.Fatal(err)
	}
	return report.Map()
}
