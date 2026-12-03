package reading

import (
	"testing"
)

// pageRecords are a stream's page records (type number), \thepage expanded as \label writes it (the legacy reading).
func pageRecords(records []map[string]any, printed ...string) []map[string]any {
	for index, text := range printed {
		records = append(records, map[string]any{"kind": "page", "type": "number", "page": int64(index + 1), "printed": text})
	}
	return records
}

// The page-number switch: a page whose printed number the collector observed is labelled with it (a bold \thepage
// prints "2", not the "\textbf {2}" \label writes); a page it did not observe keeps the legacy reading.
func TestPrintedPagesUseThePrintedNumber(t *testing.T) {
	records := pageRecords(factStream("page_number",
		map[string]any{"entity": int64(1), "printed": printedField("i")},
		map[string]any{"entity": int64(3), "printed": printedField(" 2 ")},
		map[string]any{"entity": int64(4), "printed": map[string]any{"unobserved": "undecoded glyphs"}},
		map[string]any{"entity": int64(9), "printed": printedField("7")},
	), "i", "1", `\textbf {2}`, "3")
	pages := printedPagesFromRecords(records)
	want := map[int64]string{1: "i", 2: "1", 3: "2", 4: "3"}
	if len(pages) != len(want) {
		t.Fatalf("pages %v, want %v", pages, want)
	}
	for page, label := range want {
		if pages[page] != label {
			t.Errorf("page %d: %q, want %q", page, pages[page], label)
		}
	}
}

// A stream without printed-0.1 keeps the legacy reading, \thepage as \label writes it, whatever facts it holds.
func TestPrintedPagesWithoutTheExtensionKeepTheLegacyReading(t *testing.T) {
	facts := factStream("page_number", map[string]any{"entity": int64(1), "printed": printedField("1")})
	facts[0]["extensions"] = []any{}
	pages := printedPagesFromRecords(pageRecords(facts, `\textbf {1}`))
	if pages[1] != `\textbf {1}` {
		t.Errorf("legacy page %q", pages[1])
	}
}

// Where both readings exist and differ, the printed number is used and the shadow lists the disagreement, which the
// reconcile stage reports as collector.printed_page_number.
func TestPageNumberDisagreementIsListed(t *testing.T) {
	records := pageRecords(factStream("page_number",
		map[string]any{"entity": int64(1), "printed": printedField("1")},
		map[string]any{"entity": int64(2), "printed": printedField("2")},
	), "1", `\textbf {2}`)
	shadow, ok := pageShadowFromRecords(records)
	if !ok || shadow.Disagree != 1 || len(shadow.Disagreements) != 1 {
		t.Fatalf("shadow %+v", shadow.Shadow)
	}
	want := Disagreement{What: "page 2", Derived: `\textbf {2}`, Printed: "2"}
	if shadow.Disagreements[0] != want {
		t.Errorf("disagreement %+v, want %+v", shadow.Disagreements[0], want)
	}
	if printedPagesFromRecords(records)[2] != "2" {
		t.Errorf("the printed number is used: %q", printedPagesFromRecords(records)[2])
	}
}
