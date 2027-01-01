package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/meaningfile"
	"github.com/sarielhp/relatex/internal/ojson"
)

// mathMeaningTestProfile loads the repository diagnostics profile.
func mathMeaningTestProfile(t *testing.T) map[string]any {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	profile, err := diagnostics.LoadProfile(root)
	if err != nil {
		t.Fatal(err)
	}
	return profile
}

// mathMeaningTestConversion returns a conversion over a scratch paper directory and its document.
func mathMeaningTestConversion(t *testing.T, nodes map[string]any) (*conversion, string) {
	t.Helper()
	directory := t.TempDir()
	document := map[string]any{"nodes": nodes}
	c := &conversion{input: directory, diagnostics: diagnostics.New(mathMeaningTestProfile(t), nil, false), document: document}
	return c, directory
}

// mathMeaningTestHash is the hash of ParsePaper(source).
func mathMeaningTestHash(source string) string {
	return mathexport.MeaningHash(mathexport.ParsePaper(source))
}

// mathMeaningTestMessage is the message of the conversion's diagnostic with that code, or "".
func mathMeaningTestMessage(c *conversion, code string) string {
	for _, value := range c.diagnostics.Entries() {
		if entry, _ := value.(map[string]any); entry["code"] == code {
			message, _ := entry["message"].(string)
			return message
		}
	}
	return ""
}

// TestMathMeaningsMissingSidecarChangesNothing checks that no sidecar leaves the document and
// the diagnostics untouched (decision 207).
func TestMathMeaningsMissingSidecarChangesNothing(t *testing.T) {
	source := `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>A</mi><mi>T</mi></msup></math>`
	nodes := map[string]any{"m": map[string]any{"id": "m", "type": "math", "mathml": source}}
	c, _ := mathMeaningTestConversion(t, nodes)
	before := digest(c.document)
	c.applyMathMeanings()
	if digest(c.document) != before {
		t.Fatal("document changed without a sidecar")
	}
	if _, has := c.document["math_meanings"]; has {
		t.Fatal("math_meanings was set without a sidecar")
	}
	if len(c.diagnostics.Entries()) != 0 {
		t.Fatalf("diagnostics = %v", c.diagnostics.Entries())
	}
	if c.summary().Has("math_meanings") {
		t.Fatal("the report counts math meanings without a sidecar")
	}
}

