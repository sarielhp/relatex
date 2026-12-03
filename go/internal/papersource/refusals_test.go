package papersource

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/reading"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func exactRefusal(t *testing.T, err error, message string, lookup bool) {
	t.Helper()
	var failure stagefail.Failure
	if !errors.As(err, &failure) || failure.Message != message || failure.Lookup != lookup {
		t.Fatalf("got %#v, want failure %q (lookup %t)", err, message, lookup)
	}
}

func testDecodeRefusals[T any](t *testing.T, decode func([]byte) (T, error), cases []decodeRefusal) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decode([]byte(tc.json))
			exactRefusal(t, err, tc.message, tc.lookup)
		})
	}
}

type decodeRefusal struct {
	name, json, message string
	lookup              bool
}

func TestArtifactManifestRefusals(t *testing.T) {
	testDecodeRefusals(t, decodeArtifactManifest, []decodeRefusal{
		{"empty", `{}`, "Empty paper artifact inventory", false},
		{"array", `[]`, "Empty paper artifact inventory", false},
		{"missing digest", `{"paper":{}}`, `key not found: "sha256"`, true},
	})
}

func TestSelectedPaperRefusals(t *testing.T) {
	testDecodeRefusals(t, decodeSelectedPaper, []decodeRefusal{
		{"non-object", `null`, "expected an object, got <nil>", false},
		{"missing main", `{}`, `key not found: "selected_main"`, true},
		{"invalid main", `{"selected_main":[]}`, "expected a string, got []interface {}", false},
		{"missing zip digest", `{"selected_main":"paper.tex"}`, `key not found: "zip_sha256"`, true},
		{"invalid zip digest", `{"selected_main":"paper.tex","zip_sha256":12}`, "expected a string, got int64", false},
	})
}

func TestProbeReportRefusals(t *testing.T) {
	testDecodeRefusals(t, decodeProbeReport, []decodeRefusal{
		{"non-object", `null`, "expected an object, got <nil>", false},
		{"missing results", `{}`, `key not found: "results"`, true},
		{"invalid results", `{"results":[]}`, "expected an object, got []interface {}", false},
		{"invalid compatibility row", `{"results":{},"compatibility":[null]}`, "expected an object, got <nil>", false},
		{"string compatibility row", `{"results":{},"compatibility":["inputenc"]}`, "expected an object, got string", false},
		{"invalid graphic row", `{"results":{},"ipe_graphics":[null]}`, "expected an object, got <nil>", false},
		{"invalid hook fallback row", `{"results":{},"hook_fallbacks":[null]}`, "expected an object, got <nil>", false},
		{"missing lost hooks", `{"results":{},"hook_fallbacks":[{}]}`, "expected an array, got <nil>", false},
		{"invalid lost hooks", `{"results":{},"hook_fallbacks":[{"lost":{}}]}`, "expected an array, got map[string]interface {}", false},
		{"invalid reencoding row", `{"results":{},"reencoded_inputs":[null]}`, "expected an object, got <nil>", false},
	})
}

func TestPassStageRefusals(t *testing.T) {
	testDecodeRefusals(t, decodePassStage, []decodeRefusal{
		{"non-object", `null`, "expected an object, got <nil>", false},
		{"missing exit", `{}`, `key not found: "exit"`, true},
		{"missing timeout", `{"exit":0}`, `key not found: "timeout"`, true},
		{"missing signal", `{"exit":0,"timeout":false}`, `key not found: "signal"`, true},
	})
}

