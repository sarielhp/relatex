package authormath

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

func assertCanonicalRecord(t *testing.T, value any, want string) {
	t.Helper()
	encoded, err := canonjson.Marshal(value)
	if err != nil || string(encoded) != want {
		t.Fatalf("got %s, %v, want %s", encoded, err, want)
	}
	decoded, err := canonjson.Decode(strings.NewReader(string(encoded)))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err = canonjson.Marshal(decoded)
	if err != nil || string(encoded) != want {
		t.Fatalf("round trip got %s, %v, want %s", encoded, err, want)
	}
}

func TestAuthorMathCanonicalRecords(t *testing.T) {
	macros := map[string]Macro{
		"z": {},
		"a": {Parameters: 1, TextMode: true, Body: "|#1|", Paired: Paired{Open: "|", Close: "|", Inner: "#1"}},
	}
	assertCanonicalRecord(t, EncodeMacros(macros), `{"a":{"body":"|#1|","paired":{"after":"","before":"","close":"|","inner":"#1","open":"|"},"parameters":1,"text_mode":true},"z":{"body":"","parameters":0}}`)
	assertCanonicalRecord(t, EncodeMacros(nil), `{}`)
	tests := []struct {
		tex  TeXInfo
		wire string
	}{
		{TeXInfo{}, `{"form":"","status":"","text":""}`},
		{TeXInfo{Status: "unavailable", Text: "ignored", Row: 1, HasRows: true}, `{"reason":"","status":"unavailable"}`},
		{TeXInfo{Status: "verified", Text: "x", Form: "inline", Group: TextReference("ignored")}, `{"form":"inline","status":"verified","text":"x"}`},
		{TeXInfo{Status: "unverified", Reason: "math.source_differs", Difference: "not typeset", Text: "x", Form: "environment",
			Environment: "align", Row: 2, Group: NumberReference(7), HasRows: true},
			`{"difference":"not typeset","environment":"align","form":"environment","group":7,"reason":"math.source_differs","row":2,"rows":0,"status":"unverified","text":"x"}`},
		{TeXInfo{Row: 1, Rows: 7}, `{"form":"","row":1,"status":"","text":""}`},
	}
	for _, test := range tests {
		assertCanonicalRecord(t, test.tex.Map(), test.wire)
	}
	if (*TeXInfo)(nil).Map() != nil {
		t.Fatal("nil annotation became an object")
	}
}

func TestReadInspectionRefusalOrder(t *testing.T) {
	tests := []struct {
		json string
		want error
	}{
		{`{}`, stagefail.Failure{Message: `key not found: "math"`, Lookup: true}},
		{`{"math":[{"source":{"file":"paper.tex","line":2.0}}]}`, stagefail.Failure{Message: "expected an integer, got canonjson.Float"}},
		{`{"math":[{"source":{"file":"paper.tex","line":2}}]}`, stagefail.Failure{Message: `key not found: "end_line"`, Lookup: true}},
		{`{"math":[],"math_retention":{"occurrences":[{"formula":1}]},"diagnostics":[false]}`,
			stagefail.Failure{Message: `key not found: "id"`, Lookup: true}},
		{`{"math":[],"math_retention":{"occurrences":[{"id":[],"formula":1}]}}`,
			referenceError("runtime error: hash of unhashable type []interface {}")},
	}
	for _, test := range tests {
		record, err := canonjson.Decode(strings.NewReader(test.json))
		if err != nil {
			t.Fatal(err)
		}
		if _, got := ReadInspection(record.(map[string]any)); !errors.Is(got, test.want) {
			t.Errorf("ReadInspection(%s) = %#v, want %#v", test.json, got, test.want)
		}
	}
}