// TestMathMeaningSummaryCountsEveryEntryOnce checks the report's math_meanings object: one entry
// per bucket, two skipped, and no key for a sidecar without entries (decision 207).
func TestMathMeaningSummaryCountsEveryEntryOnce(t *testing.T) {
	const stale = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	nodes := map[string]any{}
	entry := func(name, concept, args, confidence, status string) meaningfile.Entry {
		source := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mo>‖</mo><mi>` + name +
			`</mi><mo>‖</mo></mrow></math>`
		nodes[name] = map[string]any{"id": name, "type": "math", "mathml": source}
		return meaningfile.Entry{Formula: mathMeaningTestHash(source), Node: "0", Concept: concept, Args: args,
			Confidence: confidence, Status: status, Evidence: "the text says so"}
	}
	entries := []meaningfile.Entry{
		entry("a", "norm", "1", "high", meaningfile.StatusDrafted),
		entry("b", "norm", "1", "high", meaningfile.StatusConfirmed),
		entry("c", "absolute-value", "1", "high", meaningfile.StatusCorrected),
		entry("d", "norm", "1", "high", meaningfile.StatusRejected),
		entry("e", "transpose", "1", "high", meaningfile.StatusDrafted),
		entry("f", "nonsense", "1", "high", meaningfile.StatusConfirmed),
		entry("g", "norm", "1", "medium", meaningfile.StatusDrafted),
		entry("h", "norm", "1", "low", meaningfile.StatusDrafted),
		{Formula: stale, Node: "0", Concept: "norm", Args: "1", Confidence: "high",
			Status: meaningfile.StatusConfirmed, Evidence: "a changed formula"},
	}
	c, directory := mathMeaningTestConversion(t, nodes)
	path := filepath.Join(directory, "relatex", "math-meanings.toml")
	if err := meaningfile.Write(path, entries); err != nil {
		t.Fatal(err)
	}
	got, ok := c.summary().Get("math_meanings").(ojson.Object)
	if !ok {
		t.Fatal("the report has no math_meanings")
	}
	total := int64(0)
	for _, pair := range got {
		total += pair.Value().(int64)
	}
	if total != int64(len(entries)) {
		t.Errorf("counts add up to %d, want %d: %v", total, len(entries), got)
	}
	for key, want := range map[string]int64{"drafted": 1, "confirmed": 1, "corrected": 1, "rejected": 1,
		"held": 1, "dropped": 1, "stale": 1, "skipped": 2} {
		if got.Get(key) != want {
			t.Errorf("%s = %v, want %d", key, got.Get(key), want)
		}
	}
	document := c.document
	c.document = nil
	if c.summary().Has("math_meanings") {
		t.Error("a run without a document counts math meanings")
	}
	c.document = document
	if err := os.WriteFile(path, []byte("# no entries\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c.summary().Has("math_meanings") {
		t.Error("an empty sidecar gives a math_meanings key")
	}
}

// TestMathMeaningsValidSidecarStoresExtraAndCounts checks the carrier and the four warnings.
func TestMathMeaningsValidSidecarStoresExtraAndCounts(t *testing.T) {
	const (
		sourceA = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>A</mi><mi>T</mi></msup></math>`
		sourceB = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>B</mi><mi>T</mi></msup></math>`
		sourceN = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mo>‖</mo><mi>x</mi><mo>‖</mo></mrow></math>`
		sourceH = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>C</mi><mi>H</mi></msup></math>`
		sourceU = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>U</mi><mi>H</mi></msup></math>`
		stale   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		long    = `\begin{aligned}
  x &= y_{1} + y_{2} + y_{3} + y_{4} \\
  &= z_{1} + z_{2} + z_{3} + z_{4}
\end{aligned}`
	)
	nodes := map[string]any{
		"a": map[string]any{"id": "a", "type": "math", "mathml": sourceA},
		"b": map[string]any{"id": "b", "type": "math", "mathml": sourceB},
		"n": map[string]any{"id": "n", "type": "math", "mathml": sourceN},
		"h": map[string]any{"id": "h", "type": "math", "mathml": sourceH},
		"u": map[string]any{"id": "u", "type": "math", "mathml": sourceU},
	}
	c, directory := mathMeaningTestConversion(t, nodes)
	c.sourceMap = map[string]any{"document_sha256": digest(c.document)}
	path := filepath.Join(directory, "relatex", "math-meanings.toml")
	entries := []meaningfile.Entry{
		{Formula: mathMeaningTestHash(sourceA), Node: "0", Concept: "transpose", Args: "0", Confidence: "high",
			Status: meaningfile.StatusConfirmed, Evidence: "the text says transpose", TeX: "A^T"},
		{Formula: mathMeaningTestHash(sourceB), Node: "0", Concept: "transpose", Args: "0", Confidence: "high",
			Status: meaningfile.StatusDrafted, Evidence: "a draft"},
		{Formula: mathMeaningTestHash(sourceN), Node: "0", Concept: "norm", Args: "1", Confidence: "high",
			Status: meaningfile.StatusDrafted, Evidence: "a draft"},
		{Formula: mathMeaningTestHash(sourceH), Node: "0", Concept: "hermitian-transpose", Args: "0", Confidence: "high",
			Status: meaningfile.StatusConfirmed, Evidence: "an extended concept"},
		{Formula: mathMeaningTestHash(sourceU), Node: "0", Concept: "nonsense", Args: "0", Confidence: "high",
			Status: meaningfile.StatusConfirmed, Evidence: "an unknown concept"},
		{Formula: stale, Node: "0", Concept: "transpose", Args: "0", Confidence: "high",
			Status: meaningfile.StatusConfirmed, Evidence: "a stale entry", TeX: long},
		{Formula: stale, Node: "1", Concept: "norm", Args: "0", Confidence: "high",
			Status: meaningfile.StatusDrafted, Evidence: "the same stale formula", TeX: long},
	}
	if err := meaningfile.Write(path, entries); err != nil {
		t.Fatal(err)
	}
	c.applyMathMeanings()
	for code, want := range map[string]int64{"math.unreviewed": 1, "math.held": 1, "math.stale": 1, "math.dropped": 1} {
		if got := c.diagnosticCodes().Get(code); got != want {
			t.Errorf("%s = %v, want %d", code, got, want)
		}
	}
	stored, ok := c.document["math_meanings"].([]any)
	if !ok || len(stored) != 3 {
		t.Fatalf("math_meanings = %#v, want 3 applied entries", c.document["math_meanings"])
	}
	concepts := map[string]bool{}
	for _, value := range stored {
		entry, _ := value.(map[string]any)
		concepts[entry["concept"].(string)] = true
		if entry["concept"] == "nonsense" {
			t.Error("an unknown concept was exported")
		}
		if _, has := entry["evidence"]; has {
			t.Error("the carrier carries evidence")
		}
	}
	if !concepts["hermitian-transpose"] {
		t.Error("the Extended concept was not exported")
	}
	want := `(the formula hash changed: \begin{aligned} x &= y_{1} + y_{2} + y_{3} + y_{4} \\ &= z_{…)`
	if message := mathMeaningTestMessage(c, "math.stale"); !strings.HasSuffix(message, want) {
		t.Errorf("math.stale = %q, want it to end %q", message, want)
	}
	if c.sourceMap["document_sha256"] != digest(c.document) {
		t.Error("the source map was not moved to the new document")
	}
	if message := mathMeaningTestMessage(c, "math.dropped"); !strings.Contains(message, "needs reader support: ") || !strings.Contains(message, " in ") {
		t.Errorf("math.dropped = %q, want it to say the concept needs reader support and name the entry", message)
	}
}

