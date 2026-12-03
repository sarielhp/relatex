package ojson

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

func objectKeys(object Object) []string {
	keys := make([]string, len(object))
	for index, pair := range object {
		keys[index] = pair.Key()
	}
	return keys
}

func TestDecodeKeepsObjectOrder(t *testing.T) {
	value, err := Decode(strings.NewReader(`{"z": 1, "a": {"y": true, "x": null}, "m": []}`))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	object, ok := value.(Object)
	if !ok {
		t.Fatalf("Decode returned %T, want Object", value)
	}
	if got := objectKeys(object); !reflect.DeepEqual(got, []string{"z", "a", "m"}) {
		t.Fatalf("keys = %v", got)
	}
	nested, ok := object.Get("a").(Object)
	if !ok {
		t.Fatalf("a is %T, want Object", object.Get("a"))
	}
	if got := objectKeys(nested); !reflect.DeepEqual(got, []string{"y", "x"}) {
		t.Fatalf("nested keys = %v", got)
	}
	if !object.Has("m") || object.Has("missing") {
		t.Fatalf("Has: m=%t missing=%t", object.Has("m"), object.Has("missing"))
	}
	if got, ok := object.Get("m").([]any); !ok || len(got) != 0 {
		t.Fatalf("m = %#v, want an empty array", object.Get("m"))
	}
	if object.Get("missing") != nil {
		t.Fatal("Get of a missing key is not nil")
	}
}

func TestDecodeNumbers(t *testing.T) {
	value, err := Decode(strings.NewReader(`[1, -0, 12345678901234567890, 1.5, 2e3, -2.5e-4]`))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	list := value.([]any)
	want := []any{
		int64(1),
		int64(0),
		canonjson.Integer("12345678901234567890"),
		canonjson.Float(1.5),
		canonjson.Float(2000),
		canonjson.Float(-0.00025),
	}
	if !reflect.DeepEqual(list, want) {
		t.Fatalf("numbers = %#v, want %#v", list, want)
	}
}

func TestDecodeScalarsAndDuplicateKeys(t *testing.T) {
	value, err := Decode(strings.NewReader(`[null, true, false, "text"]`))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got := value.([]any); !reflect.DeepEqual(got, []any{nil, true, false, "text"}) {
		t.Fatalf("scalars = %#v", got)
	}
	value, err = Decode(strings.NewReader(`{"a": 1, "b": 2, "a": 3}`))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	object := value.(Object)
	if got := objectKeys(object); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("keys = %v, want the first position of the repeated key", got)
	}
	if got := object.Get("a"); got != int64(3) {
		t.Fatalf("a = %#v, want the last value", got)
	}
}

func TestDecodeErrors(t *testing.T) {
	cases := []string{
		``,
		`{`,
		`{"a": }`,
		`{"a": 1`,
		`{"a": 1} {"b": 2}`,
		`[1, 2] 3`,
		`{"a": 1, "\q": 2}`,
	}
	for _, input := range cases {
		if _, err := Decode(strings.NewReader(input)); err == nil {
			t.Fatalf("Decode(%q) accepted invalid input", input)
		}
	}
	value, err := Decode(strings.NewReader("{\"a\": 1}\n  \t"))
	if err != nil {
		t.Fatalf("Decode rejected trailing whitespace: %v", err)
	}
	if value.(Object).Get("a") != int64(1) {
		t.Fatalf("value = %#v", value)
	}
}

func TestObjectSetAndPair(t *testing.T) {
	object := Object{{"a", int64(1)}, {"b", int64(2)}}
	pair := object[0]
	if pair.Key() != "a" || pair.Value() != int64(1) {
		t.Fatalf("Pair = %q, %#v", pair.Key(), pair.Value())
	}
	object = object.Set("a", int64(10))
	if got := objectKeys(object); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("keys after Set of an existing key = %v", got)
	}
	if object.Get("a") != int64(10) {
		t.Fatalf("a = %#v after Set", object.Get("a"))
	}
	object = object.Set("c", int64(3))
	if got := objectKeys(object); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatalf("keys after Set of a new key = %v", got)
	}
	if got := object.Get("c"); got != int64(3) {
		t.Fatalf("c = %#v after Set", got)
	}
}

