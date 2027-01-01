package mathexport

import (
	"strings"
	"testing"
)

// Nested parts: applying one draft adds rows around its arguments, and a later draft's paths still
// name the collector's nodes, in either order.
func TestNestedMeaningsKeepTheirPaths(t *testing.T) {
	const nested = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow><mo>(</mo><mi>A</mi>` +
		`<msup><mi>B</mi><mi>T</mi></msup><mo>)</mo></mrow><mi>T</mi></msup></math>`
	root := ParsePaper(nested)
	hash := MeaningHash(root)
	outer := MeaningDraft{Formula: hash, Concept: "transpose", Node: "0", Args: []string{"0"}, Status: MeaningConfirmed}
	inner := outer
	inner.Node = "0.0.2"
	row := MeaningDraft{Formula: hash, Concept: "closure", Node: "0.0", Args: []string{"1"}, Status: MeaningConfirmed}
	for name, drafts := range map[string][]MeaningDraft{"outer first": {outer, inner, row}, "row first": {row, inner, outer}} {
		copied := root.Clone()
		report := ApplyMeaningsHashed(copied, hash, drafts)
		if report.Applied != 3 || report.Dropped != 0 {
			t.Errorf("%s: %+v", name, report)
		}
		text := copied.String()
		for _, node := range append([]*Node{copied}, copied.Descendants()...) {
			intent := node.Get("intent")
			if intent == "" {
				continue
			}
			argument := strings.TrimSuffix(intent[strings.Index(intent, "$")+1:], ")")
			found := 0
			for _, below := range node.Descendants() {
				if below.Get("arg") == argument {
					found++
				}
			}
			if found != 1 {
				t.Errorf("%s: %s names %d elements in %s", name, intent, found, text)
			}
		}
		if strings.Count(text, "intent=") != 3 {
			t.Errorf("%s: %s", name, text)
		}
	}
	second := row
	second.Concept = "norm"
	if report := ApplyMeaningsHashed(root.Clone(), hash, []MeaningDraft{row, second}); report.Applied != 1 || report.Skipped != 1 {
		t.Errorf("two meanings for one row: %+v", report)
	}
}
