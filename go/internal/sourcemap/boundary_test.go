package sourcemap

import (
	"bytes"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func assertFailure(t *testing.T, err error, message string, lookup bool) {
	t.Helper()
	if want := (stagefail.Failure{Message: message, Lookup: lookup}); !errors.Is(err, want) {
		t.Errorf("got %#v, want %#v", err, want)
	}
}

func canonical(t *testing.T, value any) string {
	t.Helper()
	data, err := canonjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestGroupFromExportedFields(t *testing.T) {
	zero, end := int64(0), int64(2)
	group, err := Record([]Fragment{
		{ID: "a", Page: 1, Text: "ﬁ-", Boxes: [][4]any{{1.0, 2.0, 3.0, 4.0}}, Baseline: [2]any{1.0, 4.0}},
		{ID: "b", Page: 2, Text: "x"},
	}, []SourceOrigin{
		{Origin: Origin{File: "x.tex", Line: 1, EndLine: &end, Precision: "exact", Characters: []int64{}}, ByteOffsets: []int64{}},
		{Origin: Origin{File: "x.tex", Line: 2, Precision: "line", NativeColumn: &zero, NativeHint: &NativeHint{}}},
		{Origin: Origin{File: "x.tex", Line: 2, Precision: "exact"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Rebuild from exported fields, including the precise nil and empty source spans.
	rebuilt := Group{ID: group.ID, Text: group.Text, NormalizedText: group.NormalizedText, DisplayText: group.DisplayText,
		SourcePrecision: group.SourcePrecision, Fragments: group.Fragments, Origins: group.Origins}
	got := canonical(t, rebuilt.Map())
	want := `{"baseline":[1.0,4.0],"boxes":[[1.0,2.0,3.0,4.0]],"display_text":"ﬁ-x",` +
		`"fragments":[{"baseline":[1.0,4.0],"boxes":[[1.0,2.0,3.0,4.0]],"id":"a","page":1},` +
		`{"baseline":[0.0,0.0],"boxes":[],"id":"b","page":2}],"id":"source-word-0473ef2dc0d324ab659d3580",` +
		`"normalized_text":"fix","origins":[{"byte_offsets":[],"characters":[],"end_line":2,"file":"x.tex","line":1,"precision":"exact","source_sha256":""},` +
		`{"file":"x.tex","line":2,"native_column":0,"native_hint":{},"precision":"line","source_sha256":""},` +
		`{"file":"x.tex","line":2,"precision":"exact","source_sha256":""}],"page":1,` +
		`"precision":"inferred source-confirmed continuation; native fragments and literal hyphen retained",` +
		`"schema_version":"source-word-group-1","source_precision":"exact,line","text":"ﬁx","word_ids":["a","b"]}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestRecordClonesFragmentGeometry(t *testing.T) {
	chain := []Fragment{
		{ID: "a", Page: 1, Text: "hy-", Boxes: [][4]any{{1, 2, 3, 4}}},
		{ID: "b", Page: 2, Text: "phen", Boxes: [][4]any{{5, 6, 7, 8}}},
	}
	group, err := Record(chain, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := canonical(t, group.Map())
	chain[0].ID = "changed"
	chain[0].Boxes[0][0] = 10
	chain[1].Boxes[0] = [4]any{20, 21, 22, 23}
	if got := canonical(t, group.Map()); got != want {
		t.Fatalf("editing the input changed the serialized group\ngot  %s\nwant %s", got, want)
	}
}

func TestDecodeProjectionPresenceAndNumbers(t *testing.T) {
	decode := func(t *testing.T, payload string) *Map {
		t.Helper()
		value, err := canonjson.Decode(bytes.NewBufferString(payload))
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := Decode(value.(map[string]any))
		if err != nil {
			t.Fatal(err)
		}
		return decoded
	}
	const words = `"source_files":{},"pdf_sha256":"pdf","words":[{"id":"a","text":"x","page":1,"boxes":[[1,2.25,-0.0,4]],` +
		`"origins":[{"file":"x","line":1,"precision":"line","end_line":null,"characters":[],"native_hint":{"column":0,"line":null}}],"letters":[]},` +
		`{"id":"b","text":"y","page":2,"boxes":[],"origins":[],"letters":false}]`
	decoded := decode(t, `{"pages":[] ,`+words+`}`)
	first, second := decoded.Words[0], decoded.Words[1]
	origin := first.Origins[0]
	if !decoded.HasPages || decoded.Pages == nil || decoded.SourceFiles == nil ||
		first.Letters == nil || first.Baseline != nil || second.Letters != nil || second.Boxes == nil || second.Origins == nil ||
		origin.EndLine != nil || origin.Characters == nil || origin.NativeHint == nil || origin.NativeHint.Line != nil ||
		origin.NativeHint.Column == nil || *origin.NativeHint.Column != 0 ||
		!reflect.DeepEqual(first.Boxes, [][]float64{{1, 2.25, 0, 4}}) || !math.Signbit(first.Boxes[0][2]) {
		t.Fatalf("unexpected decoded projection %#v, words %#v", decoded, decoded.Words)
	}
	absent := decode(t, `{"pages":null,`+words+`}`)
	if absent.HasPages || absent.Pages != nil {
		t.Fatalf("null pages were read as present: %#v", absent)
	}
}

func TestDecodeRefusalOrder(t *testing.T) {
	for _, test := range []struct {
		name, input, message string
		lookup               bool
	}{
		{"digest before pages", `{"pages":false}`, `key not found: "pdf_sha256"`, true},
		{"page number before width", `{"pdf_sha256":"p","pages":[{"number":1.0}]}`, "expected an integer, got canonjson.Float", false},
		{"page width before height", `{"pdf_sha256":"p","pages":[{"number":1,"width":true}]}`, "can't convert bool into Float", false},
		{"sources before words", `{"pdf_sha256":"p","source_files":{"x":3},"words":false}`, "expected a string, got int64", false},
		{"word boxes before origins", `{"pdf_sha256":"p","source_files":{},"words":[{"id":"a","page":1,"text":"abc","boxes":[[null]]}]}`,
			"Nonfinite geometry coordinate", false},
		{"end line before precision", `{"pdf_sha256":"p","source_files":{},"words":[{"id":"a","page":1,"text":"","boxes":[],"origins":[{"file":"x","line":1,"end_line":1.0}]}]}`,
			"expected an integer, got canonjson.Float", false},
		{"origin before baseline", `{"pdf_sha256":"p","source_files":{},"words":[{"id":"a","page":1,"text":"","boxes":[],"origins":[{}],"baseline":null}]}`,
			`key not found: "file"`, true},
		{"baseline before letters", `{"pdf_sha256":"p","source_files":{},"words":[{"id":"a","page":1,"text":"","boxes":[],"origins":[],"baseline":[null],"letters":[true]}]}`,
			"comparison failed", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			value, err := canonjson.Decode(strings.NewReader(test.input))
			if err != nil {
				t.Fatal(err)
			}
			_, err = Decode(value.(map[string]any))
			assertFailure(t, err, test.message, test.lookup)
		})
	}
}

func TestDecodeSkipsAllocationsAfterFirstError(t *testing.T) {
	withoutWords := map[string]any{"source_files": map[string]any{}}
	withWords := map[string]any{"source_files": withoutWords["source_files"],
		"pages": make([]any, 64), "words": make([]any, 64)}
	decoded, err := Decode(withWords)
	if decoded != nil {
		t.Fatalf("malformed map decoded as %+v", decoded)
	}
	assertFailure(t, err, `key not found: "pdf_sha256"`, true)
	// Under -race, Go's race detector can add a single instrumentation allocation.
	want := testing.AllocsPerRun(100, func() { _, _ = Decode(withoutWords) })
	if got := testing.AllocsPerRun(100, func() { _, _ = Decode(withWords) }); got > want+1 {
		t.Errorf("later collections changed allocations after the missing digest: got %v, want <= %v", got, want+1)
	}
}

func TestSelectionSkipsWordsAfterLogicalGroupError(t *testing.T) {
	input := map[string]any{"schema_version": Schema, "logical_words": []any{false}}
	withoutWords := testing.AllocsPerRun(100, func() { _, _ = Selection(input) })
	input["words"] = make([]any, 64)
	selection, err := Selection(input)
	if selection != nil {
		t.Fatalf("malformed map returned selection %v", selection)
	}
	assertFailure(t, err, "expected an object, got bool", false)
	if withWords := testing.AllocsPerRun(100, func() { _, _ = Selection(input) }); withWords > withoutWords+1 {
		t.Errorf("words changed allocations after the malformed logical group: got %v, want <= %v", withWords, withoutWords+1)
	}
}

func TestIndexAndLiteralSpanEdges(t *testing.T) {
	var index SourceIndex
	last := int64(12)
	span := Origin{File: "a", Line: 10, EndLine: &last}
	index.Add("first", span)
	index.Add("first", span)
	index.Add("second", Origin{File: "a", Line: 10})
	index.Add("max", Origin{File: "b", Line: math.MaxInt64})
	index.Add("reversed", Origin{File: "empty", Line: 20, EndLine: &last})
	want := `{"a":{"10":["first","second"],"11":["first"],"12":["first"]},"b":{"9223372036854775807":["max"]},"empty":{}}`
	if got := canonical(t, index.Map()); got != want {
		t.Fatalf("index got %s, want %s", got, want)
	}
	got := NewTextIndex("é \\emph{ß} % ß\n").Locate("ß", 1)
	wantSpan := LiteralSpan{Line: 1, Characters: [2]int64{8, 9}, ByteOffsets: [2]int64{9, 11}}
	if got == nil || *got != wantSpan {
		t.Fatalf("literal match got %#v, want %#v", got, wantSpan)
	}
	if got := canonical(t, wantSpan.Map()); got != `{"byte_offsets":[9,11],"characters":[8,9],"line":1}` {
		t.Fatalf("wrong literal match JSON: %s", got)
	}
	if x := NewTextIndex("a"+" "+"a\n").Locate("a", 1); x != nil {
		t.Fatalf("ambiguous literal reported as unique: %#v", x)
	}
}
