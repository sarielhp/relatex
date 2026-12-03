package ojson

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

type failingReader struct {
	data string
	err  error
}

func (r *failingReader) Read(p []byte) (int, error) {
	if r.data == "" {
		return 0, r.err
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

func TestReadFileAndWriteFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "document.json")
	value := Object{{"b", int64(1)}, {"a", []any{"text", nil}}}
	if err := WriteFile(path, value); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if got := string(data); got != string(Pretty(value))+"\n" {
		t.Fatalf("file = %q", got)
	}
	read, err := ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !reflect.DeepEqual(read, value) {
		t.Fatalf("ReadFile = %#v, want %#v", read, value)
	}
	if _, err := ReadFile(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("ReadFile accepted a missing file")
	}
}

func TestMarshalArraysAndPlainMaps(t *testing.T) {
	if got := string(Marshal([]any{int64(1), "x", []any{}, Object{}})); got != `[1,"x",[],{}]` {
		t.Fatalf("Marshal(array) = %q", got)
	}
	plain := map[string]any{"b": int64(2), "a": []any{true}}
	if got := string(Marshal(plain)); got != `{"a":[true],"b":2}` {
		t.Fatalf("Marshal(map) = %q", got)
	}
}

func TestDecodeTrailingDataMessage(t *testing.T) {
	_, err := Decode(strings.NewReader("1 2"))
	if err == nil || !strings.Contains(err.Error(), "trailing data") {
		t.Fatalf("Decode trailing data error = %v", err)
	}
	value, err := Decode(strings.NewReader(`"text"`))
	if err != nil || value != "text" {
		t.Fatalf("Decode string = %#v, %v", value, err)
	}
}

func TestDecodeReaderFailures(t *testing.T) {
	boom := errors.New("boom")
	for _, input := range []string{`{"a": 1 `, `[1, 2 `} {
		if _, err := Decode(&failingReader{data: input, err: boom}); !errors.Is(err, boom) {
			t.Fatalf("Decode(%q) error = %v, want %v", input, err, boom)
		}
	}
	if _, err := Decode(strings.NewReader(`[1, "\q"]`)); err == nil {
		t.Fatal("Decode accepted a bad escape inside an array")
	}
}

func TestToS(t *testing.T) {
	cases := []struct {
		value any
		want  string
	}{
		{nil, ""},
		{"text", "text"},
		{true, "true"},
		{int64(-3), "-3"},
		{canonjson.Integer("12345678901234567890"), "12345678901234567890"},
		{canonjson.Float(1.5), "1.5"},
		{[]any{nil, true}, "[nil, true]"},
		{map[string]any{"b": int64(2), "a": "x"}, `{"a"=>"x", "b"=>2}`},
	}
	for _, tc := range cases {
		if got := ToS(tc.value); got != tc.want {
			t.Fatalf("ToS(%#v) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestInspectContainersAndScalars(t *testing.T) {
	value := Object{{"b", []any{nil, true, "s"}}, {"a", int64(1)}}
	if got := Inspect(Plain(value)); got != `{"a"=>1, "b"=>[nil, true, "s"]}` {
		t.Fatalf("Inspect = %q", got)
	}
	if got := Inspect([]any{map[string]any{"y": canonjson.Float(1.5)}, nil}); got != `[{"y"=>1.5}, nil]` {
		t.Fatalf("Inspect nested = %q", got)
	}
	if got := Inspect("plain"); got != `"plain"` {
		t.Fatalf("Inspect string = %q", got)
	}
	if got := Inspect(int64(7)); got != "7" {
		t.Fatalf("Inspect int64 = %q", got)
	}
}

func TestInspectStringEscapes(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{`a"b\c`, `"a\"b\\c"`},
		{"#{$x}", `"\#{$x}"`},
		{"#@y", `"\#@y"`},
		{"#plain", `"#plain"`},
		{"\n\t\r\f\v\b\a\x1b", `"\n\t\r\f\v\b\a\e"`},
		{"\x00\x01\x7f", `"\u0000\u0001\u007F"`},
		{"\xff", `"\xFF"`},
		{"\uFFFD", "\"\uFFFD\""},
		{"\u2028", `"\u2028"`},
		{"\U0001F600", "\"\U0001F600\""},
	}
	for _, tc := range cases {
		if got := InspectString(tc.text); got != tc.want {
			t.Fatalf("InspectString(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestDumpStringEscapes(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"\x00\x7f", `"\x00\x7F"`},
		{"\n\t\x1b", `"\n\t\e"`},
		{"\u00A0", `"\u00A0"`},
		{"\uFFFD", `"\uFFFD"`},
		{"\U0001F600", `"\u{1F600}"`},
		{`a"b`, `"a\"b"`},
	}
	for _, tc := range cases {
		if got := DumpString(tc.text); got != tc.want {
			t.Fatalf("DumpString(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestPairKeyRejectsNonString(t *testing.T) {
	defer func() {
		failure, ok := recover().(stagefail.Failure)
		if !ok || failure.Message == "" {
			t.Fatalf("Pair.Key failure = %v", failure)
		}
	}()
	_ = Pair{int64(1), "value"}.Key()
}
