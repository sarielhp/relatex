package reading

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestDecodeStreamRejectsMalformedRecords(t *testing.T) {
	cases := []struct {
		name, want string
		records    []map[string]any
	}{
		{"record without kind", `key not found: "kind"`, []map[string]any{{"seq": int64(1)}}},
		{"occurrence without range", `key not found: "first"`,
			[]map[string]any{{"kind": "flow_occurrence", "owner": int64(1)}}},
		{"range is text", "expected an integer, got string",
			[]map[string]any{{"kind": "flow_occurrence", "owner": int64(1), "first": int64(1), "last": "two"}}},
		{"row indent is text", "expected an integer, got string",
			[]map[string]any{{"kind": "flow_row", "owner": int64(1), "slot": int64(1), "indent": "deep"}}},
		{"fragment without nodes", `key not found: "nodes"`,
			[]map[string]any{{"kind": "math_fragment", "fragment": int64(1)}}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if input, err := DecodeStream(test.records); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("DecodeStream(%s) = %v, %v, want %q", test.name, input, err, test.want)
			}
		})
	}
}

func TestEmptyAndMalformedContextRecordsAreRefusedCleanly(t *testing.T) {
	input, err := DecodeStream(nil)
	if err != nil || input == nil {
		t.Fatalf("DecodeStream(nil) = %v, %v", input, err)
	}
	observed, err := New(input, nil, DecodePageProof(nil), testAreas)
	if err != nil {
		t.Fatal(err)
	}
	report, err := observed.Retain(&MathRetention{Status: "verified"}).Report()
	if err != nil || report == nil || report.Status != "unavailable" {
		t.Fatalf("Report(empty stream) = %v, %v, want unavailable", report, err)
	}

	contexts := []map[string]any{
		{"kind": "header", "protocol": "0.6", "adapter": "bridge"},
		{"kind": "context", "seq": int64(2), "role": "paragraph"},
	}
	input, err = DecodeStream(contexts)
	if err != nil {
		t.Fatal(err)
	}
	observed, err = New(input, nil, DecodePageProof(nil), testAreas)
	if err == nil {
		if _, err = observed.Retain(&MathRetention{Status: "verified"}).Report(); err == nil ||
			!strings.Contains(err.Error(), `key not found: "entity"`) {
			t.Fatalf("Report(malformed context) = %v, want a missing entity refusal", err)
		}
	}
}

func TestReportRejectsOutOfOrderAndMissingFlowOwners(t *testing.T) {
	cases := []struct {
		name, want string
		records    []map[string]any
	}{
		{"occurrence precedes its owner", "Dangling or premature flow owner", []map[string]any{
			{"kind": "header", "protocol": "0.6", "adapter": "bridge"},
			{"kind": "flow_candidate", "seq": int64(5), "owner": int64(1), "entity": int64(0), "role": "paragraph",
				"items": []any{map[string]any{"type": "text", "text": "Synthetic"}}},
			{"kind": "flow_occurrence", "seq": int64(4), "owner": int64(1), "first": int64(1), "last": int64(1), "page": int64(1)},
		}},
		{"occurrence without an owner", "Dangling or premature flow owner", []map[string]any{
			{"kind": "header", "protocol": "0.6", "adapter": "bridge"},
			{"kind": "flow_occurrence", "seq": int64(2), "owner": int64(9), "first": int64(1), "last": int64(1), "page": int64(1)},
		}},
		{"range beyond the owner's items", "Invalid retained flow range", []map[string]any{
			{"kind": "header", "protocol": "0.6", "adapter": "bridge"},
			{"kind": "flow_candidate", "seq": int64(1), "owner": int64(1), "entity": int64(0), "role": "paragraph",
				"items": []any{map[string]any{"type": "text", "text": "Synthetic"}}},
			{"kind": "flow_occurrence", "seq": int64(2), "owner": int64(1), "first": int64(2), "last": int64(2), "page": int64(1)},
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			input, err := DecodeStream(test.records)
			if err != nil {
				t.Fatalf("DecodeStream(%s) = %v", test.name, err)
			}
			evidence, err := New(input, nil, DecodePageProof(nil), testAreas)
			if err != nil {
				t.Fatalf("New(%s) = %v", test.name, err)
			}
			if report, err := evidence.Retain(&MathRetention{Status: "verified"}).Report(); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Report(%s) = %v, %v, want %q", test.name, report, err, test.want)
			}
		})
	}
}

func TestConcurrentReportsOnIndependentInputs(t *testing.T) {
	const workers = 8
	failures := make(chan string, workers)
	var group sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			records := readingRaceStream(fmt.Sprintf("Synthetic paragraph %d.", index))
			input, err := DecodeStream(records)
			if err != nil {
				failures <- "DecodeStream: " + err.Error()
				return
			}
			evidence, err := New(input, nil, DecodePageProof(nil), testAreas)
			if err != nil {
				failures <- "New: " + err.Error()
				return
			}
			report, err := evidence.Retain(&MathRetention{Status: "verified"}).Report()
			if err != nil {
				failures <- "Report: " + err.Error()
				return
			}
			if report == nil || report.Status == "unavailable" || len(report.Blocks) != 1 {
				failures <- fmt.Sprintf("Report = %v, want one verified block", report)
			}
		}(worker)
	}
	group.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
}

func readingRaceStream(text string) []map[string]any {
	return []map[string]any{
		{"kind": "header", "protocol": "0.6", "adapter": "bridge", "seq": int64(1)},
		{"kind": "flow_candidate", "seq": int64(2), "owner": int64(1), "entity": int64(0), "role": "paragraph", "group": "paragraph",
			"items": []any{map[string]any{"type": "text", "text": text}}},
		{"kind": "flow_occurrence", "seq": int64(3), "owner": int64(1), "first": int64(1), "last": int64(1), "page": int64(1)},
		{"kind": "end", "seq": int64(4), "pages": int64(1)},
	}
}