func TestReferenceJSONPreservesSourceGroups(t *testing.T) {
	location := SourceLocation{Group: TextReference("g")}
	wire, err := json.Marshal(location)
	if err != nil || !strings.Contains(string(wire), `"Group":"g"`) {
		t.Fatalf("source location JSON = %s, %v", wire, err)
	}
	var decoded SourceLocation
	if err = json.Unmarshal(wire, &decoded); err != nil || decoded.Group != location.Group {
		t.Fatalf("source location round trip = %#v, %v", decoded, err)
	}
	const composite = `{"Group":[{"id":9223372036854775808}]}`
	if err = json.Unmarshal([]byte(composite), &decoded); err != nil {
		t.Fatal(err)
	}
	wire, err = json.Marshal(decoded)
	if err != nil || !strings.Contains(string(wire), `"Group":[{"id":9223372036854775808}]`) {
		t.Fatalf("composite source location JSON = %s, %v", wire, err)
	}
	fields := map[string]any{"id": "g"}
	tex := TeXInfo{Row: 1, Group: readReference([]any{fields})}
	fields["id"] = "changed input"
	group := tex.Map()["group"].([]any)
	group[0].(map[string]any)["id"] = "changed output"
	assertCanonicalRecord(t, tex.Map(), `{"form":"","group":[{"id":"g"}],"row":1,"status":"","text":""}`)
}

func TestTeXInfoOwnsTypedSourceGroup(t *testing.T) {
	type fields map[string][]string
	input := []fields{{"ids": {"original"}, "nil": nil, "empty": {}}, nil}
	tex := TeXInfo{Row: 1, Group: readReference(input)}
	want := []fields{{"ids": {"original"}, "nil": nil, "empty": {}}, nil}

	input[0]["ids"][0] = "changed input"
	delete(input[0], "nil")
	input[1] = fields{}
	group := tex.Map()["group"]
	if !reflect.DeepEqual(group, want) {
		t.Fatalf("group after input mutation = %#v, want %#v", group, want)
	}

	exported := group.([]fields)
	exported[0]["ids"][0] = "changed export"
	delete(exported[0], "empty")
	exported[1] = fields{}
	if next := tex.Map()["group"]; !reflect.DeepEqual(next, want) {
		t.Fatalf("group after export mutation = %#v, want %#v", next, want)
	}
}

func TestOrderNodesRejectsArrayInspectionKeyBeforeSorting(t *testing.T) {
	var invalid MathNode
	if err := json.Unmarshal([]byte(`{"InspectionKey":["occurrence"]}`), &invalid); err != nil {
		t.Fatal(err)
	}
	key := TextReference("known")
	order := map[Reference]int{key: 0}
	for _, nodes := range [][]*MathNode{
		{&invalid},
		{{ID: "z", InspectionKey: key}, {ID: "a", InspectionKey: key}, nil, &invalid},
	} {
		original := slices.Clone(nodes)
		want := referenceError("runtime error: hash of unhashable type []interface {}")
		if err := OrderNodes(nodes, order); !errors.Is(err, want) {
			t.Fatalf("OrderNodes = %v, want %v", err, want)
		}
		if !slices.Equal(nodes, original) {
			t.Fatal("OrderNodes reordered nodes with an invalid key")
		}
	}
}

func TestReadInspectionKeepsComparableIDTypes(t *testing.T) {
	data := map[string]any{
		"math": []any{map[string]any{"formula": int64(1), "entity": uint32(7)}},
		"math_retention": map[string]any{"occurrences": []any{
			map[string]any{"id": uint32(7), "formula": int64(1)},
			map[string]any{"id": int64(7), "formula": int64(1)},
		}},
	}
	inspection, err := ReadInspection(data)
	if err != nil {
		t.Fatal(err)
	}
	unsigned := Reference{value: uint32(7)}
	if inspection.Math[0].Entity != unsigned || inspection.Occurrences[0].ID != unsigned ||
		len(inspection.Order) != 2 || inspection.Order[unsigned] != 0 || inspection.Order[NumberReference(7)] != 1 {
		t.Fatalf("inspection changed comparable ID types: %#v", inspection)
	}
}

