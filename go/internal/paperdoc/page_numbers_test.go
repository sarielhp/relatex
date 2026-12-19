package paperdoc

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mediamodel"
)

func testMinimalDoc(pageNumbers map[int64]string) *Document {
	identity := Identity{ID: new("test"), InputSHA256: strings.Repeat("a", 64)}
	rootID := (&builder{identity: identity}).uid("main", int64(0))
	return &Document{
		SchemaVersion: "paper-0.1", Profile: "paper-reading-diagnostic-v1", Status: "diagnostic", Qualified: false,
		Identity: identity,
		Root:     rootID, Metadata: &Metadata{Status: new("unavailable")},
		Nodes: map[string]*Node{rootID: {
			ID: rootID, Type: "document", Children: []string{},
			Provenance: Provenance{InspectionKey: "context:0", SourceHint: "unavailable"},
		}},
		MainBlockOrder: []string{}, NoteOrder: []string{}, BlockOrder: []string{},
		Labels: map[string]*Label{}, UnverifiedRequirements: slices.Clone(gapsTyped),
		Assets:      &mediamodel.Inventory{Status: "unverified"},
		PageNumbers: pageNumbers,
	}
}

func TestPageNumbersRoundTripAndSchema(t *testing.T) {
	pages := map[int64]string{1: "i", 2: "ii", 3: "1", 4: "2"}
	doc := testMinimalDoc(pages)
	root := filepath.Join("..", "..", "..")
	if err := Check(doc, root); err != nil {
		t.Fatalf("schema check failed: %v", err)
	}
	raw := doc.Map()
	round := FromMap(raw)
	if !maps.Equal(round.PageNumbers, pages) {
		t.Fatalf("round-trip PageNumbers = %v, want %v", round.PageNumbers, pages)
	}
	if _, hasExtra := round.Extra["page_numbers"]; hasExtra {
		t.Fatalf("page_numbers leaked into Extra: %v", round.Extra)
	}

	empty := testMinimalDoc(nil)
	if err := Check(empty, root); err != nil {
		t.Fatalf("empty schema check failed: %v", err)
	}
	if _, present := empty.Map()["page_numbers"]; present {
		t.Fatalf("empty PageNumbers should omit page_numbers key")
	}
}

func TestPageNumbersInvalidKeysStayInExtra(t *testing.T) {
	raw := testMinimalDoc(nil).Map()
	raw["page_numbers"] = map[string]any{"0": "x"}
	round := FromMap(raw)
	if round.PageNumbers != nil {
		t.Fatalf("expected nil PageNumbers for non-positive key, got %v", round.PageNumbers)
	}
	if _, ok := round.Extra["page_numbers"]; !ok {
		t.Fatalf("expected invalid page_numbers to remain in Extra for lossless round-trip")
	}
	raw["page_numbers"] = map[string]any{"01": "1"}
	if round = FromMap(raw); round.PageNumbers != nil {
		t.Fatalf("expected nil PageNumbers for non-canonical key, got %v", round.PageNumbers)
	}
	raw["page_numbers"] = map[string]any{"1": int64(1)}
	if round = FromMap(raw); round.PageNumbers != nil {
		t.Fatalf("expected nil PageNumbers for non-string value, got %v", round.PageNumbers)
	}
}

func TestDecodePageNumbersFromTypedRowsAndPrintedFacts(t *testing.T) {
	typed := []map[string]any{
		{"kind": "page", "type": "total", "source": "totpages-2.00"},
		{"kind": "page", "type": "number", "page": int64(1), "printed": "i"},
		{"kind": "page", "type": "number", "page": int64(2), "printed": `\textbf{ii}`},
		{"kind": "page", "type": "number", "page": int64(3), "printed": "1"},
		{"kind": "page", "type": "number", "page": int64(4), "printed": "2"},
	}
	diags := []map[string]any{
		{"kind": "diagnostic", "code": "printed_fact", "role": "page_number", "entity": int64(2), "printed": map[string]any{"text": "ii"}},
		{"kind": "diagnostic", "code": "printed_fact", "role": "page_number", "entity": int64(2), "printed": map[string]any{"text": "IGNORED"}},
		{"kind": "diagnostic", "code": "printed_fact", "role": "page_number", "entity": int64(3), "printed": map[string]any{"text": "[endnote1]"}},
		{"kind": "diagnostic", "code": "printed_fact", "role": "page_number", "entity": int64(4), "printed": map[string]any{"unobserved": "unnumbered"}},
		{"kind": "diagnostic", "code": "printed_fact", "role": "page_number", "entity": int64(9), "printed": map[string]any{"text": "9"}},
	}
	got := decodePageNumbers(typed, diags)
	want := map[int64]string{1: "i", 2: "ii", 3: "1", 4: ""}
	if !maps.Equal(got, want) {
		t.Fatalf("decodePageNumbers = %v, want %v", got, want)
	}

	dup := append(slices.Clone(typed), map[string]any{"kind": "page", "type": "number", "page": int64(1), "printed": "dup"})
	if got := decodePageNumbers(dup, nil); got != nil {
		t.Fatalf("duplicate page should return nil, got %v", got)
	}
	bad := []map[string]any{{"kind": "page", "type": "number", "page": int64(0), "printed": "0"}}
	if got := decodePageNumbers(bad, nil); got != nil {
		t.Fatalf("non-positive page should return nil, got %v", got)
	}
}
