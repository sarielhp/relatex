package a11yreport

import (
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/ojson"
)

// raceInputs is a measured report with one structural gap, an attested caption, a data table
// header and a conforming tagged PDF, so every table of the page is written.
func raceInputs() Inputs {
	web := map[string]any{
		"status": "measured",
		"claim":  htmlkit.WCAGClaim,
		"open_items": []any{
			map[string]any{"source": "structural", "id": "table_headers", "criterion": "1.3.1", "count": int64(1)},
		},
		"structural": []any{
			map[string]any{"check": "table_headers", "count": int64(2),
				"headers": map[string]any{"tagging": int64(1), "bold": int64(1)},
				"attested": []any{
					map[string]any{"key": "fig:a", "file": "main.tex", "line": int64(7), "text": "a disk", "kind": "author"},
				}},
		},
	}
	return Inputs{
		Title: "Race", Main: "main.tex", Version: "1.0", Date: "2026-12-03",
		Web: web, EPUB: true,
		Tagged: ojson.Object{
			{"status", "conforming"}, {"file", "race.pdf"},
			{"identification", ojson.Object{{"pdfuaid", "kept"}}},
		},
	}
}

func TestConcurrentPageClaimsAndProvenance(t *testing.T) {
	in := raceInputs()
	page := Page(in)
	claims := Claims(in)
	if len(claims) != 3 || claims[0].Reached != htmlkit.WCAGClaim || claims[1].Reached != EPUBClaim || claims[2].Reached != "PDF/UA-2" {
		t.Fatalf("baseline claims: %+v", claims)
	}
	rows := ProvenanceRows(in)
	if rows[2].Counts["source"] != 1 || rows[2].Counts["inferred"] != 1 || rows[2].Counts["none"] != 2 {
		t.Fatalf("baseline table counts: %v", rows[2].Counts)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 25 {
				if got := Page(in); got != page {
					t.Errorf("concurrent page differs from the sequential page")
					return
				}
				got := Claims(in)
				if len(got) != 3 || got[0].Reached != htmlkit.WCAGClaim || got[1].Reached != EPUBClaim || got[2].Reached != "PDF/UA-2" {
					t.Errorf("concurrent claims: %+v", got)
					return
				}
				counts := ProvenanceRows(in)[2].Counts
				if counts["source"] != 1 || counts["inferred"] != 1 || counts["none"] != 2 {
					t.Errorf("concurrent table counts: %v", counts)
					return
				}
			}
		})
	}
	wg.Wait()
	if !strings.Contains(page, "table header rows") && !strings.Contains(page, "Data tables with header cells") {
		t.Errorf("the page no longer names the table check")
	}
}

func TestEmptyAndMalformedReportInputs(t *testing.T) {
	cases := []struct {
		name string
		in   Inputs
	}{
		{"empty", Inputs{}},
		{"nil lists", Inputs{Web: map[string]any{"status": "unverified", "open_items": nil, "structural": nil}}},
		{"wrong scalar types", Inputs{Title: "<unsafe & title>",
			Web: map[string]any{"claim": int64(1), "status": false, "reason": nil,
				"open_items": "not a list", "structural": map[string]any{"check": "table_headers"}},
			Tagged: ojson.Object{{"status", int64(3)}}}},
		{"rows missing fields", Inputs{Web: map[string]any{"status": "measured",
			"open_items": []any{map[string]any{}, map[string]any{"source": "axe", "id": "rule", "count": "two"}},
			"structural": []any{map[string]any{}, map[string]any{"check": "table_headers", "headers": "none"}}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page := Page(tc.in)
			if !strings.Contains(page, "<h1>Accessibility report") {
				t.Errorf("page lacks its heading: %s", page[:min(len(page), 200)])
			}
			if strings.Contains(page, "<script") {
				t.Error("the report page holds a script")
			}
			if claims := Claims(tc.in); len(claims) != 3 {
				t.Errorf("claims = %+v", claims)
			}
			if rows := ProvenanceRows(tc.in); len(rows) != 3 {
				t.Errorf("provenance rows = %+v", rows)
			}
		})
	}
	if page := Page(Inputs{Title: "<unsafe & title>"}); !strings.Contains(page, "&lt;unsafe &amp; title&gt;") {
		t.Error("the title is not escaped")
	}
}