func TestLocateSourcePreservesRefusalTypes(t *testing.T) {
	ref := TextReference("occurrence")
	nodes := []*MathNode{{InspectionKey: ref}}
	inspection := Inspection{Occurrences: []Occurrence{{ID: ref, FormulaKey: NumberReference(7)}}}
	artifactErr := errors.New("cannot read the artifact")
	reader := func(string) (string, bool, error) { return "", false, artifactErr }
	if _, _, err := LocateSource(inspection, nodes, reader); !errors.Is(err, stagefail.Failure{Message: "key not found: 7", Lookup: true}) {
		t.Fatalf("missing formula: %#v", err)
	}
	inspection.Math = []FormulaRecord{{Formula: 7, Source: &SourceLocation{File: "paper.tex"}}}
	if _, _, err := LocateSource(inspection, nodes, reader); !errors.Is(err, artifactErr) {
		t.Fatalf("artifact refusal: %#v", err)
	}
	inspection.MacroRecords = []MacroRecord{{Name: "bad", InvalidMeaningType: "int64"}}
	if _, _, err := LocateSource(inspection, nodes, reader); !errors.Is(err, stagefail.Failure{Message: "no implicit conversion of int64 into String"}) {
		t.Fatalf("macro refusal: %#v", err)
	}
	inspection.MacroRecords = []MacroRecord{
		{Name: "bad", Meaning: `->\protect \bad  `, HasMeaning: true},
		{Name: "bad ", InvalidMeaningType: "int64"},
	}
	if _, _, err := LocateSource(inspection, nodes, reader); !errors.Is(err, stagefail.Failure{Message: "expected a string, got int64"}) {
		t.Fatalf("protected macro refusal: %#v", err)
	}
	var fatal texsandbox.Failure
	if err := VerifySource(nodes, nil, nil, "", "", "missing-relatex-test-engine"); !errors.As(err, &fatal) {
		t.Fatalf("engine refusal: %#v", err)
	}
}

func TestLocateSourceSnapshotsLocationsAndOccurrences(t *testing.T) {
	one, two := NumberReference(1), NumberReference(2)
	first, second := TextReference("first"), TextReference("second")
	next := &SourceLocation{File: "next.tex", Line: 1, EndLine: 1}
	inspection := Inspection{
		Math: []FormulaRecord{
			{Formula: 1, Source: &SourceLocation{File: "first.tex", Line: 1, EndLine: 1}},
			{Formula: 2, Source: next},
		},
		Occurrences: []Occurrence{{ID: first, FormulaKey: one}, {ID: second, FormulaKey: two}},
	}
	nodes := []*MathNode{{InspectionKey: first}, {InspectionKey: second}}
	keep := nodes[1]
	reader := func(file string) (string, bool, error) {
		if file == "first.tex" {
			next.File = "changed.tex"
			inspection.Occurrences[1].FormulaKey = one
			nodes[1] = nil
			keep.InspectionKey = TextReference("changed")
			return "$x$", true, nil
		}
		return "$y$", file == "next.tex", nil
	}
	_, packages, err := LocateSource(inspection, nodes, reader)
	if err != nil || packages == nil || len(packages) != 0 || keep.TeX == nil || keep.TeX.Text != "y" {
		t.Fatalf("locate = %v, %#v, %#v", err, packages, keep.TeX)
	}
}

func TestLocateSourceWindowUsesOriginalMathML(t *testing.T) {
	id := TextReference("a")
	node := &MathNode{InspectionKey: id, MathML: `<math><mi>x</mi></math>`}
	inspection := Inspection{
		Math:        []FormulaRecord{{Formula: 1, Source: &SourceLocation{File: "paper.tex", Line: 3, EndLine: 3}}},
		Occurrences: []Occurrence{{ID: id, FormulaKey: NumberReference(1)}},
	}
	_, _, err := LocateSource(inspection, []*MathNode{node}, func(string) (string, bool, error) {
		node.MathML = `<math><mi>y</mi></math>`
		return "$x$\n$y$\n", true, nil
	})
	if err != nil || node.TeX == nil || node.TeX.Text != "x" {
		t.Fatalf("window selection = %#v, %v", node.TeX, err)
	}
}

