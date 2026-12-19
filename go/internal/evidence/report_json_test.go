package evidence_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/evidence"
)

func checkJSONRoundTrip(t *testing.T, record map[string]any, want string) {
	t.Helper()
	data, err := canonjson.Marshal(record)
	if err != nil || string(data) != want {
		t.Fatalf("canonical JSON = %s, %v\nwant %s", data, err, want)
	}
	value, err := canonjson.Decode(strings.NewReader(string(data)))
	if err != nil || !reflect.DeepEqual(value, record) {
		t.Fatalf("decoded record = %#v, %v\nwant %#v", value, err, record)
	}
}

func TestMathReportJSONFromExportedFields(t *testing.T) {
	report := evidence.MathReportResult{
		Status: "unresolved",
		Occurrences: []evidence.MathOccurrenceResult{
			{ID: "m1", Formula: 9007199254740993, Fragments: []int64{3, 1}},
		},
		TrialFragments:      []int64{8, 9},
		DiscardedCandidates: []int64{},
		Diagnostics: []evidence.MathDiagnostic{
			{Code: "missing_mathml", Formulas: []int64{7, 6}},
			{Code: "incomplete_math_occurrence", HasFormula: true, MissingNodes: map[string]int64{"2": 3, "10": 0}},
			{Code: "empty_missing_nodes", MissingNodes: map[string]int64{}, Formulas: []int64{}},
		},
		ChoiceDiscards: []evidence.MathChoiceDiscard{
			{Seq: 12, Formula: 7, HasFormula: true, Source: "luatex-mlist-style", HasStyle: true,
				Choice: 4, HasChoice: true, DiscardedFragments: []int64{8, 9}, DiscardedValid: true, KeptValid: true},
		},
	}
	checkJSONRoundTrip(t, report.Map(), `{"choice_discards":[{"choice":4,"chosen_style":0,"discarded_fragments":[8,9],"formula":7,"kept_fragments":[],"kind":"formula","seq":12,"source":"luatex-mlist-style","type":"choice_discard"}],"diagnostics":[{"code":"missing_mathml","formulas":[7,6]},{"code":"incomplete_math_occurrence","formula":0,"missing_nodes":{"10":0,"2":3}},{"code":"empty_missing_nodes","missing_nodes":{}}],"discarded_candidates":[],"occurrences":[{"formula":9007199254740993,"fragments":[3,1],"id":"m1","pages":[]}],"status":"unresolved","trial_fragments":[8,9]}`)
	checkJSONRoundTrip(t, (evidence.MathReportResult{Status: "unavailable"}).Map(),
		`{"diagnostics":[],"discarded_candidates":[],"occurrences":[],"status":"unavailable","trial_fragments":[]}`)
}