// TestMathMeaningsCountsEachEntryOnce checks that a formula occurring twice counts each sidecar
// entry once, not once per occurrence (decision 207).
func TestMathMeaningsCountsEachEntryOnce(t *testing.T) {
	const source = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mo>‖</mo><mi>x</mi><mo>‖</mo></mrow></math>`
	hash := mathMeaningTestHash(source)
	nodes := map[string]any{
		"a": map[string]any{"id": "a", "type": "math", "mathml": source},
		"b": map[string]any{"id": "b", "type": "math", "mathml": source},
	}
	drafts := []mathexport.MeaningDraft{
		{Formula: hash, Concept: "norm", Node: "0", Args: []string{"1"}, Confidence: "high", Status: mathexport.MeaningDrafted},
		{Formula: hash, Concept: "transpose", Node: "0", Args: []string{"0"}, Confidence: "high", Status: mathexport.MeaningDrafted},
		{Formula: hash, Concept: "hermitian-transpose", Node: "0", Args: []string{"0"}, Confidence: "high", Status: mathexport.MeaningConfirmed},
		{Formula: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Concept: "transpose", Node: "0", Args: []string{"0"}, Confidence: "high", Status: mathexport.MeaningConfirmed},
	}
	report, _, _ := countMathMeaningReports(map[string]any{"nodes": nodes}, drafts)
	if report.Applied != 1 || report.Unreviewed != 1 || report.Held != 1 || report.Skipped != 1 || report.Dropped != 0 || report.Stale != 1 {
		t.Fatalf("report = %+v, want each entry counted once", report)
	}
}

// TestMathMeaningsMalformedSidecarWarns checks that an unreadable sidecar yields math.invalid and
// no carrier (decision 207).
func TestMathMeaningsMalformedSidecarWarns(t *testing.T) {
	source := `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>A</mi><mi>T</mi></msup></math>`
	nodes := map[string]any{"a": map[string]any{"id": "a", "type": "math", "mathml": source}}
	c, directory := mathMeaningTestConversion(t, nodes)
	path := filepath.Join(directory, "relatex", "math-meanings.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[wrong]\nformula = \"x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.applyMathMeanings()
	if got := c.diagnosticCodes().Get("math.invalid"); got != int64(1) {
		t.Fatalf("math.invalid = %v, codes %v", got, c.diagnosticCodes())
	}
	if _, has := c.document["math_meanings"]; has {
		t.Fatal("a malformed sidecar set math_meanings")
	}
}

// TestMathMeaningsAuthorIntentIsSkipped checks that a meaning the author's own intent replaces is
// counted skipped, not confirmed or drafted, and raises no math.unreviewed; an occurrence the
// author's TeX does not mark keeps it (decision 207, decision 8).
func TestMathMeaningsAuthorIntentIsSkipped(t *testing.T) {
	const source = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>A</mi><mi>⊤</mi></msup></math>`
	authored := map[string]any{"id": "m", "type": "math", "mathml": source,
		"tex": map[string]any{"status": "verified", "text": `A^\top`}}
	plain := map[string]any{"id": "p", "type": "math", "mathml": source}
	for concept, status := range map[string]string{"adjoint": meaningfile.StatusConfirmed, "closure": meaningfile.StatusDrafted} {
		c, directory := mathMeaningTestConversion(t, map[string]any{"m": authored})
		entry := meaningfile.Entry{Formula: mathMeaningTestHash(source), Node: "0", Concept: concept, Args: "0",
			Confidence: "high", Status: status, Evidence: "the text says so"}
		if err := meaningfile.Write(filepath.Join(directory, "relatex", "math-meanings.toml"), []meaningfile.Entry{entry}); err != nil {
			t.Fatal(err)
		}
		c.applyMathMeanings()
		got, _ := c.summary().Get("math_meanings").(ojson.Object)
		if got.Get("skipped") != int64(1) || got.Get("confirmed") != int64(0) || got.Get("drafted") != int64(0) {
			t.Errorf("%s %s: counts %v, want it skipped", status, concept, got)
		}
		if message := mathMeaningTestMessage(c, "math.unreviewed"); message != "" {
			t.Errorf("%s %s: math.unreviewed = %q", status, concept, message)
		}
		c.document["nodes"] = map[string]any{"m": authored, "p": plain}
		both, _ := c.summary().Get("math_meanings").(ojson.Object)
		if both.Get("skipped") != int64(0) {
			t.Errorf("%s %s: counts %v, want the unmarked occurrence to keep it", status, concept, both)
		}
	}
}
