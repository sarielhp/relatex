package mathexport

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/sarielhp/relatex/internal/mathintent"
)

// fakeMeaningIntents is the intent each vocabulary concept's fixed fake draft must export with
// its smallest number of arguments (decision 207 step 6; no model).
var fakeMeaningIntents = map[mathintent.Concept]string{
	"transpose":               "transpose($m1)",
	"inverse":                 "inverse($m1)",
	"conditional-probability": "conditional-probability($m1,$m2)",
	"probability":             "probability",
	"norm":                    "norm($m1)",
	"absolute-value":          "absolute-value($m1)",
	"cardinality":             "cardinality($m1)",
	"power":                   "power($m1,$m2)",
	"such-that":               "such-that($m1,$m2)",
	"divides":                 "divides($m1,$m2)",
	"composed-with":           "composed-with($m1,$m2)",
	"complex-conjugate":       "complex-conjugate($m1)",
	"derivative":              "derivative($m1,$m2,$m3)",
	"partial-derivative":      "partial-derivative($m1)",
	"given":                   "given($m1,$m2)",
	"inner-product":           "inner-product($m1,$m2)",
	"hermitian-transpose":     "hermitian-transpose($m1)",
	"adjoint":                 "adjoint($m1)",
	"expectation":             "expectation($m1)",
	"sobolev-space":           "sobolev-space($m1)",
	"named-space":             "named-space($m1)",
	"function-application":    "function-application($m1)",
	"satisfies":               "satisfies($m1,$m2)",
	"restriction":             "restriction($m1,$m2)",
	"closure":                 "closure($m1)",
	"name":                    "name",
	"binary-operation":        "binary-operation($m1,$m2)",
}

var intentReference = regexp.MustCompile(`\$([a-z0-9]+)`)

// applyFakeDraft applies a confirmed draft of concept with count arguments, the first an mrow,
// and returns the exported intent after checking its grammar and argument references.
func applyFakeDraft(t *testing.T, concept mathintent.Concept, count int) string {
	t.Helper()
	root := ParseRaw(`<math><mrow><mrow><mi>a</mi></mrow><mi>b</mi><mi>c</mi><mi>d</mi></mrow></math>`)
	args := make([]string, count)
	for i := range args {
		args[i] = strconv.Itoa(i)
	}
	report := ApplyMeaningsHashed(root, MeaningHash(root), []MeaningDraft{{
		Formula: MeaningHash(root), Concept: concept, Node: "0", Args: args, Status: MeaningConfirmed,
	}})
	if report.Applied != 1 {
		t.Fatalf("%s with %d arguments: report %+v", concept, count, report)
	}
	names := map[string]bool{}
	intent := ""
	for _, node := range append([]*Node{root}, root.Descendants()...) {
		if name, ok := node.Attribute("arg"); ok {
			names[name] = true
		}
		if value, ok := node.Attribute("intent"); ok {
			intent = value
		}
	}
	if err := mathintent.Validate(intent); err != nil {
		t.Errorf("%s with %d arguments: %v", concept, count, err)
	}
	for _, reference := range intentReference.FindAllStringSubmatch(intent, -1) {
		if !names[reference[1]] {
			t.Errorf("%s: %s names no arg in %s", concept, reference[0], root.String())
		}
	}
	return intent
}

// TestEveryVocabularyConceptExportsValidIntent applies every concept the export can write, at
// every argument count it takes (two past the smallest when unbounded).
func TestEveryVocabularyConceptExportsValidIntent(t *testing.T) {
	specs := append(mathintent.Vocabulary(), mathintent.Extended()...)
	if len(specs) != len(fakeMeaningIntents) {
		t.Errorf("%d concepts, %d fake drafts", len(specs), len(fakeMeaningIntents))
	}
	for _, spec := range specs {
		want, ok := fakeMeaningIntents[spec.Name]
		if !ok {
			t.Errorf("no fake draft for %s", spec.Name)
			continue
		}
		if got := applyFakeDraft(t, spec.Name, spec.Min); got != want {
			t.Errorf("%s exports %q, want %q", spec.Name, got, want)
		}
		top := spec.Max
		if top < 0 {
			top = spec.Min + 2
		}
		for count := spec.Min + 1; count <= top; count++ {
			applyFakeDraft(t, spec.Name, count)
		}
	}
}
