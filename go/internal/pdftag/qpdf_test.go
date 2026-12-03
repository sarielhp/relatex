package pdftag

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/pdffonts"
)

const patchPrefix = `{"qpdf":[{"jsonversion":2,"pushedinheritedpageresources":false,"calledgetallpages":false},{`

func TestQPDFAllocatesAboveDecodedObjects(t *testing.T) {
	for _, tc := range []struct {
		name     string
		maxField string
		want     string
	}{
		{"missing", "", "13 0 R"},
		{"undersized", `,"maxobjectid":2`, "13 0 R"},
		{"larger", `,"maxobjectid":20`, "21 0 R"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := `{"qpdf":[{"jsonversion":2` + tc.maxField + `},{"obj:1 0 R":{"value":null},"obj:12 3 R":{"value":true}}]}`
			header, objects, err := decodeQPDF([]byte(input))
			if err != nil {
				t.Fatal(err)
			}
			file := &pdfFile{objects: objects, patch: qpdfObjects{}, maxID: header.MaxID}
			if got := file.add(nil); got != tc.want {
				t.Fatalf("new reference = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestQPDFPatchRoundTrip(t *testing.T) {
	// Page objects precede other objects. Dictionaries use the patch's original
	// lexical ordering, including vendor keys the tagger never reads.
	const page = `"obj:12 0 R":{"value":{"/Type":"/Page","/Vendor":{"/X#20key":[null,true,false,"3 7 R","/A","u:π\u003c\u0026","b:00fe",9007199254740993,-0,2.4500e+01,[],{}]}}}`
	const rest = `"obj:3 7 R":{"value":null},"obj:4 0 R":{"stream":{"data":"","dict":{"/Vendor":[{"//key":1}]}}},"obj:10 0 R":{"stream":{"datafile":"image.bin","dict":{}}},"obj:100 0 R":{"stream":{"dict":{"/Length":5}}}`
	const want = patchPrefix + page + "," + rest + "}]}"
	const input = patchPrefix + rest + "," + page + "}]}"
	header, objects, err := decodeQPDF([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if header.Version != 2 {
		t.Fatalf("header = %+v", header)
	}
	file := &pdfFile{patch: objects}
	if data := file.entry("4 0 R").stream.Data; data == nil || *data != "" {
		t.Fatalf("empty inline stream lost: %v", data)
	}
	patched, err := file.patchJSON()
	if err != nil || string(patched) != want {
		t.Fatalf("patch = %s (%v), want %s", patched, err, want)
	}
}

func TestQPDFReferenceResolutionAndPatch(t *testing.T) {
	const input = `{"version":2,"qpdf":[{"jsonversion":2,"maxobjectid":20},{"trailer":{"value":{"/Root":"12 0 R","/Private":null}},"obj:12 0 R":{"value":"13 2 R"},"obj:13 2 R":{"value":{"/List":"14 0 R"}},"obj:14 0 R":{"value":["12 0 R","u:12 0 R","/12 0 R",null]},"obj:15 0 R":{"stream":{"dict":{"/Length":100,"/Filter":"/FlateDecode","/DecodeParms":null,"/Vendor":{"/Other":null}}}}}]}`
	header, objects, err := decodeQPDF([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	file := &pdfFile{objects: objects, patch: qpdfObjects{}, maxID: header.MaxID}
	if ref := file.root(); ref != "12 0 R" || file.maxID != 20 {
		t.Fatalf("root %q, maximum ID %d", ref, file.maxID)
	}
	dict := file.refDict(file.root())
	list := file.array(dict["/List"])
	if len(list) != 4 || file.dict(list[0]).text("/List") != "14 0 R" {
		t.Fatalf("reference chain did not resolve: %v", list)
	}
	if textOf(file.resolve(list[1])) != "u:12 0 R" || textOf(file.resolve(list[2])) != "/12 0 R" || list[3] != nil {
		t.Fatalf("non-references changed: %v", list)
	}
	trailer, err := json.Marshal(objects["trailer"])
	if err != nil || string(trailer) != `{"value":{"/Private":null,"/Root":"12 0 R"}}` {
		t.Fatalf("trailer = %s (%v)", trailer, err)
	}
	file.setStream("15 0 R", file.refDict("15 0 R"), []byte{0, 255})
	if ref := file.add(nil); ref != "21 0 R" {
		t.Fatalf("new reference = %q", ref)
	}
	want := patchPrefix + `"obj:15 0 R":{"stream":{"data":"AP8=","dict":{"/Vendor":{"/Other":null}}}},"obj:21 0 R":{"value":null}}]}`
	got, err := file.patchJSON()
	if err != nil || string(got) != want {
		t.Fatalf("patch = %s (%v), want %s", got, err, want)
	}
}

func TestQPDFRejectsMalformedJSON(t *testing.T) {
	const packet = `{"qpdf":[{"jsonversion":2},`
	for _, tc := range []struct {
		name string
		json string
		want string
	}{
		{"trailing", packet + `{}]} {}`, "decode qpdf output"},
		{"missing header", `{"qpdf":[{}]}`, "header and objects"},
		{"bad header", `{"qpdf":[null,{}]}`, "invalid qpdf header"},
		{"bad version", `{"qpdf":[{"jsonversion":1},{}]}`, "invalid qpdf header"},
		{"bad maximum", `{"qpdf":[{"jsonversion":2,"maxobjectid":-1},{}]}`, "invalid qpdf header"},
		{"null objects", packet + `null]}`, "objects must be a dictionary"},
		{"array objects", packet + `[]]}`, "decode qpdf objects"},
		{"bad reference", packet + `{"obj:2 x R":{"value":0}}]}`, "invalid qpdf object key"},
		{"bad trailer", packet + `{"trailer":{"value":[]}}]}`, "trailer must hold a dictionary"},
		{"null entry", packet + `{"obj:2 0 R":null}]}`, "either value or stream"},
		{"missing value", packet + `{"obj:2 0 R":{}}]}`, "either value or stream"},
		{"ambiguous entry", packet + `{"obj:2 0 R":{"value":null,"stream":{"dict":{}}}}]}`, "either value or stream"},
		{"null stream", packet + `{"obj:2 0 R":{"stream":null}}]}`, "stream has no dict"},
		{"missing dict", packet + `{"obj:2 0 R":{"stream":{"data":""}}}]}`, "stream has no dict"},
		{"null dict", packet + `{"obj:2 0 R":{"stream":{"dict":null}}}]}`, "dict must be a dictionary"},
		{"bad dict", packet + `{"obj:2 0 R":{"stream":{"dict":[]}}}]}`, "dict must be a dictionary"},
		{"bad data type", packet + `{"obj:2 0 R":{"stream":{"dict":{},"data":7}}}]}`, "decode qpdf stream data"},
		{"null datafile", packet + `{"obj:2 0 R":{"stream":{"dict":{},"datafile":null}}}]}`, "data must be a string"},
		{"ambiguous data", packet + `{"obj:2 0 R":{"stream":{"dict":{},"data":"","datafile":"a"}}}]}`, "both data and datafile"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, objects, err := decodeQPDF([]byte(tc.json))
			if err == nil || !strings.Contains(err.Error(), tc.want) || objects != nil {
				t.Fatalf("decode = %v, %v, want error containing %q", objects, err, tc.want)
			}
		})
	}
}

func TestQPDFRejectsInvalidPatchNumber(t *testing.T) {
	file := &pdfFile{patch: qpdfObjects{}}
	file.set("2 0 R", pdfDict{"/Number": pdfNumber("NaN")})
	if output, err := file.patchJSON(); err == nil || output != nil {
		t.Fatalf("patch = %q, %v, want an encoding error", output, err)
	}
}

func TestQPDFRejectsInvalidStreamBytesWhenRead(t *testing.T) {
	const input = patchPrefix + `"obj:2 0 R":{"stream":{"data":"?","dict":{}}}}]}`
	_, objects, err := decodeQPDF([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	file := &pdfFile{objects: objects}
	if _, err := file.streamData("2 0 R"); err == nil {
		t.Fatal("invalid base64 stream decoded without error")
	}
}

func TestPDFPatchOwnsDictsAndStreams(t *testing.T) {
	file := &pdfFile{patch: qpdfObjects{}}
	child := pdfDict{"/Text": pdfStringValue("u:original")}
	list := pdfArray{child}
	dict := pdfDict{"/Items": list, "/Length": pdfInt(2)}
	bytes := []byte("ab")
	file.set("2 0 R", dict)
	file.setStream("3 0 R", dict, bytes)
	child["/Text"] = pdfStringValue("u:changed")
	list[0] = nil
	delete(dict, "/Length")
	bytes[0] = 'x'
	want := patchPrefix + `"obj:2 0 R":{"value":{"/Items":[{"/Text":"u:original"}],"/Length":2}},"obj:3 0 R":{"stream":{"data":"YWI=","dict":{"/Items":[{"/Text":"u:original"}]}}}}]}`
	got, err := file.patchJSON()
	if err != nil || string(got) != want {
		t.Fatalf("patch = %s (%v), want %s", got, err, want)
	}
}

func TestFontStoreOwnsReturnedValuesAndData(t *testing.T) {
	const ref = "2 0 R"
	file := &pdfFile{patch: qpdfObjects{}}
	file.store("3 0 R", []byte("abc"))
	store := fontStore{file: file}
	child := pdffonts.Dictionary{"/Value": json.Number("9007199254740993")}
	store.Set(ref, pdffonts.Dictionary{"/Children": []any{child}, "/Null": nil})
	child["/Value"] = 7
	first := store.Resolve(ref).(pdffonts.Dictionary)
	first["/Children"].([]any)[0].(pdffonts.Dictionary)["/Value"] = 9
	delete(first, "/Null")
	last := store.Resolve(ref).(pdffonts.Dictionary)
	original := last["/Children"].([]any)[0].(pdffonts.Dictionary)["/Value"]
	if value, ok := last["/Null"]; original != json.Number("9007199254740993") || !ok || value != nil {
		t.Fatalf("font dict changed: %v", last)
	}
	data, err := store.StreamData("3 0 R")
	if err != nil || string(data) != "abc" {
		t.Fatalf("stream = %q, %v", data, err)
	}
	data[0] = 'x'
	if again, err := store.StreamData("3 0 R"); err != nil || string(again) != "abc" {
		t.Fatalf("stream mutated the cache: %q, %v", again, err)
	}
}

func TestFontStoreNormalizesJSONCompatibleGoValues(t *testing.T) {
	file := &pdfFile{patch: qpdfObjects{}}
	store := fontStore{file: file}
	input := pdffonts.Dictionary{"/Widths": []int{1, 2}, "/Vendor": map[string]uint64{"/Large": 9007199254740993}}
	want := pdffonts.Dictionary{"/Widths": []any{json.Number("1"), json.Number("2")},
		"/Vendor": pdffonts.Dictionary{"/Large": json.Number("9007199254740993")}}
	for _, value := range []any{input, store.Add(input)} {
		if got := store.Resolve(value); !reflect.DeepEqual(got, want) {
			t.Errorf("Resolve(%v) = %#v, want %#v", value, got, want)
		}
	}
	const wantPatch = patchPrefix + `"obj:1 0 R":{"value":{"/Vendor":{"/Large":9007199254740993},"/Widths":[1,2]}}}]}`
	if got, err := file.patchJSON(); err != nil || string(got) != wantPatch {
		t.Fatalf("patch = %s (%v), want %s", got, err, wantPatch)
	}
}

func TestFontStorePropagatesConversionErrors(t *testing.T) {
	file := &pdfFile{patch: qpdfObjects{}}
	store := fontStore{file: file}
	input := pdffonts.Dictionary{"/Invalid": []any{make(chan int)}}
	for _, value := range []any{input, store.Add(input)} {
		got := store.Resolve(value)
		err, ok := got.(error)
		var unsupported *json.UnsupportedTypeError
		if !ok || !errors.As(err, &unsupported) {
			t.Errorf("Resolve(%v) = %#v, want unsupported type error", value, got)
		}
	}
	if output, err := file.patchJSON(); err == nil || output != nil {
		t.Fatalf("patch = %q, %v, want an encoding error", output, err)
	}
}
