package pdftag

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestPDFObjectAccessorsReturnSnapshots(t *testing.T) {
	const input = patchPrefix + `"obj:2 0 R":{"value":{"/Nested":[{"/Key":1}]}},` +
		`"obj:3 0 R":{"stream":{"data":"YWJj","dict":{"/Nested":[{"/Key":1}]}}},` +
		`"obj:4 0 R":{"stream":{"datafile":"original.bin","dict":{}}},` +
		`"obj:5 0 R":{"value":[{"/Key":1}]}}]}`
	_, objects, err := decodeQPDF([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	file := &pdfFile{patch: objects}
	dict := file.refDict("2 0 R")
	dict["/Nested"].(pdfArray)[0].(pdfDict)["/Key"] = pdfInt(2)
	delete(dict, "/Nested")
	file.refDict("3 0 R")["/Nested"].(pdfArray)[0].(pdfDict)["/Key"] = pdfInt(2)
	stream := file.entry("3 0 R").stream
	stream.Dict["/Nested"].(pdfArray)[0] = nil
	*stream.Data = ""
	stream.Data = nil
	*file.entry("4 0 R").stream.DataFile = "changed.bin"
	file.array(pdfStringValue("5 0 R"))[0].(pdfDict)["/Key"] = pdfInt(2)
	file.entry("5 0 R").value.(pdfArray)[0] = nil
	patched, err := file.patchJSON()
	if err != nil || !bytes.Equal(patched, []byte(input)) {
		t.Fatalf("readers changed patch = %s (%v)", patched, err)
	}
}

func TestPDFStreamCacheOwnsStoredAndReturnedData(t *testing.T) {
	const ref = "5 0 R"
	file := &pdfFile{}
	input := []byte("original")
	file.store(ref, input)
	input[0] = 'x'
	first, err := file.streamData(ref)
	if err != nil || string(first) != "original" {
		t.Fatalf("first read = %q, %v", first, err)
	}
	first[0] = 'y'
	if again, err := file.streamData(ref); err != nil || string(again) != "original" {
		t.Fatalf("second read = %q, %v", again, err)
	}
}

// streamData reads a patched stream from the patch before the PDF's objects: a rewritten content
// stream must be interpreted as it was written, not as the source PDF has it.
func TestStreamDataReadsPatchFirst(t *testing.T) {
	const ref = "5 0 R"
	file := &pdfFile{objects: qpdfObjects{objectKey(ref): testStream([]byte("source"))}, patch: qpdfObjects{}}
	file.setStream(ref, nil, []byte("patched"))
	data, err := file.streamData(ref)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "patched" {
		t.Fatalf("stream data %q, want the patch's", data)
	}
}

func testStream(data []byte) qpdfObject {
	encoded := base64.StdEncoding.EncodeToString(data)
	return qpdfObject{stream: &qpdfStream{Data: &encoded, Dict: pdfDict{}}}
}
