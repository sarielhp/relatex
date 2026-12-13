package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/accessibility"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/ojson"
)

// followClaim ties the page's status notice to accessibility.json's claim (decision 196, item 12):
// a verified (accessible) conversion's page drops the diagnostic wording and the report keeps its claim
// unchanged; a page that still carries the diagnostic notice after the replacement (here, a
// second notice the replacement does not reach) has the report's claim withdrawn, so neither
// the page nor accessibility.json states conformance. A standard conversion's report carries no claim
// (writeAccessibility withholds it: no WCAG claim without --accessible, author decision 2026-12-12), and
// followClaim on such a report leaves both page and report untouched.
func TestFollowClaimNoticeAndReportAgree(t *testing.T) {
	setup := func(t *testing.T, page string) string {
		t.Helper()
		root := t.TempDir()
		writeOrdered(filepath.Join(root, "accessibility.json"), ojson.Object{
			{"schema_version", "accessibility-0.1"}, {"status", "measured"}, {"claim", htmlkit.WCAGClaim}})
		if err := os.MkdirAll(filepath.Join(root, "html"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "html", "index.html"), []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
		return root
	}
	claim := func(t *testing.T, root string) any {
		t.Helper()
		report, ok := readJSONMap(filepath.Join(root, "accessibility.json"))
		if !ok {
			t.Fatal("accessibility.json unreadable")
		}
		return report["claim"]
	}
	page := func(t *testing.T, root string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, "html", "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	verified := setup(t, "<header>"+htmlkit.DiagnosticNotice+"</header>")
	(&conversion{}).followClaim(verified)
	if got := page(t, verified); strings.Contains(got, "Diagnostic") || !strings.Contains(got, htmlkit.ClaimedNotice) {
		t.Errorf("verified page: %s", got)
	}
	if got := claim(t, verified); got != htmlkit.WCAGClaim {
		t.Errorf("verified report claim = %v, want %q", got, htmlkit.WCAGClaim)
	}

	diagnostic := setup(t, "<header>"+htmlkit.DiagnosticNotice+htmlkit.DiagnosticNotice+"</header>")
	(&conversion{}).followClaim(diagnostic)
	if got := page(t, diagnostic); !strings.Contains(got, htmlkit.DiagnosticNotice) {
		t.Errorf("diagnostic page lost its notice: %s", got)
	}
	if got := claim(t, diagnostic); got != nil {
		t.Errorf("diagnostic report claim = %v, want nil", got)
	}

	// A standard conversion's page carries no notice (amendment of 2026-12-12) and its report carries no claim
	// (writeAccessibility withholds it, amendment of 2026-12-12 below): followClaim leaves both untouched.
	standard := setup(t, `<header><p class="page-links"><a href="#contents">Contents</a></p></header>`)
	// The report writeAccessibility writes for a standard conversion: measured, claim withheld.
	if err := os.WriteFile(filepath.Join(standard, "accessibility.json"),
		[]byte(`{"schema_version":"accessibility-0.1","status":"measured","claim":null,"structural":[],"open_items":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	(&conversion{}).followClaim(standard)
	if got := page(t, standard); strings.Contains(got, `role="status"`) {
		t.Errorf("standard page gained a notice: %s", got)
	}
	if got := claim(t, standard); got != nil {
		t.Errorf("standard report claim = %v, want nil (no WCAG claim without --accessible)", got)
	}
}

// A conversion makes no WCAG conformance claim unless it runs with --accessible (author decision,
// 2026-12-12): accessibilityRecord withholds the claim a clean measurement earned on a standard
// conversion and keeps it on an accessible one; the measurement rows are unchanged either way.
func TestAccessibilityRecordWithholdsClaimWithoutAccessible(t *testing.T) {
	claim := htmlkit.WCAGClaim
	measured := accessibility.ReportDoc{SchemaVersion: accessibility.SchemaVersion, Status: "measured", Target: "WCAG 2.2 AA",
		LegalBar: "WCAG 2.1 AA", Claim: &claim, Structural: []accessibility.StructuralRow{{Check: "landmarks", Status: "pass"}},
		OpenItems: []accessibility.OpenItem{}}
	standard := (&conversion{}).accessibilityRecord(measured)
	if standard["claim"] != nil {
		t.Errorf("standard record claim = %v, want nil", standard["claim"])
	}
	if standard["status"] != "measured" || len(standard["structural"].([]any)) != 1 {
		t.Errorf("standard record lost its measurement: %v", standard)
	}
	accessible := (&conversion{options: Options{Accessible: true}}).accessibilityRecord(measured)
	if accessible["claim"] != htmlkit.WCAGClaim {
		t.Errorf("accessible record claim = %v, want %q", accessible["claim"], htmlkit.WCAGClaim)
	}
}

// The export stage's key distinguishes standard from accessible (its configuration lists accessible only
// when asked for), so an accessibility.json measured in one is never the other's stage entry.
func TestExportConfigurationDistinguishesAccessible(t *testing.T) {
	standard := (&conversion{options: Defaults()}).configuration()
	accessible := (&conversion{options: func() Options { o := Defaults(); o.Accessible = true; return o }()}).configuration()
	if digest(standard) == digest(accessible) {
		t.Error("export configuration is the same for a standard and an accessible conversion")
	}
	found := false
	for _, pair := range accessible {
		if pair.Key() == "accessible" && pair.Value() == true {
			found = true
		}
	}
	if !found {
		t.Errorf("accessible configuration lacks the accessible pair: %v", accessible)
	}
	for _, pair := range standard {
		if pair.Key() == "accessible" {
			t.Errorf("standard configuration carries an accessible pair: %v", accessible)
		}
	}
}