func TestPlainConvertsNestedObjects(t *testing.T) {
	object := Object{
		{"b", []any{Object{{"y", int64(2)}}, int64(3)}},
		{"a", "text"},
		{"c", nil},
	}
	want := map[string]any{
		"b": []any{map[string]any{"y": int64(2)}, int64(3)},
		"a": "text",
		"c": nil,
	}
	if got := object.Plain(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Plain() = %#v", got)
	}
	if got := Plain([]any{Object{{"k", "v"}}, true}); !reflect.DeepEqual(got, []any{map[string]any{"k": "v"}, true}) {
		t.Fatalf("Plain([]any) = %#v", got)
	}
	if got := Plain("scalar"); got != "scalar" {
		t.Fatalf("Plain(scalar) = %#v", got)
	}
	if got := Plain(nil); got != nil {
		t.Fatalf("Plain(nil) = %#v", got)
	}
}

func assertFails(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatalf("%s did not fail", name)
		}
	}()
	fn()
}

func TestPrettyKeepsObjectOrderAndSortsPlainMaps(t *testing.T) {
	object := Object{{"b", int64(1)}, {"a", []any{}}}
	if got := string(Pretty(object)); got != "{\n  \"b\": 1,\n  \"a\": [\n\n  ]\n}" {
		t.Fatalf("Pretty(Object) = %q", got)
	}
	plain := map[string]any{"b": int64(2), "a": map[string]any{}}
	if got := string(Pretty(plain)); got != "{\n  \"a\": {\n  },\n  \"b\": 2\n}" {
		t.Fatalf("Pretty(map) = %q", got)
	}
	nested := []any{Object{{"k", "v"}}, int64(1)}
	if got := string(Pretty(nested)); got != "[\n  {\n    \"k\": \"v\"\n  },\n  1\n]" {
		t.Fatalf("Pretty([]any) = %q", got)
	}
	if got := string(Pretty(Object{})); got != "{\n}" {
		t.Fatalf("Pretty(empty Object) = %q", got)
	}
	if got := string(Pretty([]any{})); got != "[\n\n]" {
		t.Fatalf("Pretty(empty array) = %q", got)
	}
	scalars := []struct {
		value any
		want  string
	}{
		{nil, "null"},
		{true, "true"},
		{"x\ny", "\"x\\ny\""},
		{canonjson.Float(1.5), "1.5"},
		{canonjson.Integer("12345678901234567890"), "12345678901234567890"},
	}
	for _, tc := range scalars {
		if got := string(Pretty(tc.value)); got != tc.want {
			t.Fatalf("Pretty(%#v) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestPrettyFailsOnAnUnsupportedValue(t *testing.T) {
	assertFails(t, "Pretty", func() { Pretty(map[string]any{"a": make(chan int)}) })
	var zero float64
	assertFails(t, "Pretty array", func() { Pretty([]any{1 / zero}) })
}

func TestMarshal(t *testing.T) {
	object := Object{{"b", int64(1)}, {"a", []any{}}, {"c", map[string]any{"z": int64(2), "y": true}}}
	if got := string(Marshal(object)); got != `{"b":1,"a":[],"c":{"y":true,"z":2}}` {
		t.Fatalf("Marshal(Object) = %q", got)
	}
	if got := string(Marshal([]any{})); got != "[]" {
		t.Fatalf("Marshal(empty array) = %q", got)
	}
	if got := string(Marshal(Object{})); got != "{}" {
		t.Fatalf("Marshal(empty Object) = %q", got)
	}
	if got := string(Marshal("a\"b")); got != `"a\"b"` {
		t.Fatalf("Marshal(string) = %q", got)
	}
	assertFails(t, "Marshal", func() { Marshal(int32(1)) })
}
