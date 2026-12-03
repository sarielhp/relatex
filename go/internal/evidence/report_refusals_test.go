package evidence

import (
	"errors"
	"math"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func checkRefusal(t *testing.T, err error, message string, lookup bool) {
	t.Helper()
	var failure stagefail.Failure
	if !errors.As(err, &failure) || failure != (stagefail.Failure{Message: message, Lookup: lookup}) {
		t.Fatalf("got %#v, want stage refusal %q (lookup %t)", err, message, lookup)
	}
}

func TestEmptyStreamReportErrors(t *testing.T) {
	_, mathErr := MathReport(nil)
	_, citationErr := CitationReport([]map[string]any{})
	for _, err := range []error{mathErr, citationErr} {
		var failure stagefail.Failure
		if !errors.Is(err, ErrEmptyStream) || errors.As(err, &failure) {
			t.Errorf("empty stream error = %#v, want a fatal error", err)
		}
	}
}

func TestMathReportRefusals(t *testing.T) {
	header := map[string]any{"kind": "header", "adapter": "bridge"}
	candidate := map[string]any{"kind": "math_candidate", "formula": int64(1)}
	for _, tc := range []struct {
		name, message string
		rows          []map[string]any
		lookup        bool
	}{
		{"missing kind", `key not found: "kind"`, []map[string]any{header, {}}, true},
		{"fragment trial first", `key not found: "trial"`, []map[string]any{header, {"kind": "math_fragment"}}, true},
		{"occurrence page first", `key not found: "page"`, []map[string]any{header, {"kind": "math_occurrence", "fragment": "bad"}}, true},
		{"definition formula first", "expected an integer, got canonjson.Float", []map[string]any{
			header, {"kind": "math", "formula": canonjson.Float(1)}}, false},
		{"decode before inventory", `key not found: "mathml"`, []map[string]any{
			header, candidate, candidate, {"kind": "math", "formula": int64(1)}}, true},
		{"inventory before choice", "Duplicate math identity", []map[string]any{
			header, candidate, candidate, {"kind": "formula", "type": "choice_discard"}}, false},
		{"invalid occurrence", "Dangling math fragment", []map[string]any{header,
			{"kind": "math_occurrence", "fragment": int64(1), "formula": int64(2), "page": int64(1),
				"first": int64(1), "last": int64(1), "seq": int64(1)}}, false},
		{"invalid JSON scalar", "canonical json: +Inf is not representable", []map[string]any{
			header, {"kind": "formula", "type": canonjson.Float(math.Inf(1))}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := MathReport(tc.rows)
			checkRefusal(t, err, tc.message, tc.lookup)
		})
	}

	report, err := MathReport([]map[string]any{{"kind": "header"}, {}})
	if err != nil || report.Status != "unavailable" {
		t.Fatalf("unretained stream: %#v, %v", report, err)
	}
}

func TestCitationReportRefusals(t *testing.T) {
	header := map[string]any{"kind": "header", "protocol": "0.6", "adapter": "external", "extensions": []any{"citations-0.1"}}
	noExtension := map[string]any{"kind": "header"}
	unknown := citationEvent("unknown", nil)
	unsupported := citationEvent("unsupported_citation", nil)
	badSeq := citationEvent("citation_call", map[string]any{"printed": false})
	badPrinted := citationEvent("citation_call", map[string]any{"seq": int64(1), "printed": false})
	badFields := citationEvent("citation_call", map[string]any{"seq": int64(1), "citation": false})
	badType := citationEvent("citation_call", map[string]any{"seq": int64(1), "citation": false, "requested": "alpha"})
	call := citationEvent("citation_call", map[string]any{"seq": int64(1), "citation": int64(1), "requested": "alpha"})
	for _, tc := range []struct {
		name, message string
		rows          []map[string]any
	}{
		{"lookup prefix and code first", `Invalid citation evidence: key not found: "code"`, []map[string]any{
			header, {"source": "latex-command-hooks"}}},
		{"kind lookup prefix", `Invalid citation evidence: key not found: "kind"`, []map[string]any{header, {}}},
		{"decode before events", `Invalid citation evidence: key not found: "items"`, []map[string]any{
			header, unsupported, {"kind": "flow_candidate"}}},
		{"flow list type", "expected an array, got bool", []map[string]any{
			header, {"kind": "flow_candidate", "items": false}}},
		{"flow item before owner", "expected an object, got <nil>", []map[string]any{
			header, {"kind": "flow_candidate", "items": []any{nil}}}},
		{"flow page before owner", `Invalid citation evidence: key not found: "page"`, []map[string]any{
			header, {"kind": "flow_occurrence"}}},
		{"unsupported before validation", "Unsupported citation observation", []map[string]any{header, unknown, unsupported}},
		{"protocol before validation", "Citation metadata without external citation protocol", []map[string]any{noExtension, unknown}},
		{"unknown before shape", "Unknown citation event", []map[string]any{header, unknown}},
		{"observation before printed", "Invalid citation observation record", []map[string]any{header, badSeq}},
		{"printed before fields", "Invalid citation event field type", []map[string]any{header, badPrinted}},
		{"field set before types", "Unknown or missing citation event fields", []map[string]any{header, badFields}},
		{"field type before lifetime", "Invalid citation event field type", []map[string]any{header, badType}},
		{"first group before first error in stream", "Unknown or missing citation event fields", []map[string]any{
			header, call, unknown, badFields}},
		{"unclosed lifetime", "Unclosed citation event lifetime", []map[string]any{header, call}},
		{"typed owner lookup prefix", "Invalid citation evidence: key not found: 9", []map[string]any{header, citationOccurrence(9)}},
		{"typed slot lookup prefix", "Invalid citation evidence: index 9223372036854775806 outside of array bounds", []map[string]any{
			header, citationOwner(9, nil), {"kind": "flow_occurrence", "owner": int64(9), "page": int64(1),
				"first": int64(math.MaxInt64), "last": int64(math.MaxInt64)}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CitationReport(tc.rows)
			checkRefusal(t, err, tc.message, false)
		})
	}
}

func TestPrintedFactRefusals(t *testing.T) {
	header := map[string]any{"kind": "header", "protocol": "0.6", "adapter": "external", "extensions": []any{"printed-0.1"}}
	fact := map[string]any{"kind": "diagnostic", "code": "printed_fact", "role": "unrelated"}
	records := []map[string]any{header, fact}
	_, err := ReadPrintedFacts(records)
	checkRefusal(t, err, `key not found: "entity"`, true)

	delete(header, "extensions")
	facts, err := ReadPrintedFacts(records)
	if err != nil || len(facts) != 0 {
		t.Fatalf("disabled printed evidence: %#v, %v", facts, err)
	}
	_, err = SemanticReport(records)
	checkRefusal(t, err, `key not found: "entity"`, true)
}
