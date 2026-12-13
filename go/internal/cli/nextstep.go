package cli

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/ojson"
)

// nextStepHint returns a single dim "Next:" line after a successful human conversion when
// accessibility diagnostics or an uncertified accessibility build point to a clear follow-up.
func nextStepHint(result ojson.Object, colour bool) string {
	if result.Get("status") == "failed" {
		return ""
	}
	hint := selectNextStep(result)
	if hint == "" {
		return ""
	}
	return paint("  Next:     "+hint, "2", colour) + "\n"
}

func selectNextStep(result ojson.Object) string {
	lines := diagnosticLines(result)
	for _, line := range lines {
		if strings.Contains(line, "[alt.unreviewed]") {
			return "review figure drafts with relatex alt review (or run relatex-ui)"
		}
	}
	for _, line := range lines {
		if strings.Contains(line, "[accessibility.violations]") {
			return "open accessibility.html for open items (or run relatex-ui)"
		}
	}
	for _, line := range lines {
		if strings.Contains(line, "[accessibility.unmeasured]") {
			return "certify in a browser with relatex --accessible (or run relatex-ui)"
		}
	}
	if uncertifiedAccessibilityBuild(result) {
		return "draft/review alt text or certify with relatex --accessible (or run relatex-ui)"
	}
	return ""
}

// uncertifiedAccessibilityBuild reports whether this conversion wrote accessibility formats
// (EPUB or tagged PDF) without running browser verification (no accessibility.json in product).
func uncertifiedAccessibilityBuild(result ojson.Object) bool {
	product := toString(result.Get("product"))
	if product == "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(product, "accessibility.json")); err == nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(product, "pdf-ua", "export.json")); err == nil {
		return true
	}
	outputs, _ := result.Get("outputs").([]any)
	for _, item := range outputs {
		name := toString(item)
		if strings.HasSuffix(name, ".epub") || strings.HasSuffix(name, "-tagged.pdf") {
			return true
		}
	}
	return false
}
