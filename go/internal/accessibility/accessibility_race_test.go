package accessibility_test

import (
	"encoding/json"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/accessibility"
)

func raceAxe() map[string]any {
	return map[string]any{
		"axe": "4.10", "pages": int64(2), "tags": []any{"wcag2a"},
		"themes": map[string]any{
			"light": []any{map[string]any{"id": "contrast", "impact": "serious", "count": int64(3),
				"nodes": []any{map[string]any{"target": []any{"#main"}, "failure": "low contrast"}}}},
			"dark": []any{
				map[string]any{"id": "contrast", "count": int64(1)},
				map[string]any{"id": "label", "count": int64(2)},
			},
		},
	}
}

func raceStructural() []any {
	return []any{
		map[string]any{"check": "language_declared", "criterion": "3.1.1", "status": "gap", "count": int64(1)},
		map[string]any{"check": "table_headers", "criterion": "1.3.1", "status": "pass", "count": int64(0)},
	}
}

func TestConcurrentAxeDecodeReportAndNodes(t *testing.T) {
	rawAxe, rawRows := raceAxe(), raceStructural()
	typedRows := []accessibility.StructuralRow{
		{Check: "language_declared", Criterion: "3.1.1", Status: "gap", Count: 1},
		{Check: "table_headers", Criterion: "1.3.1", Status: "pass"},
	}
	baseline, err := accessibility.Report("measured", "", rawAxe, rawRows)
	if err != nil {
		t.Fatal(err)
	}
	if baseline["claim"] != nil {
		t.Fatalf("a gap claimed conformance: %v", baseline["claim"])
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				axe, failure := accessibility.AxeFromRecord(rawAxe)
				if failure != nil {
					t.Errorf("AxeFromRecord: %v", failure)
					return
				}
				nodes, failure := accessibility.Nodes(rawAxe)
				if failure != nil || nodes != 6 {
					t.Errorf("Nodes = %d, %v; want 6", nodes, failure)
					return
				}
				report, failure := accessibility.Report("measured", "", rawAxe, rawRows)
				if failure != nil || report["claim"] != nil {
					t.Errorf("Report = %v, %v; want no claim", report["claim"], failure)
					return
				}
				built, failure := accessibility.ReportTyped("measured", "", axe, typedRows)
				if failure != nil {
					t.Errorf("ReportTyped: %v", failure)
					return
				}
				nodes, rules, gaps, failure := built.Violations()
				if failure != nil || nodes != 6 || rules != 2 || gaps != 1 {
					t.Errorf("Violations = %d %d %d, %v; want 6 2 1", nodes, rules, gaps, failure)
					return
				}
				record := built.Record()
				if record["status"] != "measured" || record["target"] != "WCAG 2.2 AA" {
					t.Errorf("record = %v", record)
					return
				}
				if rows, ok := record["structural"].([]any); !ok || len(rows) != 2 {
					t.Errorf("encoded structural rows = %v", record["structural"])
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestMalformedAxeAndStructuralInputs(t *testing.T) {
	var malformed map[string]any
	if err := json.Unmarshal([]byte(`{"themes":{"light":[1]}}`), &malformed); err != nil {
		t.Fatal(err)
	}
	if _, err := accessibility.AxeFromRecord(malformed); err == nil {
		t.Error("a numeric violation was accepted")
	}
	if _, err := accessibility.Report("measured", "", malformed, nil); err == nil {
		t.Error("Report accepted a malformed axe record")
	}
	if nodes, err := accessibility.Nodes(map[string]any{"themes": map[string]any{"light": []any{false}}}); nodes != 0 || err == nil {
		t.Errorf("Nodes = %d, %v; want a refusal", nodes, err)
	}
	if _, err := accessibility.Report("unverified", "offline", nil, []any{"not a row"}); err == nil {
		t.Error("Report accepted a non-object structural row")
	}
	if _, err := accessibility.StructuralFromRecord("../../..", map[string]any{}, nil, t.TempDir(), false); err == nil {
		t.Error("StructuralFromRecord accepted a document without nodes")
	}
	if _, err := accessibility.StructuralFromRecord("../../..", map[string]any{"nodes": map[string]any{}, "block_order": "orders"}, nil, t.TempDir(), false); err == nil {
		t.Error("StructuralFromRecord accepted a non-array block order")
	}

	// Missing fields are the absent measurement, not a failure: no axe result, no rows.
	if axe, err := accessibility.AxeFromRecord(nil); axe != nil || err != nil {
		t.Errorf("AxeFromRecord(nil) = %v, %v", axe, err)
	}
	if nodes, err := accessibility.Nodes(nil); nodes != 0 || err != nil {
		t.Errorf("Nodes(nil) = %d, %v", nodes, err)
	}
	report, err := accessibility.Report("measured", "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	items, ok := report["open_items"].([]any)
	if !ok || len(items) != 0 || report["claim"] != nil {
		t.Errorf("empty report: items %v, claim %v", report["open_items"], report["claim"])
	}
}
