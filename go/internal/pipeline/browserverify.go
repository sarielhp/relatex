package pipeline

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/accessibility"
	"github.com/sarielhp/relatex/internal/browser"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/ojson"
)

func (c *conversion) verifyBrowser(root string, results ojson.Object) {
	if !results.Has("html") {
		fail("Browser verification requires HTML among selected formats")
	}
	htmlRoot := filepath.Join(root, "html")
	var verification browser.Verification
	var measured browser.Measurement
	var err error
	if book := c.browserBook(root); book != nil {
		verification, measured, err = browser.CheckBook(c.options.Root, htmlRoot, c.document, *book)
	} else {
		verification, measured, err = browser.CheckPaper(c.options.Root, htmlRoot, c.document)
	}
	if fatal, ok := errors.AsType[*browser.Fatal](err); ok {
		raiseReconcileError(fatal.Cause)
	}
	var report map[string]any
	if differs, ok := errors.AsType[*browser.Differs](err); ok {
		report = c.reportDifference(differs)
	} else if err != nil {
		// A browser that timed out or could not be reached on every attempt leaves the export
		// unverified, not failed: a diagnostic says so. A page too large for the browser is never sent
		// to it, and says so too.
		code, level := "browser.unverified", "alert"
		if _, ok := errors.AsType[*browser.PageTooLarge](err); ok {
			code, level = "browser.page_too_large", "error"
		}
		c.degradations = append(c.degradations, ojson.Object{{"layer", "browser"}, {"level", level}, {"reason", err.Error()},
			{"effect", "browser verification left out"}})
		c.diagnostics.Add(code, err.Error(), nil)
		fmt.Fprintf(os.Stderr, "Browser verification left out: %v\n", err)
		report = map[string]any{"status": "unverified", "reason": err.Error()}
	} else {
		report = verification.Record()
	}
	writeOrdered(filepath.Join(root, "browser-verification.json"), report)
	c.writeAccessibility(root, measured, err)
	c.followClaim(root)
}

// reportDifference keeps a safe page that is not the document's in some way, and says so (decision 254). The report of the
// check says "differs", which our own acceptance refuses.
func (c *conversion) reportDifference(differs *browser.Differs) map[string]any {
	c.degradations = append(c.degradations, ojson.Object{{"layer", "browser"}, {"level", "error"}, {"reason", differs.Error()},
		{"effect", "the page is delivered with a difference from the document"}})
	c.diagnostics.Add("browser.page_differs", differs.Error(), nil)
	fmt.Fprintf(os.Stderr, "The page differs from the document: %v\n", differs)
	return map[string]any{"status": "differs", "reason": differs.Error()}
}

// followClaim ties the page's status notice to accessibility.json's claim (decision 196, item 12): only an
// accessibility conversion's page carries the notice (amendment of 2026-12-12), and a standard conversion's report
// carries no claim at all (writeAccessibility withholds it, amendment of 2026-12-12 below), so neither page nor
// report states conformance. A page
// that makes the claim no longer calls itself a diagnostic copy, and one that does not keeps saying so.
// A page that still carries the diagnostic notice after the replacement claims nothing: the report's
// claim is withdrawn, so the EPUB package and the tagged PDF, which read it, claim nothing either.
func (c *conversion) followClaim(root string) {
	report, ok := readJSONMap(filepath.Join(root, "accessibility.json"))
	if !ok || report["claim"] != htmlkit.WCAGClaim {
		return
	}
	path := filepath.Join(root, "html", "index.html")
	data, err := os.ReadFile(path)
	if err != nil {
		fail("%v", err)
	}
	applied := htmlkit.ApplyClaimNotice(string(data), true)
	if err := os.WriteFile(path, []byte(applied), 0o644); err != nil {
		fail("%v", err)
	}
	if !strings.Contains(applied, htmlkit.DiagnosticNotice) {
		return
	}
	reportPath := filepath.Join(root, "accessibility.json")
	value, readErr := ojson.ReadFile(reportPath)
	if readErr != nil {
		fail("%v", readErr)
	}
	ordered, ok := value.(ojson.Object)
	if !ok {
		fail("accessibility.json is not an object")
	}
	writeOrdered(reportPath, ordered.Set("claim", nil))
}

// writeAccessibility writes accessibility.json beside browser-verification.json (decision 080):
// axe-core's verdict from the browser check and the structural rows. Phase 0 measures, so the
// diagnostics are at level whatever and change no grade.
func (c *conversion) writeAccessibility(root string, measured browser.Measurement, unavailable error) {
	structural, failure := accessibility.StructuralFromRecord(c.options.Root, c.document, c.sourceMap, filepath.Join(root, "html"),
		c.options.Accessible)
	if failure != nil {
		structural = []accessibility.StructuralRow{}
		c.diagnostics.Add("accessibility.unmeasured", "structural checks: "+failure.Error(), nil)
	}
	status, reason := "measured", ""
	var axe *accessibility.AxeResult
	switch {
	case unavailable != nil:
		status, reason = "unverified", unavailable.Error()
	case measured.Reason != nil:
		status, reason = "unmeasured", *measured.Reason
		c.diagnostics.Add("accessibility.unmeasured", reason, nil)
	default:
		axe, failure = accessibility.AxeFromRecord(measured.Record())
		if failure != nil {
			panic(failure)
		}
	}
	report, err := accessibility.ReportTyped(status, reason, axe, structural)
	if err != nil {
		panic(err)
	}
	record := c.accessibilityRecord(report)
	if status == "measured" {
		nodes, rules, gaps, err := report.Violations()
		if err != nil {
			panic(err)
		}
		if nodes > 0 || gaps > 0 {
			c.diagnostics.Add("accessibility.violations", fmt.Sprintf("axe-core %s: %d violating elements of %d rules over the light and dark themes; %d structural gaps",
				browser.AxeVersion, nodes, rules, gaps), nodes)
		}
	}
	writeOrdered(filepath.Join(root, "accessibility.json"), record)
}

// accessibilityRecord is the report as accessibility.json carries it: no WCAG conformance claim without
// --accessible (author decision, 2026-12-12; decision 196 item 12 amended). The measurement itself (status,
// axe, structural rows, open items) stays exactly as measured; only the claim is withheld on a standard
// conversion. This is the one place: the EPUB package, accessibility.html and the tagged PDF read the claim
// from accessibility.json, so each follows without its own rule.
func (c *conversion) accessibilityRecord(report accessibility.ReportDoc) map[string]any {
	if !c.options.Accessible {
		report.Claim = nil
	}
	return report.Record()
}