func TestMathChoiceJSONPreservesCollectorFields(t *testing.T) {
	choice := map[string]any{
		"kind": "formula", "type": "choice_discard", "seq": int64(8), "source": "luatex-mlist-style",
		"choice": int64(1), "formula": int64(2), "chosen_style": int64(0),
		"discarded_fragments": []any{int64(3)}, "kept_fragments": []any(nil),
		"extra": []any{nil, canonjson.Float(2), canonjson.Integer("9223372036854775809")},
	}
	report, err := evidence.MathReport([]map[string]any{
		{"kind": "header", "adapter": "bridge"},
		{"kind": "math_candidate", "formula": int64(2), "seq": int64(2)},
		{"kind": "math_fragment", "formula": int64(2), "fragment": int64(3), "seq": int64(3), "trial": false},
		choice,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := report.Map()["choice_discards"].([]any)[0]
	if !reflect.DeepEqual(got, choice) {
		t.Fatalf("choice = %#v, want %#v", got, choice)
	}
	gotBytes, err := json.Marshal(got)
	if err != nil || !strings.Contains(string(gotBytes), `"kept_fragments":null`) {
		t.Fatalf("JSON = %s, %v", gotBytes, err)
	}
}

func TestMathChoiceJSONSequence(t *testing.T) {
	for _, tc := range []struct {
		name    string
		seq     any
		present bool
	}{
		{name: "omitted"},
		{name: "null", present: true},
		{name: "zero", seq: int64(0), present: true},
		{name: "native integer", seq: int64(8), present: true},
		{name: "float", seq: canonjson.Float(8), present: true},
		{name: "large integer", seq: canonjson.Integer("9223372036854775809"), present: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			choice := map[string]any{
				"kind": "formula", "type": "choice_discard", "source": "luatex-mlist-style",
				"choice": int64(1), "formula": int64(2), "chosen_style": int64(0),
				"discarded_fragments": []any{int64(3)}, "kept_fragments": []any{},
			}
			if tc.present {
				choice["seq"] = tc.seq
			}
			report, err := evidence.MathReport([]map[string]any{
				{"kind": "header", "adapter": "bridge"},
				{"kind": "math_candidate", "formula": int64(2), "seq": int64(-2)},
				{"kind": "math_fragment", "formula": int64(2), "fragment": int64(3), "seq": int64(-1), "trial": false},
				choice,
			})
			if err != nil {
				t.Fatal(err)
			}
			row := report.Map()["choice_discards"].([]any)[0].(map[string]any)
			if got, present := row["seq"]; present != tc.present || got != tc.seq {
				t.Errorf("seq = %#v (present %t), want %#v (present %t)", got, present, tc.seq, tc.present)
			}

			updated := report.ChoiceDiscards[0]
			updated.Seq = 10
			rebuilt, err := evidence.BuildMathReport(evidence.MathStreamInput{
				Retained:   true,
				Adapter:    "bridge",
				Candidates: []evidence.MathCandidate{{Formula: 2, Seq: 8}},
				Fragments:  []evidence.MathFragment{{Formula: 2, Fragment: 3, Seq: 9}},
				Choices:    []evidence.MathChoiceDiscard{updated},
			})
			if err != nil {
				t.Fatal(err)
			}
			row = rebuilt.Map()["choice_discards"].([]any)[0].(map[string]any)
			if got := row["seq"]; got != int64(10) {
				t.Errorf("rebuilt seq = %#v, want 10", got)
			}
		})
	}
}

func TestCitationReportJSONFromExportedFields(t *testing.T) {
	report := evidence.CitationReportResult{
		Status: "unresolved", Qualified: true, Scope: "external",
		ExecutedCalls: 3, RetainedCalls: 1, UnretainedCalls: 2, HyperlinkExecutions: 1,
		BibliographyEntries: 2, RetainedEntries: 1, RetainedCitationSlots: 2, RetainedBibliographySlots: 1,
		Calls: []evidence.CitationCallResult{
			{ID: 2, Keys: []string{"a", "b"}, Targets: []int64{5}, Ranges: []evidence.RetainedRange{
				{Owner: 7, First: 1, Last: 2, Page: 3, HasCitationLink: true},
				{Owner: 7, First: 3, Last: 3, Page: 3, CitationLink: 9},
			}},
			{ID: 3},
		},
		Entries:        []evidence.BibliographyEntryResult{{ID: 5, Key: "a"}},
		Links:          []evidence.CitationLinkResult{{ID: 9, Citation: 2, Key: "a", Entry: 5}},
		DiscardedCalls: []int64{4},
		Diagnostics:    []evidence.CitationDiagnostic{{Code: "unretained_bibliography_entry", Entry: 6}},
		Warnings: []evidence.CitationWarning{
			{Code: "bibliography_key_repeated", Key: "a", Entry: 5, Shadowed: 6},
			{Code: "citation_link_number_differs", CitationLink: 9, Key: "a", Recorded: "3", Bibliography: "2"},
			{Code: "citation_key_undefined", Citation: 2, Key: "b"},
			{Code: "other", Key: "omitted"},
		},
	}
	checkJSONRoundTrip(t, report.Map(), `{"bibliography_entries":2,"calls":[{"id":2,"keys":["a","b"],"ranges":[{"citation_link":0,"first":1,"last":2,"owner":7,"page":3},{"first":3,"last":3,"owner":7,"page":3}],"targets":[5]},{"id":3,"keys":[],"ranges":[],"targets":[]}],"diagnostics":[{"code":"unretained_bibliography_entry","entry":6}],"discarded_calls":[4],"entries":[{"id":5,"key":"a","number":"","ranges":[]}],"executed_calls":3,"hyperlink_executions":1,"links":[{"citation":2,"entry":5,"id":9,"key":"a","number":""}],"qualified":true,"retained_bibliography_slots":1,"retained_calls":1,"retained_citation_slots":2,"retained_entries":1,"scope":"external","status":"unresolved","unretained_calls":2,"warnings":[{"code":"bibliography_key_repeated","entry":5,"key":"a","shadowed":6},{"bibliography":"2","citation_link":9,"code":"citation_link_number_differs","key":"a","recorded":"3"},{"citation":2,"code":"citation_key_undefined","key":"b"},{"code":"other"}]}`)
	checkJSONRoundTrip(t, (evidence.CitationReportResult{Unavailable: true}).Map(), `{"status":"unavailable"}`)
}

func TestSemanticReportJSONFromExportedFields(t *testing.T) {
	records := []evidence.SemanticRecord{
		{Code: "heading_context", Entity: 2, Fields: evidence.SemanticFields{Counter: new("chapter"), Level: new(int64(0)),
			Runin: new(false), Title: new("omitted")}},
		{Code: "theorem_context", Entity: 10, Fields: evidence.SemanticFields{Environment: new("lemma"), Title: new(""),
			Counter: new("theorem"), Numbered: new(false), CounterRegister: new(int64(0)), BeamerBlock: new("block"), Untitled: new(true)}},
		{Code: "equation_context", Entity: 11, Fields: evidence.SemanticFields{Environment: new("align")}},
		{Code: "float_context", Entity: 12, Fields: evidence.SemanticFields{Category: new("figure")}},
		{Code: "float_context", Entity: 2, Fields: evidence.SemanticFields{Category: new("discarded duplicate")}},
	}
	facts := []evidence.PrintedFact{
		{Entity: "2", Role: "heading_number", Printed: evidence.RawPrinted{HasText: true, Text: "Chapter 4."}},
		{Entity: "10", Role: "theorem_head", Printed: evidence.RawPrinted{HasText: true}},
		{Entity: "13", EntityInt: 13, HasInt: true, Role: "caption_head", Printed: evidence.RawPrinted{HasText: true, Text: "Figure 1"}},
	}
	report := evidence.BuildSemanticReport(true, records, facts)
	checkJSONRoundTrip(t, report.Map(), `{"10":{"beamer_block":"block","counter":"theorem","counter_register":0,"entity":10,"environment":"lemma","kind":"theorem","numbered":false,"printed_head":"","title":"","untitled":true},"11":{"entity":11,"environment":"align","kind":"equation"},"12":{"category":"figure","entity":12,"kind":"float"},"13":{"entity":13,"kind":"caption","printed_head":"Figure 1"},"2":{"counter":"chapter","entity":2,"kind":"heading","level":0,"printed_number":"4","runin":false}}`)
	checkJSONRoundTrip(t, evidence.BuildSemanticReport(false, nil, nil).Map(), `{}`)
}

func TestSemanticReportJSONRetainsExplicitNonNativeValues(t *testing.T) {
	report, err := evidence.SemanticReport([]map[string]any{
		{"kind": "header"},
		{"kind": "heading", "type": "context", "entity": int64(1), "counter": nil, "level": canonjson.Float(1), "runin": false},
		{"kind": "theorem", "type": "context", "entity": int64(2), "title": []any{}, "counter_register": canonjson.Integer("9223372036854775809")},
	})
	if err != nil {
		t.Fatal(err)
	}
	checkJSONRoundTrip(t, report.Map(), `{"1":{"counter":null,"entity":1,"kind":"heading","level":1.0,"runin":false},"2":{"counter_register":9223372036854775809,"entity":2,"kind":"theorem","title":[]}}`)
}

func TestBuildSemanticReportOwnsScalarFields(t *testing.T) {
	counter, level, runin := "section", int64(1), false
	environment, title, numbered := "lemma", "Result", true
	register, block, untitled, category := int64(2), "block", false, "figure"
	report := evidence.BuildSemanticReport(false, []evidence.SemanticRecord{
		{Code: "heading_context", Entity: 1, Fields: evidence.SemanticFields{Counter: &counter, Level: &level, Runin: &runin}},
		{Code: "theorem_context", Entity: 2, Fields: evidence.SemanticFields{
			Environment: &environment, Title: &title, Counter: &counter, Numbered: &numbered,
			CounterRegister: &register, BeamerBlock: &block, Untitled: &untitled,
		}},
		{Code: "float_context", Entity: 3, Fields: evidence.SemanticFields{Category: &category}},
	}, nil)
	counter, level, runin = "chapter", 9, true
	environment, title, numbered = "theorem", "Changed", false
	register, block, untitled, category = 7, "alertblock", true, "table"
	checkJSONRoundTrip(t, report.Map(), `{"1":{"counter":"section","entity":1,"kind":"heading","level":1,"runin":false},"2":{"beamer_block":"block","counter":"section","counter_register":2,"entity":2,"environment":"lemma","kind":"theorem","numbered":true,"title":"Result","untitled":false},"3":{"category":"figure","entity":3,"kind":"float"}}`)
}

func TestBuildSemanticReportFiltersFieldsByDestinationKind(t *testing.T) {
	report, err := evidence.SemanticReport([]map[string]any{
		{"kind": "header"},
		{"kind": "theorem", "type": "context", "entity": int64(1), "title": nil, "counter": nil, "environment": "lemma"},
	})
	if err != nil {
		t.Fatal(err)
	}
	heading := evidence.BuildSemanticReport(false, []evidence.SemanticRecord{
		{Code: "heading_context", Entity: 1, Fields: report["1"].Fields},
	}, nil)
	checkJSONRoundTrip(t, heading.Map(), `{"1":{"counter":null,"entity":1,"kind":"heading"}}`)
	if heading["1"].Fields.Environment != nil {
		t.Error("heading retained the theorem environment")
	}

	theorem := evidence.BuildSemanticReport(false, []evidence.SemanticRecord{
		{Code: "theorem_context", Entity: 2, Fields: heading["1"].Fields},
	}, nil)
	checkJSONRoundTrip(t, theorem.Map(), `{"2":{"counter":null,"entity":2,"kind":"theorem"}}`)
	checkJSONRoundTrip(t, report.Map(), `{"1":{"counter":null,"entity":1,"environment":"lemma","kind":"theorem","title":null}}`)
}

// A proof's printed head (the proof_head fact) is a proof's semantics; an unobserved one adds none, and an entity a
// context already describes keeps its own.
func TestSemanticReportCarriesProofHeads(t *testing.T) {
	records := []evidence.SemanticRecord{{Code: "equation_context", Entity: 5, Fields: evidence.SemanticFields{Environment: new("align")}}}
	facts := []evidence.PrintedFact{
		{Entity: "4", EntityInt: 4, HasInt: true, Role: "proof_head", Printed: evidence.RawPrinted{HasText: true, Text: "Proof sketch."}},
		{Entity: "5", EntityInt: 5, HasInt: true, Role: "proof_head", Printed: evidence.RawPrinted{HasText: true, Text: "Proof."}},
		{Entity: "6", EntityInt: 6, HasInt: true, Role: "proof_head", Printed: evidence.RawPrinted{Unobserved: "no probe"}},
	}
	checkJSONRoundTrip(t, evidence.BuildSemanticReport(true, records, facts).Map(),
		`{"4":{"entity":4,"kind":"proof","printed_head":"Proof sketch."},"5":{"entity":5,"environment":"align","kind":"equation"}}`)
	checkJSONRoundTrip(t, evidence.BuildSemanticReport(false, nil, facts).Map(), `{}`)
}

func TestSemanticReportJSONFloatStarred(t *testing.T) {
	report, err := evidence.SemanticReport([]map[string]any{
		{"kind": "header"},
		{"kind": "float", "type": "context", "entity": int64(1), "category": "figure", "starred": true},
		{"kind": "float", "type": "context", "entity": int64(2), "category": "table", "starred": false},
		{"kind": "float", "type": "context", "entity": int64(3), "category": "figure"},
	})
	if err != nil {
		t.Fatal(err)
	}
	checkJSONRoundTrip(t, report.Map(), `{"1":{"category":"figure","entity":1,"kind":"float","starred":true},"2":{"category":"table","entity":2,"kind":"float","starred":false},"3":{"category":"figure","entity":3,"kind":"float"}}`)
}