func TestAuxStateRefusals(t *testing.T) {
	for _, tc := range []struct{ name, previous, final string }{
		{"changed", `{"paper.aux":"a"}`, `{"paper.aux":"b"}`},
		{"empty", `{}`, `{}`},
		{"non-object", `[]`, `[]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := verifyAuxState([]byte(tc.previous), []byte(tc.final))
			exactRefusal(t, err, "Paper auxiliary state did not converge", false)
		})
	}
}

func TestContinuationRefusals(t *testing.T) {
	testDecodeRefusals(t, func(data []byte) (MathContinuationView, error) {
		row, err := decodeJSONObject(data)
		if err != nil {
			return MathContinuationView{}, err
		}
		return decodeContinuation(row)
	}, []decodeRefusal{
		{"missing rows", `{}`, `key not found: "rows"`, true},
		{"invalid rows", `{"rows":{}}`, "expected an array, got map[string]interface {}", false},
		{"invalid row", `{"rows":[1]}`, "expected a string, got int64", false},
		{"missing occurrence", `{"rows":[]}`, `key not found: "occurrence"`, true},
		{"invalid occurrence", `{"rows":[],"occurrence":1}`, "expected a string, got int64", false},
	})
}

func TestMathOccurrenceViewPreservesPagePresence(t *testing.T) {
	occurrences := []evidence.MathOccurrenceResult{
		{ID: "m1", Formula: 6, Pages: []int64{2, 3}},
		{ID: "m2", Formula: 8, Pages: []int64{}},
	}
	want := []MathOccurrence{{ID: "m1", Formula: 6, Pages: []int64{2, 3}}, {ID: "m2", Formula: 8}}
	if got := viewMathOccurrences(occurrences); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	if empty := viewMathOccurrences(nil); empty == nil || len(empty) != 0 {
		t.Fatalf("empty occurrence view is %#v", empty)
	}
}

func TestInspectionPublishesEvidenceInDiagnosticOrder(t *testing.T) {
	collector := map[string]any{"kind": "diagnostic", "code": "collector"}
	math := map[string]any{"code": "missing_mathml", "formulas": []any{int64(5)}}
	readingDiagnostic := map[string]any{"code": "reading"}
	report := &reading.Report{Diagnostics: []*reading.Diagnostic{{Raw: readingDiagnostic}}}
	record := inspectionRecord{
		mathRetention:        &evidence.MathReportResult{Diagnostics: []evidence.MathDiagnostic{{Code: "missing_mathml", Formulas: []int64{5}}}},
		collectorDiagnostics: []any{collector},
		reading:              report.Record(),
		citations:            &evidence.CitationReportResult{Status: "verified"},
	}
	published := record.Map()
	if got, want := published["diagnostics"], ([]any{collector, math, readingDiagnostic}); !reflect.DeepEqual(got, want) {
		t.Fatalf("diagnostics = %#v, want %#v", got, want)
	}
	if got := published["citation_retention"]; !reflect.DeepEqual(got, record.citations.Map()) {
		t.Fatalf("citation retention = %#v", got)
	}
	record.citations = &evidence.CitationReportResult{Status: "unavailable", Unavailable: true}
	if _, present := record.Map()["citation_retention"]; present {
		t.Fatal("unavailable citations were published")
	}
}

func TestMalformedOwnerFlowItemRefuses(t *testing.T) {
	_, err := decodeOwnerStreamRecords([]map[string]any{
		{"kind": "flow_candidate", "items": []any{nil}},
	})
	exactRefusal(t, err, "expected an object, got <nil>", false)
}

func TestPageProofRefusesChangedOrMissingFacts(t *testing.T) {
	for _, key := range []string{"pages", "pdf_sha256", "helper"} {
		t.Run(key, func(t *testing.T) {
			proof := map[string]any{key: nil}
			for _, saved := range []map[string]any{{}, {key: int64(1)}} {
				_, err := verifyPageProof(saved, proof)
				exactRefusal(t, err, "Independent producer/consumer PDF page counts differ", false)
			}
		})
	}
}

func TestPageCountRefusesNonObjectProof(t *testing.T) {
	_, err := countAndVerifyPages("", "", []byte("null"))
	exactRefusal(t, err, "expected an object, got <nil>", false)
}

func TestInspectorRefusalPrecedence(t *testing.T) {
	refusal := func(message string) func() error {
		return func() error { return failuref("%s", message) }
	}
	ok := func() error { return nil }
	for _, tc := range []struct {
		retention, citations, semantics, observed func() error
		want                                      string
	}{
		{refusal("retention"), refusal("citations"), refusal("semantics"), refusal("observed"), "retention"},
		{ok, refusal("citations"), refusal("semantics"), refusal("observed"), "citations"},
		{ok, ok, refusal("semantics"), refusal("observed"), "observed"},
		{ok, ok, refusal("semantics"), ok, "semantics"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			err := runStreamInspectors(tc.retention, tc.citations, tc.semantics, tc.observed)
			exactRefusal(t, err, tc.want, false)
		})
	}
}

func TestCitationEvidenceKeepsDeclaredDegradation(t *testing.T) {
	records := []map[string]any{
		{"kind": "header", "adapter": "external", "protocol": "0.6", "extensions": []any{"citations-0.1"}},
		{"kind": "diagnostic", "source": "latex-command-hooks"},
	}
	_, reason, err := readCitationEvidence(records)
	if err != nil || reason != `Invalid citation evidence: key not found: "code"` {
		t.Fatalf("citation failure = %q, %v", reason, err)
	}
}

func TestEmptyCitationEvidenceIsFatal(t *testing.T) {
	report, reason, err := readCitationEvidence(nil)
	if report != nil || reason != "" || !errors.Is(err, evidence.ErrEmptyStream) {
		t.Fatalf("empty citation evidence = %#v, %q, %v", report, reason, err)
	}
}

func TestInspectionOmitsUnavailableCitationStatus(t *testing.T) {
	record := inspectionRecord{citations: &evidence.CitationReportResult{Status: "unavailable"}}
	if _, present := record.Map()["citation_retention"]; present {
		t.Fatal("unavailable citations were published")
	}
}

func TestReadingRefusalReachesInspection(t *testing.T) {
	records := []map[string]any{
		{"kind": "header", "adapter": "external", "protocol": "0.6", "extensions": []any{"printed-0.1"}},
		{"seq": int64(2)},
	}
	_, err := (&Source{}).readStream(records, nil, nil, nil)
	if err == nil || err.Error() != `key not found: "kind"` {
		t.Fatalf("readStream() = %v, want missing kind refusal", err)
	}
}

func TestStageContractRefusal(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	err := ValidateContracts(root, map[string]any{"schema_version": "bad"}, nil)
	exactRefusal(t, err, "Schema missing field at $: counts, entries", false)
	const noEntries int64 = 0
	diagnostics := map[string]any{
		"schema_version": "diagnostics-1",
		"entries":        []any{},
		"counts":         map[string]any{"fatal": noEntries, "error": noEntries, "alert": noEntries, "warning": noEntries, "whatever": noEntries},
	}
	err = ValidateContracts(root, diagnostics, nil)
	exactRefusal(t, err, "Schema missing field at $: id, draw, qualified, artifact_manifest_sha256, stream_sha256, "+
		"inspection_sha256, input_sha256, archive_sha256, pdf_page_count, table_paint_directory, source_fonts_directory, "+
		"text_paint_directory, producer, consumer, scope", false)
}

func TestProvenanceRefusesBeforeInspection(t *testing.T) {
	_, err := (&Source{}).Provenance()
	exactRefusal(t, err, "Paper stream must be inspected first", false)
}

func mustHavePrefix(t *testing.T, err error, prefix string) {
	t.Helper()
	if err == nil || !strings.HasPrefix(err.Error(), prefix) {
		t.Fatalf("got %v, want error beginning %q", err, prefix)
	}
}