func TestGroupLocationKeepsObservedNumbersAndOwnsItsGroupMap(t *testing.T) {
	const wire = `{
		"math":[
			{"formula":1,"entity":12,"source":{"file":"paper.tex","line":1,"end_line":4,"group":7}},
			{"formula":2,"entity":12}
		],
		"math_retention":{"occurrences":[{"id":"one","formula":1},{"id":"two","formula":2}]},
		"diagnostics":[{"code":"math_source_group","group":7,"file":"paper.tex","line":1.0,"end_line":4,"environment":"align"}]
	}`
	data, err := canonjson.Decode(strings.NewReader(wire))
	if err != nil {
		t.Fatal(err)
	}
	inspection, err := ReadInspection(data.(map[string]any))
	if err != nil {
		t.Fatal(err)
	}
	nodes := []*MathNode{{InspectionKey: TextReference("one")}, {InspectionKey: TextReference("two")}}
	_, _, err = LocateSource(inspection, nodes, func(string) (string, bool, error) {
		delete(inspection.Groups, NumberReference(7))
		return "\\begin{align}\nx&=1\\\\\ny&=2\n\\end{align}", true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, node := range nodes {
		if node.TeX == nil || node.TeX.Row != int64(i+1) || node.TeX.RowNum != float64(i+1) || node.TeX.Rows != 2 || node.TeX.Group != NumberReference(7) {
			t.Errorf("row %d: %#v", i, node.TeX)
		}
	}
}

func TestUnusedInspectionReferencesKeepReadAndLocateRefusalOrder(t *testing.T) {
	const wire = `{
		"math":[{"formula":1,"entity":{},"source":{"file":"paper.tex","line":1,"end_line":1,"group":[]}}],
		"math_retention":{"occurrences":[{"id":"a","formula":1}]}
	}`
	data, err := canonjson.Decode(strings.NewReader(wire))
	if err != nil {
		t.Fatal(err)
	}
	inspection, err := ReadInspection(data.(map[string]any))
	if err != nil {
		t.Fatal(err)
	}
	tex := TeXInfo{Row: 1, Group: inspection.Math[0].Source.Group}
	assertCanonicalRecord(t, tex.Map(), `{"form":"","group":[],"row":1,"status":"","text":""}`)
	nodes := []*MathNode{{InspectionKey: TextReference("a")}}
	_, _, err = LocateSource(inspection, nodes, func(string) (string, bool, error) {
		return "", false, nil
	})
	if err != nil || nodes[0].TeX == nil || nodes[0].TeX.Reason != "math.source_outside_paper" {
		t.Fatalf("outside-source reason = %#v, %v", nodes[0].TeX, err)
	}
	_, _, err = LocateSource(inspection, nodes, func(string) (string, bool, error) {
		return "$x$", true, nil
	})
	if !errors.Is(err, referenceError("hash of unhashable type: []interface {}")) {
		t.Fatalf("used group refusal = %#v", err)
	}
}

func TestReadInspectionKeepsTagFormulaOccurrences(t *testing.T) {
	row := map[string]any{"id": "tagf-1-2-3", "formula": int64(2)}
	insp := decodeInspection(map[string]any{
		"math":           []any{},
		"math_retention": map[string]any{"occurrences": []any{map[string]any{"id": int64(1), "formula": int64(3)}}},
		"reading":        map[string]any{"tag_formula_occurrences": []any{row}},
	})
	if len(insp.Occurrences) != 2 || insp.Order[insp.Occurrences[1].ID] != 1 {
		t.Fatalf("occurrences %+v", insp.Occurrences)
	}
}
