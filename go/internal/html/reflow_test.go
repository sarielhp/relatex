package html

import (
	"strings"
	"testing"
)

// The narrow-viewport reflow rules (WCAG 1.4.10) live only inside the 600px media query, so the
// desktop layout the browser checks measure is untouched.
func TestReflowRulesOnlyApplyToNarrowViewports(t *testing.T) {
	style := testPaper(nil, map[string]any{}).stylesheet()
	start := strings.Index(style, "@media (max-width: 600px) {")
	if start < 0 {
		t.Fatalf("stylesheet lacks the narrow-viewport media query")
	}
	narrow := style[start:]
	for _, want := range []string{
		`[data-join] { white-space: normal; }`,
		`overflow-wrap: anywhere;`,
		`[data-kind="rule"] { max-width: 100% !important;`,
		`a[data-kind="math"], span[data-kind="math"]`,
		`span[data-kind="math"] { display: inline-block; max-width: 100%; overflow-x: auto;`,
	} {
		if !strings.Contains(narrow, want) {
			t.Errorf("narrow-viewport rules lack %s", want)
		}
		if strings.Contains(style[:start], want) {
			t.Errorf("%s applies outside the narrow-viewport media query", want)
		}
	}
	if strings.Contains(narrow, `math:not([display="block"]) { max-width: 100%; overflow-x: auto;`) ||
		!strings.Contains(narrow, `.table-scroll [data-kind="math"], .display_math [data-kind="math"], [aria-hidden="true"] [data-kind="math"] { max-width: none; overflow: visible; }`) {
		t.Error("nested MathML or hidden table content can become an extra keyboard stop")
	}
	if !strings.Contains(style[:start], "[data-join] { white-space: nowrap; }") {
		t.Error("desktop joins must keep white-space: nowrap")
	}
}

func TestTableCellImagesKeepTheirWidthInsideTheScroller(t *testing.T) {
	for _, rule := range []string{
		`.table-scroll { overflow-x: auto; max-width: 100%; }`,
		`[data-cell-content] img[data-kind="image"], [data-cell-content] svg[data-kind="image"] { max-width: none; }`,
	} {
		if !strings.Contains(pageStyle, rule) {
			t.Errorf("missing table image sizing rule %s", rule)
		}
	}
}
